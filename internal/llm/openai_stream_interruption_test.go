package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type interruptedResponseReader struct{ err error }

func (r interruptedResponseReader) Read([]byte) (int, error) { return 0, r.err }

func TestResponsesStreamPreservesCancellationWithoutPublishingDraft(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			reader := io.MultiReader(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"uncommitted\"}\n\n"),
				interruptedResponseReader{fmt.Errorf("stream read: %w", cause)})
			var bytes int
			raw, err := consumeResponsesStream(reader, func(p ProviderProgress) { bytes += p.OutputBytes }, 0)
			if bytes != len("uncommitted") {
				t.Fatalf("draft byte count = %d", bytes)
			}
			if raw != "" || !errors.Is(err, cause) {
				t.Fatalf("draft=%q error=%v; want empty output and %v", raw, err, cause)
			}
		})
	}
}

func TestResponsesStreamStillRedactsUnexpectedReadErrors(t *testing.T) {
	raw, err := consumeResponsesStream(interruptedResponseReader{errors.New("private transport detail")}, nil, 0)
	var outcome *CloudError
	if raw != "" || !errors.As(err, &outcome) || outcome.Kind != "incomplete" || strings.Contains(err.Error(), "private") {
		t.Fatalf("draft=%q error=%v", raw, err)
	}
}

func TestResponsesStreamRejectsOversizedPlanWithoutTerminal(t *testing.T) {
	const delta = `data: {"type":"response.output_text.delta","delta":"x"}` + "\n\n"
	const end = `data: {"type":"response.completed","response":{"status":"completed"}}` + "\n\n"
	for _, limit := range []int{0, 2, 1} {
		reader := io.MultiReader(strings.NewReader(delta+delta+end), interruptedResponseReader{context.DeadlineExceeded})
		raw, err := consumeResponsesStream(reader, nil, limit)
		var failure *CloudError
		if limit == 1 {
			if raw != "" || !errors.As(err, &failure) || failure.Kind != "plan_too_large" || !failure.HoldMotion() {
				t.Fatalf("raw=%q err=%v", raw, err)
			}
		} else if raw != "xx" || err != nil {
			t.Fatalf("limit=%d raw=%q err=%v", limit, raw, err)
		}
	}
}

func TestResponsesPlanLimitRejectsBeforeTerminal(t *testing.T) {
	// Digits reach the byte limit. Spaces trip the whitespace bound first,
	// even inside a string. Unscoped requests receive either draft intact.
	for filler, kind := range map[string]string{"0": "plan_too_large", " ": "plan_padding"} {
		body := `{"a":"` + strings.Repeat(filler, 8191) + `"}`
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			for _, delta := range []string{`{\"a\":\"`, strings.Repeat(filler, 8191), `\"}`} {
				_, _ = fmt.Fprintf(w, `data: {"type":"response.output_text.delta","delta":"%s"}`+"\n\n", delta)
			}
			_, _ = fmt.Fprint(w, `data: {"type":"response.completed","response":{"status":"completed"}}`+"\n\n")
		}))
		for _, plan := range []bool{false, true} {
			p, err := NewOpenAIResponsesProvider(OpenAIOptions{BaseURL: server.URL, Model: "test", PlanUsage: plan, Token: func(context.Context) (string, error) { return "test", nil }})
			if err != nil {
				t.Fatal(err)
			}
			for _, structured := range []bool{false, true} {
				req := ChatRequest{Model: "test", Messages: []Message{{Role: "user", Content: "sample"}}, StructuredOutputByteLimit: 8192}
				if structured {
					req.JSONSchema = []byte(`{"type":"object","properties":{"a":{"type":"string"}}}`)
				}
				count := 0
				out, err := p.StreamChat(t.Context(), req, func(string) error { count++; return nil })
				if plan && structured {
					var cloud *CloudError
					if !errors.As(err, &cloud) || cloud.Kind != kind || !cloud.HoldMotion() || count != 0 || out != "" {
						t.Fatalf("filler %q: invalid oversized result %v length %d calls %d", filler, err, len(out), count)
					}
				} else if err != nil || count != 1 || out != body {
					t.Fatalf("filler %q: unscoped limit %v", filler, err)
				}
			}
		}
		server.Close()
	}
}

func TestResponsesPlanWhitespaceBoundCountsRunsAcrossDeltas(t *testing.T) {
	stream := func(deltas ...string) io.Reader {
		var b strings.Builder
		for _, delta := range deltas {
			encoded, _ := json.Marshal(map[string]string{"type": "response.output_text.delta", "delta": delta})
			b.WriteString("data: " + string(encoded) + "\n\n")
		}
		b.WriteString(`data: {"type":"response.completed","response":{"status":"completed"}}` + "\n\n")
		return strings.NewReader(b.String())
	}
	for _, tc := range []struct {
		name     string
		deltas   []string
		longest  int
		rejected bool
	}{
		// Indented JSON and short gaps stay far below the bound.
		{"indented", []string{"{\n  \"a\": 1,\n  \"b\": [\n    2\n  ]\n}"}, 5, false},
		// A run at the bound is allowed, one more byte is not.
		{"at bound", []string{"{", strings.Repeat(" ", 100), strings.Repeat("\n", 156), "}"}, 256, false},
		{"over bound across deltas", []string{"{", strings.Repeat(" ", 200), "\t\r\n" + strings.Repeat(" ", 54), "}"}, 257, true},
		// Any other byte resets the run, so separate gaps never add up.
		{"separate gaps", []string{"{" + strings.Repeat(" ", 200), "\"x\"", strings.Repeat(" ", 200) + "}"}, 200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, limit := range []int{0, 8192} {
				var whitespace, longest int
				raw, err := consumeResponsesStream(stream(tc.deltas...), func(p ProviderProgress) {
					whitespace += p.OutputWhitespaceBytes
					longest = max(longest, p.LongestWhitespaceRun)
				}, limit)
				want := strings.Join(tc.deltas, "")
				if limit > 0 && tc.rejected {
					var cloud *CloudError
					if raw != "" || !errors.As(err, &cloud) || cloud.Kind != "plan_padding" {
						t.Fatalf("limit %d: raw=%q err=%v", limit, raw, err)
					}
				} else if err != nil || raw != want {
					t.Fatalf("limit %d: raw=%q err=%v", limit, raw, err)
				}
				if longest != tc.longest {
					t.Fatalf("limit %d: longest run %d, want %d", limit, longest, tc.longest)
				}
				if limit == 0 && whitespace != len(want)-len(strings.Map(func(r rune) rune {
					if strings.ContainsRune(" \t\r\n", r) {
						return -1
					}
					return r
				}, want)) {
					t.Fatalf("whitespace bytes %d", whitespace)
				}
			}
		})
	}
}

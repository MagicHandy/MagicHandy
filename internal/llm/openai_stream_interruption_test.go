package llm

import (
	"context"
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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, `data: {"type":"response.output_text.delta","delta":"{}"}`+"\n\n")
		_, _ = fmt.Fprintf(w, `data: {"type":"response.output_text.delta","delta":"%s"}`+"\n\n", strings.Repeat(" ", 8191))
		_, _ = fmt.Fprint(w, `data: {"type":"response.completed","response":{"status":"completed"}}`+"\n\n")
	}))
	defer server.Close()
	for _, plan := range []bool{false, true} {
		p, err := NewOpenAIResponsesProvider(OpenAIOptions{BaseURL: server.URL, Model: "test", PlanUsage: plan, Token: func(context.Context) (string, error) { return "test", nil }})
		if err != nil {
			t.Fatal(err)
		}
		for _, structured := range []bool{false, true} {
			req := ChatRequest{Model: "test", Messages: []Message{{Role: "user", Content: "sample"}}, StructuredOutputByteLimit: 8192}
			if structured {
				req.JSONSchema = []byte(`{"type":"object","properties":{}}`)
			}
			count := 0
			out, err := p.StreamChat(t.Context(), req, func(string) error { count++; return nil })
			if plan && structured {
				var cloud *CloudError
				if !errors.As(err, &cloud) || cloud.Kind != "plan_too_large" || count != 0 || out != "" {
					t.Fatalf("invalid oversized result %v length %d calls %d", err, len(out), count)
				}
			} else if err != nil || count != 1 || strings.TrimSpace(out) != "{}" {
				t.Fatalf("unscoped limit %v", err)
			}
		}
	}
}

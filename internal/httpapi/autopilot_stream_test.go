package httpapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

type planningStreamStub struct {
	llm.Provider
	bytes, whitespace int
	err               error
}

func (stub planningStreamStub) StreamChat(_ context.Context, req llm.ChatRequest, emit func(string) error) (string, error) {
	req.OnProgress(llm.ProviderProgress{Activity: true})
	req.OnProgress(llm.ProviderProgress{Activity: true, OutputBytes: stub.bytes, OutputWhitespaceBytes: stub.whitespace, LongestWhitespaceRun: stub.whitespace})
	if stub.err != nil {
		return "", stub.err
	}
	return "ok", emit("ok")
}

func TestAutopilotStreamDeadlinePreservesCancellation(t *testing.T) {
	for _, tc := range []struct {
		name            string
		bytes           int
		err             error
		canceled, trace bool
	}{
		{"before text", 0, context.DeadlineExceeded, false, true},
		{"draft", 123, fmt.Errorf("private detail: %w", context.DeadlineExceeded), false, true},
		{"canceled", 123, context.Canceled, true, false},
		{"stop races deadline", 123, context.DeadlineExceeded, true, false},
		{"ok", 2, nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			p := planningStreamObserver{Provider: planningStreamStub{err: tc.err, bytes: tc.bytes}, traces: diagnostics.NewTraceRing(4), segment: 4}
			progress, deltas := 0, 0
			out, err := p.StreamChat(ctx, llm.ChatRequest{OnProgress: func(llm.ProviderProgress) { progress++ }}, func(string) error { deltas++; return nil })
			if !errors.Is(err, tc.err) || progress != 2 || (tc.err == nil) != (out == "ok" && deltas == 1) {
				t.Fatalf("output %q callbacks %d progress %d err %v", out, deltas, progress, err)
			}
			if tc.err != nil && (out != "" || deltas != 0) {
				t.Fatal("draft escaped")
			}
			rows := p.traces.Rows()
			if !tc.trace {
				if len(rows) != 0 {
					t.Fatalf("unexpected trace %+v", rows)
				}
				return
			}
			if len(rows) != 1 || rows[0].Reason != "planner_stream_deadline" || rows[0].Planner.SegmentIndex != 4 {
				t.Fatalf("unexpected trace %+v", rows)
			}
			note := rows[0].Planner.Note
			if strings.Contains(note, "private") || !strings.Contains(note, fmt.Sprintf("output_bytes=%d", tc.bytes)) || strings.Contains(note, "first_text_ms=0") != (tc.bytes == 0) {
				t.Fatalf("unexpected note %s", note)
			}
		})
	}
}

func TestAutopilotStreamScopeAndOversizedTrace(t *testing.T) {
	s := &Server{traces: diagnostics.NewTraceRing(4)}
	stub := planningStreamStub{err: &llm.CloudError{Kind: "plan_too_large"}, bytes: 8200}
	for _, kind := range []chat.AutopilotKind{chat.AutopilotKindMotion, chat.AutopilotKindSpeech} {
		for _, provider := range []string{config.LLMProviderChatGPT, config.LLMProviderOllama} {
			wrapped := s.observePlanningStream(stub, kind, provider, 7)
			if _, ok := wrapped.(planningStreamObserver); ok != (provider == config.LLMProviderChatGPT && kind == chat.AutopilotKindMotion) {
				t.Fatal("incorrect observer scope")
			}
			_, err := wrapped.StreamChat(t.Context(), llm.ChatRequest{OnProgress: func(llm.ProviderProgress) {}}, nil)
			if !errors.Is(err, stub.err) {
				t.Fatal(err)
			}
		}
	}
	rows := s.traces.Rows()
	if len(rows) != 1 || rows[0].Reason != "planner_stream_limit" || rows[0].Planner.SegmentIndex != 7 || !strings.Contains(rows[0].Planner.Note, "output_bytes=8200") {
		t.Fatalf("bad trace %+v", rows)
	}
}

func TestAutopilotStreamPaddingTraceKeepsShapeOnly(t *testing.T) {
	s := &Server{traces: diagnostics.NewTraceRing(4)}
	stub := planningStreamStub{err: &llm.CloudError{Kind: "plan_padding"}, bytes: 300, whitespace: 290}
	wrapped := s.observePlanningStream(stub, chat.AutopilotKindMotion, config.LLMProviderChatGPT, 3)
	if _, err := wrapped.StreamChat(t.Context(), llm.ChatRequest{OnProgress: func(llm.ProviderProgress) {}}, nil); !errors.Is(err, stub.err) {
		t.Fatal(err)
	}
	rows := s.traces.Rows()
	if len(rows) != 1 || rows[0].Reason != "planner_stream_padding" || rows[0].Planner.SegmentIndex != 3 ||
		!strings.Contains(rows[0].Planner.Note, "output_bytes=300 whitespace_bytes=290 longest_whitespace=290") {
		t.Fatalf("bad trace %+v", rows)
	}
}

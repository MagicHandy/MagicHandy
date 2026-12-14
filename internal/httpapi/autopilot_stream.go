package httpapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

func (s *Server) observePlanningStream(p llm.Provider, kind chat.AutopilotKind, provider string, segment int) llm.Provider {
	if kind == chat.AutopilotKindMotion && provider == config.LLMProviderChatGPT && s.traces != nil {
		return planningStreamObserver{Provider: p, traces: s.traces, segment: segment}
	}
	return p
}

// Streaming Responses traffic can start long before a complete proposal
// is deliverable. Record only timing and counts, never buffered content.
// Keep a Stop cancellation distinct from a provider deadline.
type planningStreamObserver struct {
	llm.Provider
	traces  *diagnostics.TraceRing
	segment int
}

func (p planningStreamObserver) StreamChat(ctx context.Context, req llm.ChatRequest, emit func(string) error) (string, error) {
	start := time.Now()
	var firstEvent, firstText, lastText, lastEvent int64
	var bytes, whitespace, longest int
	progress := req.OnProgress
	req.OnProgress = func(event llm.ProviderProgress) {
		if event.Activity {
			lastEvent = max(1, time.Since(start).Milliseconds())
			if firstEvent == 0 {
				firstEvent = lastEvent
			}
			if event.OutputBytes > 0 {
				if firstText == 0 {
					firstText = lastEvent
				}
				lastText = lastEvent
				bytes += event.OutputBytes
				whitespace += event.OutputWhitespaceBytes
				longest = max(longest, event.LongestWhitespaceRun)
			}
		}
		if progress != nil {
			progress(event)
		}
	}
	raw, err := p.Provider.StreamChat(ctx, req, emit)
	if reason := planningStreamRejection(ctx, err); reason != "" {
		p.traces.Record(diagnostics.MotionTraceRow{
			Source: "autopilot", Reason: reason,
			Planner: &diagnostics.MotionTracePlanner{
				Mode: "autopilot", Event: reason, SegmentIndex: p.segment,
				DurationMillis: time.Since(start).Milliseconds(),
				Note:           fmt.Sprintf("first_event_ms=%d first_text_ms=%d last_text_ms=%d last_event_ms=%d output_bytes=%d whitespace_bytes=%d longest_whitespace=%d", firstEvent, firstText, lastText, lastEvent, bytes, whitespace, longest),
			},
		})
	}
	return raw, err
}

func planningStreamRejection(ctx context.Context, err error) string {
	if ctx.Err() == context.Canceled {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "planner_stream_deadline"
	}
	var cloud *llm.CloudError
	if errors.As(err, &cloud) {
		switch cloud.Kind {
		case "plan_too_large":
			return "planner_stream_limit"
		case "plan_padding":
			return "planner_stream_padding"
		}
	}
	return ""
}

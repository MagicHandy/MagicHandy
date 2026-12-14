package voice

import (
	"context"
	"testing"
	"time"
)

func TestTranscriptionWaitLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name     string
		complete func(*PendingRequest)
		state    string
	}{
		{"recognized", func(p *PendingRequest) {
			_ = p.completeTranscript(Response{Candidates: []TranscriptCandidate{{Text: "hello", Confidence: 1}}})
		}, RequestStateDone},
		{"silent", func(p *PendingRequest) { _ = p.completeTranscript(Response{Rejected: RejectedNoSpeech}) }, RequestStateDone},
		{"cancel", func(p *PendingRequest) { p.markCanceled() }, RequestStateCanceled},
		{"invalidate", func(p *PendingRequest) { p.invalidate() }, RequestStateCanceled},
		{"error", func(p *PendingRequest) { p.fail(&WorkerError{}) }, RequestStateFailed},
		{"malformed", func(p *PendingRequest) { p.failAndCancel(&WorkerError{}) }, RequestStateFailed},
		{"expiry", func(p *PendingRequest) { p.timeOut(&WorkerError{}) }, RequestStateFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &PendingRequest{Role: RoleASR, Type: RequestTranscribe, state: RequestStateQueued}
			canceled, cancel := context.WithCancel(t.Context())
			cancel()
			p.Wait(canceled)
			if p.Snapshot().State != RequestStateQueued {
				t.Fatal("observer canceled the job")
			}
			done := p.finished
			ctx, release := context.WithTimeout(t.Context(), 2*time.Second)
			defer release()
			results := make(chan string, 2)
			for range 2 {
				go func() { p.Wait(ctx); results <- p.Snapshot().State }()
			}
			tc.complete(p)
			select {
			case <-done:
			default:
				t.Fatal("completion did not wake waiters")
			}
			for range 2 {
				if state := <-results; state != tc.state {
					t.Fatalf("terminal state = %s", state)
				}
			}
			p.Wait(ctx)
			if ctx.Err() != nil {
				t.Fatal("wait exceeded deadline")
			}
			p.invalidate()
			p.invalidate()
			if got := p.Snapshot(); got.State != RequestStateCanceled || len(got.Transcript) != 0 {
				t.Fatal("Stop retained a candidate")
			}
		})
	}
}

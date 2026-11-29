package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

type edgeButtonProvider struct {
	scriptedLLMProvider
	calls    atomic.Int32
	atTwenty atomic.Int32
	started  chan struct{}
	release  chan struct{}
}

func (p *edgeButtonProvider) StreamChat(_ context.Context, req llm.ChatRequest, _ func(string) error) (string, error) {
	var input struct {
		Current int `json:"current_pace"`
	}
	if len(req.Messages) > 0 && json.Unmarshal([]byte(req.Messages[len(req.Messages)-1].Content), &input) == nil && input.Current == 20 {
		p.atTwenty.Add(1)
	}
	if p.calls.Add(1) == 1 && p.started != nil {
		close(p.started)
		<-p.release
	}
	return `{"gentler":15,"faster":24}`, nil
}

func newEdgeButtonFixture(t *testing.T, p llm.Provider, level string) (*Server, string) {
	t.Helper()
	fake := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{LLMProvider: p, Transport: fake, MotionTransport: fake, MotionSimulated: true})
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.Motion.SpeedMinPercent, c.Motion.SpeedMaxPercent = 1, 100
		c.LLM.LocalCapabilityLevel = level
		c.LLM.LlamaCPPContextSize, c.LLM.MaxOutputTokens = 65536, 1024
		return c
	})
	for _, step := range []struct{ path, body string }{{"/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":80}`}, {"/api/motion/edge", "{}"}} {
		r := personalizationRequest(t, s, http.MethodPost, step.path, step.body)
		if r.Code != 200 {
			t.Fatal(r.Body.String())
		}
	}
	return s, s.modes.Status().EdgeHold.ID
}

func TestPreparedEdgeButtonsRemainHypotheticalUntilPressed(t *testing.T) {
	p := &edgeButtonProvider{}
	s, id := newEdgeButtonFixture(t, p, config.ModelCapabilityAdvanced)
	s.edgePaces.mu.Lock()
	work := s.edgePaces.work
	s.edgePaces.mu.Unlock()
	if work == nil {
		t.Fatal("missing preparation")
	}
	select {
	case <-work.done:
	case <-time.After(3 * time.Second):
		t.Fatal("preparation timed out")
	}
	if work.err != nil || p.calls.Load() != 1 {
		t.Fatal(work.err, p.calls.Load())
	}
	session, _ := s.chatLog.ActiveSessionIDContext(t.Context())
	samples, err := s.chatLog.RecentEdgePaces(t.Context(), session, false)
	if err != nil || len(samples) != 0 || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 20 {
		t.Fatal(samples, err)
	}
	paid := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/pace?action=faster&hold_id="+id, "{}")
	if paid.Code != 200 || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 24 {
		t.Fatal(paid.Body.String())
	}
	samples, err = s.chatLog.RecentEdgePaces(t.Context(), session, false)
	if err != nil || len(samples) != 1 || samples[0].Before != 20 || samples[0].After != 24 {
		t.Fatal(samples, err)
	}
	if p.atTwenty.Load() != 1 {
		t.Fatal("a prepared press made a duplicate model request")
	}
	stopMotion(t, s)
	post := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/pace?action=gentler&hold_id="+id, "{}")
	if post.Code != 409 {
		t.Fatal(post.Code)
	}
	samples, err = s.chatLog.RecentEdgePaces(t.Context(), session, false)
	if err != nil || len(samples) != 1 {
		t.Fatal(samples, err)
	}
}

func TestPauseAndStopWinWhileEdgeButtonWaitsForModel(t *testing.T) {
	for _, route := range []string{"/api/motion/edge?style=still", "/api/motion/stop", "/api/motion/edge/resume"} {
		t.Run(route, func(t *testing.T) {
			p := &edgeButtonProvider{started: make(chan struct{}), release: make(chan struct{})}
			s, id := newEdgeButtonFixture(t, p, config.ModelCapabilitySimple)
			if p.calls.Load() != 0 {
				t.Fatal("unexpected speculative inference")
			}
			result := make(chan int, 1)
			go func() {
				result <- personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/pace?action=faster&hold_id="+id, "{}").Code
			}()
			select {
			case <-p.started:
			case <-time.After(3 * time.Second):
				close(p.release)
				t.Fatal("missing provider request")
			}
			ctrl := personalizationRequest(t, s, http.MethodPost, route, "{}")
			close(p.release)
			if ctrl.Code != 200 {
				t.Fatal(ctrl.Body.String())
			}
			select {
			case code := <-result:
				if code != 409 {
					t.Fatal(code)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("outstanding button did not return")
			}
			session, _ := s.chatLog.ActiveSessionIDContext(t.Context())
			if evidence, err := s.chatLog.RecentEdgePaces(t.Context(), session, false); err != nil || len(evidence) != 0 {
				t.Fatal(evidence, err)
			}
		})
	}
}

func TestEdgeEntryUsesSameChatFeedbackAfterAppRestart(t *testing.T) {
	s, id := newEdgeButtonFixture(t, &edgeButtonProvider{}, config.ModelCapabilitySimple)
	session, err := s.chatLog.ActiveSessionIDContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.chatLog.SaveSession(session); err != nil {
		t.Fatal(err)
	}
	result := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/pace?action=gentler&hold_id="+id, "{}")
	if result.Code != 200 || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 15 {
		t.Fatal(result.Code, result.Body.String())
	}
	stopMotion(t, s)
	dir := s.store.DataDir()
	s.Close()
	store, err := config.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fake := transport.NewFake()
	reopened := newTestServerWithStore(t, store, Runtime{LLMProvider: &edgeButtonProvider{}, Transport: fake, MotionTransport: fake, MotionSimulated: true})
	entry := func() int {
		t.Helper()
		for _, step := range []struct{ path, body string }{{"/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":80}`}, {"/api/motion/edge", "{}"}} {
			resp := personalizationRequest(t, reopened, http.MethodPost, step.path, step.body)
			if resp.Code != 200 {
				t.Fatal(resp.Body.String())
			}
		}
		return reopened.currentMotionEngine().Snapshot().Target.SpeedPercent
	}
	if got := entry(); got != 17 {
		t.Fatalf("expected a freshly fitted 17%% hold, got %d", got)
	}
	stopMotion(t, reopened)
	if _, err = reopened.chatLog.CreateSession(false); err != nil {
		t.Fatal(err)
	}
	if got := entry(); got != 20 {
		t.Fatalf("another chat inherited a previous adjustment: %d", got)
	}
}

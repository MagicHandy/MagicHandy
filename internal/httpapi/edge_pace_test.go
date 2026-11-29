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

func newEdgeButtonFixture(t *testing.T, p llm.Provider, level, planner string) (*Server, string) {
	t.Helper()
	fake := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{LLMProvider: p, Transport: fake, MotionTransport: fake, MotionSimulated: true})
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.Motion.SpeedMinPercent, c.Motion.SpeedMaxPercent = 1, 100
		c.LLM.LocalCapabilityLevel = level
		c.LLM.MotionPlanner.Provider = planner
		if planner == config.MotionPlannerDecisions {
			c.LLM.MotionPlanner.ContextPolicy = config.ContextTechnical
		}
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
	s, id := newEdgeButtonFixture(t, p, config.ModelCapabilityAdvanced, "conversation")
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

func TestFailedEdgePreparationCanRecoverOnTheSameHold(t *testing.T) {
	p := &scriptedLLMProvider{responses: []string{"{}", `{"gentler":18,"faster":22}`}}
	s, _ := newEdgeButtonFixture(t, p, config.ModelCapabilityAdvanced, "conversation")
	s.edgePaces.wg.Wait()
	for range 20 {
		s.prepareEdgePaces()
	}
	s.edgePaces.wg.Wait()
	if p.callCount() != 1 {
		t.Fatalf("rapid preparation retried a failed provider %d times", p.callCount())
	}
	s.edgePaces.mu.Lock()
	s.edgePaces.work.retryAt = time.Now().Add(-time.Second)
	s.edgePaces.mu.Unlock()
	s.prepareEdgePaces()
	s.edgePaces.wg.Wait()
	if p.callCount() != 2 {
		t.Fatalf("next preparation did not retry the failed proposal: %d provider calls", p.callCount())
	}
	s.edgePaces.mu.Lock()
	work := s.edgePaces.work
	s.edgePaces.mu.Unlock()
	if work == nil || work.err != nil || work.choices.Faster != 22 || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 20 {
		t.Fatal("the retry must prepare a usable choice and leave the current hold alone")
	}
}

func TestEdgeButtonCanUseModelDuringPreparationCooldown(t *testing.T) {
	p := &scriptedLLMProvider{responses: []string{"{}", `{"gentler":18,"faster":22}`, `{"gentler":20,"faster":24}`}}
	s, id := newEdgeButtonFixture(t, p, config.ModelCapabilityAdvanced, "conversation")
	s.edgePaces.wg.Wait()
	press := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/pace?action=faster&hold_id="+id, "{}")
	if press.Code != http.StatusOK || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 22 {
		t.Fatal("an explicit press was delayed by a failed preload", press.Body.String())
	}
}

type preemptedPaceProvider struct {
	scriptedLLMProvider
	started chan struct{}
	calls   atomic.Int32
}

func (p *preemptedPaceProvider) StreamChat(ctx context.Context, _ llm.ChatRequest, _ func(string) error) (string, error) {
	if p.calls.Add(1) == 1 {
		close(p.started)
		<-ctx.Done()
		return "", ctx.Err()
	}
	return `{"gentler":18,"faster":22}`, nil
}

func TestPreemptedEdgePreparationImmediatelyRetriesOnTheSameHold(t *testing.T) {
	p := &preemptedPaceProvider{started: make(chan struct{})}
	s, _ := newEdgeButtonFixture(t, p, config.ModelCapabilityAdvanced, "conversation")
	select {
	case <-p.started:
	case <-time.After(3 * time.Second):
		t.Fatal("the first preload did not start")
	}
	_, _, release, err := s.llmRequests.acquire(t.Context(), llmRequestInteractive)
	if err != nil {
		t.Fatal(err)
	}
	release()
	s.edgePaces.wg.Wait()
	s.prepareEdgePaces()
	s.edgePaces.wg.Wait()
	if p.calls.Load() != 2 || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 20 {
		t.Fatal("chat preemption blocked speculation or changed the live hold")
	}
}

func TestDecisionsEdgeButtonsUseConversationCapabilityForPreparation(t *testing.T) {
	for _, level := range config.ModelCapabilityLevels() {
		t.Run(level, func(t *testing.T) {
			p := &edgeButtonProvider{}
			s, id := newEdgeButtonFixture(t, p, level, config.MotionPlannerDecisions)
			s.edgePaces.wg.Wait()
			var expected int32
			if level == config.ModelCapabilityAdvanced || level == config.ModelCapabilityAdvancedNoReasoning {
				expected = 1
			}
			if got := p.calls.Load(); got != expected {
				t.Fatalf("got %d speculative requests for %s conversation model", got, level)
			}
			resp := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/pace?action=faster&hold_id="+id, "{}")
			if resp.Code != http.StatusOK || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 24 {
				t.Fatalf("button did not use the conversation model: %d %s", resp.Code, resp.Body.String())
			}
		})
	}
}

func TestEdgeControlsFollowChangedRunningSpeedLimits(t *testing.T) {
	s, id := newEdgeButtonFixture(t, &edgeButtonProvider{}, config.ModelCapabilitySimple, "conversation")
	for _, tc := range []struct {
		limits                           string
		minimum, maximum, pace, previous int
	}{
		{`{"speed_min_percent":12,"speed_max_percent":18}`, 12, 18, 18, 18},
		{`{"speed_min_percent":27,"speed_max_percent":60}`, 27, 60, 27, 60},
		{`{"speed_min_percent":1,"speed_max_percent":100}`, 1, 80, 27, 80},
	} {
		resp := personalizationRequest(t, s, http.MethodPost, "/api/motion/quick", tc.limits)
		if resp.Code != http.StatusOK {
			t.Fatal(resp.Body.String())
		}
		hold := s.modes.Status().EdgeHold
		if hold == nil || hold.ID != id || hold.MinimumPace != tc.minimum || hold.MaximumPace != tc.maximum || hold.HoldingPace != tc.pace || hold.PreviousPace != tc.previous {
			t.Fatalf("limits %s produced %+v", tc.limits, hold)
		}
		input, ok := s.modes.EdgePaceSnapshot()
		if !ok || input.Minimum != tc.minimum || input.Maximum != tc.maximum || input.Previous != tc.previous {
			t.Fatalf("button planner limits %s produced %+v", tc.limits, input)
		}
	}
}

func TestPauseAndStopWinWhileEdgeButtonWaitsForModel(t *testing.T) {
	for _, route := range []string{"/api/motion/edge?style=still", "/api/motion/stop", "/api/motion/edge/resume"} {
		t.Run(route, func(t *testing.T) {
			p := &edgeButtonProvider{started: make(chan struct{}), release: make(chan struct{})}
			s, id := newEdgeButtonFixture(t, p, config.ModelCapabilitySimple, "conversation")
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
	s, id := newEdgeButtonFixture(t, &edgeButtonProvider{}, config.ModelCapabilitySimple, "conversation")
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

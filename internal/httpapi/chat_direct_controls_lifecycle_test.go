package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func TestAdmittedChatPauseRaces(t *testing.T) {
	for _, scenario := range []string{"browser_disconnected", "earlier_chat_retarget", "new_manual_retarget", "owner_changed", "new_stream", "emergency_stop"} {
		t.Run(scenario, func(t *testing.T) {
			s, _ := newEdgeButtonFixture(t, &scriptedLLMProvider{}, config.ModelCapabilitySimple, "conversation")
			saveSettings(t, s.store, func(c config.Settings) config.Settings {
				c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
				return c
			})
			session, err := s.chatLog.ActiveSessionIDContext(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			turnCtx, finish, err := s.chatWorkspace.BeginTurn(t.Context(), session)
			if err != nil {
				t.Fatal(err)
			}
			defer finish()
			release, admitted := s.modes.BeginUserResume()
			if !admitted {
				t.Fatal("fixture could not hold the control gate")
			}
			defer release(false)
			ctx, disconnect := context.WithCancel(t.Context())
			defer disconnect()
			response := startDirectPauseRequest(ctx, s, "0")
			waitForChatPauseIntent(t, s)
			changeWhilePauseWaits(turnCtx, t, s, scenario, disconnect)
			release(false)
			select {
			case result := <-response:
				checkChatPauseRace(turnCtx, t, s, scenario, session, result)
			case <-time.After(3 * time.Second):
				t.Fatal("admitted Pause did not finish")
			}
		})
	}
}

func changeWhilePauseWaits(turnCtx context.Context, t *testing.T, s *Server, scenario string, disconnect func()) {
	t.Helper()
	engine := s.currentMotionEngine()
	state := engine.Snapshot()
	switch scenario {
	case "browser_disconnected":
		disconnect()
	case "earlier_chat_retarget":
		// The previously admitted reply finally tries to apply its proposal.
		target := state.Target
		target.Source, target.SpeedPercent = "chat", 35
		updated, err := engine.ApplyTarget(turnCtx, target, "chat_target")
		if !errors.Is(err, context.Canceled) || updated.PlanID != state.PlanID {
			t.Fatal("superseded chat proposal changed the plan", err)
		}
	case "new_manual_retarget":
		target := state.Target
		target.Source, target.SpeedPercent = motion.TargetSourceManualUI, 35
		updated, err := engine.ApplyTarget(t.Context(), target, "manual_target")
		if err != nil || updated.PlanID == state.PlanID || updated.StreamID != state.StreamID {
			t.Fatal("fixture failed to retarget the same stream", err)
		}
	case "owner_changed":
		_, changed, err := s.controller.BeginTakeover(controllerIdentity{clientID: "another-browser"})
		if err != nil || !changed {
			t.Fatal("fixture failed to change controller", err)
		}
	case "new_stream":
		if _, err := engine.Stop(t.Context(), "fixture_replace"); err != nil {
			t.Fatal(err)
		}
		replacement, err := engine.Start(t.Context(), state.Target, state.Settings)
		if err != nil || replacement.StreamID == state.StreamID {
			t.Fatal("fixture failed to replace playback", err)
		}
	case "emergency_stop":
		stopMotion(t, s)
	}
}

func checkChatPauseRace(turnCtx context.Context, t *testing.T, s *Server, scenario, session string, result *httptest.ResponseRecorder) {
	t.Helper()
	state := s.currentMotionEngine().Snapshot()
	switch scenario {
	case "browser_disconnected", "earlier_chat_retarget":
		if !state.StillHold || state.Running || turnCtx.Err() == nil || s.stopSequence.Load() != 0 {
			t.Fatalf("admitted Pause lost its run: running=%v held=%v replyCanceled=%v status=%d", state.Running, state.StillHold, turnCtx.Err() != nil, result.Code)
		}
		if scenario == "browser_disconnected" {
			history, err := s.chatLog.RecentSession(session, 2)
			if err != nil || len(history) != 2 || history[1].Content != chatPauseReply("") {
				t.Fatal("disconnected client lost the Pause receipt", history, err)
			}
		} else {
			assertDirectPauseReceipt(t, result)
		}
	case "emergency_stop":
		if state.Running || state.Paused || result.Code != http.StatusConflict || s.stopSequence.Load() != 1 {
			t.Fatal("Emergency Stop left a resume destination or a stale Pause receipt", state.Running, state.Paused, result.Code)
		}
	default:
		if !state.Running || state.StillHold || result.Code != http.StatusConflict || s.stopSequence.Load() != 0 {
			t.Fatalf("Pause overtook a newer controller or target: running=%v held=%v status=%d", state.Running, state.StillHold, result.Code)
		}
	}
}

func startDirectPauseRequest(ctx context.Context, s *Server, epoch string) <-chan *httptest.ResponseRecorder {
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		req := withController(httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/chat/stream", strings.NewReader(`{"message":"Pause"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(stopSequenceHeader, epoch)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		result <- w
	}()
	return result
}

func TestChatPauseAfterAnOlderTargetCommitted(t *testing.T) {
	s, _ := newEdgeButtonFixture(t, &scriptedLLMProvider{}, config.ModelCapabilitySimple, "conversation")
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
		return c
	})
	oldTurn, finish, err := s.chatWorkspace.BeginTurn(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	engine := s.currentMotionEngine()
	target := engine.Snapshot().Target
	target.Source, target.SpeedPercent = "chat", 35
	if _, err := engine.ApplyTarget(oldTurn, target, "chat_target"); err != nil {
		t.Fatal(err)
	}
	assertDirectPauseReceipt(t, <-startDirectPauseRequest(t.Context(), s, "0"))
	if !engine.Snapshot().StillHold || oldTurn.Err() == nil {
		t.Fatal("the earlier committed edit kept running")
	}
	w := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/resume?style=still", "{}")
	if w.Code != http.StatusOK || engine.Snapshot().Target.SpeedPercent != target.SpeedPercent {
		t.Fatal("Return lost the accepted chat target", w.Code, engine.Snapshot().Target)
	}
}

func TestDuplicateChatPauseWhileDeviceAcknowledgementIsPending(t *testing.T) {
	owner := &blockingStopTransport{Fake: transport.NewFake(), started: make(chan struct{}), release: make(chan struct{})}
	s := newTestServerWithRuntime(t, Runtime{Transport: owner, MotionTransport: owner})
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
		c.LLM.LlamaCPPContextSize, c.LLM.MaxOutputTokens = 65536, 1024
		return c
	})
	unblock := sync.OnceFunc(func() { close(owner.release) })
	defer unblock()
	callMotion(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":42}`)
	start := len(owner.Commands())
	first := startDirectPauseRequest(t.Context(), s, "0")
	select {
	case <-owner.started:
	case <-time.After(3 * time.Second):
		t.Fatal("Pause never reached the device")
	}
	if s.currentMotionEngine().Snapshot().StillHold {
		t.Fatal("a pending device acknowledgement was reported as a confirmed hold")
	}
	select {
	case stale := <-startDirectPauseRequest(t.Context(), s, "12"):
		if stale.Code != http.StatusConflict || s.stopSequence.Load() != 0 {
			t.Fatal("a stale Pause entered the pending device hold", stale.Code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a stale Pause waited on the device acknowledgement")
	}
	revision := func() uint64 {
		s.controller.mu.Lock()
		defer s.controller.mu.Unlock()
		return s.controller.revision
	}
	prior := revision()
	second := startDirectPauseRequest(t.Context(), s, "0")
	deadline := time.Now().Add(3 * time.Second)
	for revision() == prior && s.stopSequence.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if revision() == prior && s.stopSequence.Load() == 0 {
		t.Fatal("duplicate did not reach admission while the device was waiting")
	}
	unblock()
	one, two := <-first, <-second
	if epoch := s.stopSequence.Load(); epoch != 0 {
		t.Fatalf("overlapping exact Pause became global Stop: epoch=%d status=%d/%d", epoch, one.Code, two.Code)
	}
	assertDirectPauseReceipt(t, one)
	assertDirectPauseReceipt(t, two)
	stops := 0
	for _, action := range owner.Commands()[start:] {
		if action.Kind == transport.CommandKindStop {
			stops++
		}
	}
	w := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/resume?style=still", "{}")
	if stops != 1 || w.Code != http.StatusOK || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 42 {
		t.Fatal("the two requests did not share the same device hold and destination", stops, w.Code)
	}
}

func waitForChatPauseIntent(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if edge := s.modes.Status().EdgeHold; edge != nil && strings.HasPrefix(edge.Message, "Paused.") {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("Pause did not enter the mode control gate")
}

func TestReaffirmedAutopilotPauseRetainsItsSourceAndDestination(t *testing.T) {
	fake := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{LLMProvider: &automaticEdgeTestProvider{action: chat.EdgePause}, Transport: fake, MotionTransport: fake, MotionSimulated: true})
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
		c.LLM.LlamaCPPContextSize, c.LLM.MaxOutputTokens = 65536, 1024
		return c
	})
	startAutopilotEdgeFixture(t, s, true)
	awaitAutopilotEdge(t, s, chat.EdgePause, 15*time.Second)
	held := s.currentMotionEngine().Snapshot()
	session, err := s.chatLog.ActiveSessionIDContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	commands := len(fake.Commands())
	ack := postChatStream(t, s, `{"message":"Pause"}`)
	if !strings.Contains(ack, `"state":"deterministic_pause"`) || !strings.Contains(ack, `"ok":true`) || len(fake.Commands()) != commands {
		t.Fatal("reaffirming an Autopilot pause repeated the device operation", ack)
	}
	id, turn := s.modes.BeginEdgeChat(session)
	if turn == nil || turn.State != "still" || !turn.AutopilotHold {
		t.Fatal("reaffirmation lost the original Autopilot pause receipt", turn)
	}
	s.modes.NotifyChatActivityComplete(id)
	w := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/resume?style=still", "{}")
	current := s.currentMotionEngine().Snapshot()
	if w.Code != http.StatusOK || !current.Running || current.StillHold || current.Target.SpeedPercent != held.Target.SpeedPercent || current.Target.PatternID != held.Target.PatternID {
		t.Fatal("Return lost the original destination after reaffirmation", w.Code, current.Target)
	}
}

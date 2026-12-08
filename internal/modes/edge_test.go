package modes

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

type edgeTestEngine struct{ *fakeEngine }

func (e edgeTestEngine) snapshotLocked() motion.ActiveMotionState {
	state := motion.ActiveMotionState{Running: e.running, Paused: e.paused, Target: e.target, PlanID: fmt.Sprint(len(e.targets)), CurrentSample: &motion.MotionSample{PositionPercent: 50}}
	if e.target.TempoOnly && e.target.Tempo != nil {
		state.Tempo = &motion.TempoReadout{LevelPercent: 60}
		if e.target.Tempo.Mode == motion.TempoModeSteady {
			state.Tempo.LevelPercent = float64(e.target.Tempo.LevelPercent)
		}
	}
	return state
}

func TestTempoEdgeKeepsNativeMotionAndReturnsTheSavedRoutine(t *testing.T) {
	for _, style := range []string{"manual", "previous", "gentle"} {
		t.Run(style, func(t *testing.T) {
			m, e, clock := edgeManager(t)
			previous := motion.TempoSpec{Mode: motion.TempoModeRoutine, Routine: "wandering", Seed: 3721}
			e.target = motion.MotionTarget{TempoOnly: true, Tempo: &previous}
			if style != "manual" {
				m.loop.mode = ModeAutopilot
				m.options.DecideEdge = func(_ context.Context, input EdgeInput) (EdgeDecision, error) {
					if !input.TempoOnly || input.PreviousSpeed != 60 || input.SpeedMin != 1 || input.RangeMin != 0 || input.RangeMax != 0 {
						t.Fatalf("native Edge input = %+v", input)
					}
					return EdgeDecision{HoldSeconds: 12, ResumeSpeed: 30, ResumeStyle: style}, nil
				}
			}
			if _, err := m.ActivateEdge(t.Context()); err != nil {
				t.Fatal(err)
			}
			if hold := e.Snapshot().Target; !hold.TempoOnly || hold.Flow != nil || hold.Tempo.Mode != motion.TempoModeSteady || hold.Tempo.LevelPercent != 20 {
				t.Fatalf("native hold = %+v", hold)
			}
			if style == "manual" {
				if _, err := m.ResumeEdge(t.Context()); err != nil {
					t.Fatal(err)
				}
			} else {
				m.tickEdge(t.Context())
				clock.Advance(13 * time.Second)
				m.tickEdge(t.Context())
			}
			got := e.Snapshot().Target
			want := previous
			if style == "gentle" {
				want = motion.TempoSpec{Mode: motion.TempoModeSteady, LevelPercent: 30}
			}
			if !got.TempoOnly || got.Tempo == nil || !got.Tempo.Equal(want) || m.Status().EdgeHold != nil {
				t.Fatalf("return = %+v, status=%+v", got, m.Status().EdgeHold)
			}
		})
	}
}
func (e edgeTestEngine) Snapshot() motion.ActiveMotionState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked()
}
func (e edgeTestEngine) ApplyTargetIfCurrent(ctx context.Context, target motion.MotionTarget, reason, planID string) (motion.ActiveMotionState, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		return e.snapshotLocked(), ctx.Err()
	}
	if !e.running || e.paused || planID != fmt.Sprint(len(e.targets)) {
		return e.snapshotLocked(), errors.New("stale or stopped motion")
	}
	if e.targetErr != nil {
		return e.snapshotLocked(), e.targetErr
	}
	e.target = target
	e.targets = append(e.targets, target)
	e.reasons = append(e.reasons, reason)
	return e.snapshotLocked(), nil
}

func edgeManager(t *testing.T) (*Manager, edgeTestEngine, *fakeClock) {
	t.Helper()
	clock := &fakeClock{now: time.Now()}
	engine := edgeTestEngine{&fakeEngine{running: true, target: motion.MotionTarget{PatternID: motion.PatternStroke, SpeedPercent: 50}}}
	m, err := NewManager(Options{Ensure: func(context.Context) (Engine, error) { return engine, nil }, Current: func() Engine { return engine }, Settings: func() config.MotionSettings {
		s := config.DefaultSettings().Motion
		s.SpeedMinPercent, s.SpeedMaxPercent = 5, 95
		return s
	}, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Shutdown)
	return m, engine, clock
}

func TestEdgeImmediateHoldAndManualReturn(t *testing.T) {
	m, e, _ := edgeManager(t)
	m.options.DecideEdge = func(context.Context, EdgeInput) (EdgeDecision, error) {
		t.Fatal("manual hold called a model")
		return EdgeDecision{}, nil
	}
	status, err := m.ActivateEdge(t.Context())
	if err != nil || status.EdgeHold == nil || status.EdgeHold.Automatic {
		t.Fatalf("%+v %v", status, err)
	}
	if got := e.Snapshot(); got.Target.SpeedPercent != 20 || got.Target.Flow == nil || got.Target.Flow.PaceVariationPercent != 0 {
		t.Fatalf("not a gentle semantic hold: %+v", got.Target)
	}
	if !m.tickEdge(t.Context()) {
		t.Fatal("hold allowed the normal planner")
	}
	if _, err = m.ActivateEdge(t.Context()); err != nil {
		t.Fatal("duplicate activation must keep holding")
	}
	status, err = m.ResumeEdge(t.Context())
	if err != nil || status.EdgeHold != nil || e.Snapshot().Target.PatternID != motion.PatternStroke || e.Snapshot().Target.SpeedPercent != 50 {
		t.Fatalf("return: %+v %v", status, err)
	}
	starts, targets := e.counts()
	if starts != 0 || targets != 2 {
		t.Fatalf("unexpected starts=%d targets=%d", starts, targets)
	}
}

func TestAutopilotEdgeYieldsWhileModeSwitchOwnsControls(t *testing.T) {
	for _, pause := range []bool{false, true} {
		t.Run(fmt.Sprintf("pause=%t", pause), func(t *testing.T) {
			m, engine, _ := edgeManager(t)
			m.loop.mode = ModeAutopilot
			m.options.AutopilotSettings = func() config.AutopilotSettings {
				return config.AutopilotSettings{AllowEdgeControls: true}
			}
			turn, err := m.AutopilotEdgeTurn(m.loop.generation, engine.Snapshot().PlanID, "active")
			if err != nil {
				t.Fatal(err)
			}
			finishSwitch, admitted := m.beginModeStart()
			if !admitted {
				finishSwitch()
				t.Fatal("mode switch did not own the controls")
			}
			result := make(chan bool, 1)
			go func() {
				if pause {
					finishPause, granted := m.BeginEdgePause(turn)
					finishPause(false)
					result <- granted
					return
				}
				_, err := m.EnterEdgeFromChat(t.Context(), turn, 0, false)
				result <- err == nil
			}()
			select {
			case granted := <-result:
				finishSwitch()
				if granted {
					t.Fatal("an autonomous control overtook a mode switch")
				}
			case <-time.After(time.Second):
				finishSwitch()
				<-result
				t.Fatal("the mode loop waited on the switch that must drain it")
			}
			m.NotifyUserStop()
		})
	}
}

func TestRejectedAutopilotEdgeDefersNextPlanningBoundary(t *testing.T) {
	m, engine, clock := edgeManager(t)
	m.loop.mode = ModeAutopilot
	m.options.ApplyAutopilotEdge = func(context.Context, string, string, uint64) error { return ErrEdgeChanged }
	m.applyAutopilotChoice(t.Context(), engine, segmentChoice{edgeAction: "hold_still"}, m.loop.generation, "test")
	want := clock.Now().Add(restartBackoff)
	if !m.motion.planAt.Equal(want) || !m.motion.deadline.Equal(want) {
		t.Fatalf("running plan retries at %v with deadline %v, want %v", m.motion.planAt, m.motion.deadline, want)
	}
}

// An autonomous Edge control advances the mode generation before its device
// call. When that call then fails, the scheduler must still wait out its
// retry delay instead of asking the model again on the next tick.
func TestFailedAutopilotEdgeControlKeepsBackoff(t *testing.T) {
	for _, action := range []string{"pause", "enter"} {
		t.Run(action, func(t *testing.T) {
			m, engine, clock := edgeManager(t)
			m.loop.mode = ModeAutopilot
			m.options.AutopilotSettings = func() config.AutopilotSettings {
				return config.AutopilotSettings{AllowEdgeControls: true}
			}
			m.options.ApplyAutopilotEdge = func(ctx context.Context, _, plan string, generation uint64) error {
				turn, err := m.AutopilotEdgeTurn(generation, plan, "")
				if err != nil {
					return err
				}
				if action == "enter" {
					engine.mu.Lock()
					engine.targetErr = motion.ErrEdgeUnavailable
					engine.mu.Unlock()
					_, err = m.EnterEdgeFromChat(ctx, turn, 0, false)
					return err
				}
				finish, admitted := m.BeginEdgePause(turn)
				finish(false)
				if !admitted {
					return ErrEdgeChanged
				}
				return errors.New("the device did not confirm the pause")
			}
			before := m.loop.generation
			m.applyAutopilotChoice(t.Context(), engine, segmentChoice{edgeAction: action, edgePlanID: engine.Snapshot().PlanID}, before, "test")
			if m.loop.generation == before {
				t.Fatal("the Edge control did not advance the generation, so this test no longer covers the failure")
			}
			want := clock.Now().Add(restartBackoff)
			if !m.motion.nextRetry.Equal(want) || !m.motion.planAt.Equal(want) || !m.motion.deadline.Equal(want) {
				t.Fatalf("retry=%v plan=%v deadline=%v, want all %v", m.motion.nextRetry, m.motion.planAt, m.motion.deadline, want)
			}
			if m.events.lastEvent != "autopilot_edge_unavailable" {
				t.Fatalf("last trace = %q, want autopilot_edge_unavailable", m.events.lastEvent)
			}
			if m.user.paused || m.user.stopped {
				t.Fatalf("a failed control left paused=%t stopped=%t", m.user.paused, m.user.stopped)
			}
		})
	}
}

// A newer intent still wins after an autonomous Edge control fails: the
// failure must not stamp a retry delay onto a generation it does not own.
func TestFailedAutopilotEdgeControlYieldsToNewerIntent(t *testing.T) {
	m, engine, clock := edgeManager(t)
	m.loop.mode = ModeAutopilot
	m.options.AutopilotSettings = func() config.AutopilotSettings {
		return config.AutopilotSettings{AllowEdgeControls: true}
	}
	m.options.ApplyAutopilotEdge = func(_ context.Context, _, plan string, generation uint64) error {
		turn, err := m.AutopilotEdgeTurn(generation, plan, "")
		if err != nil {
			return err
		}
		finish, _ := m.BeginEdgePause(turn)
		finish(false)
		m.NotifyAutopilotSettingsChanged()
		return errors.New("the device did not confirm the pause")
	}
	m.motion.planAt = clock.Now().Add(time.Second)
	m.applyAutopilotChoice(t.Context(), engine, segmentChoice{edgeAction: "pause", edgePlanID: engine.Snapshot().PlanID}, m.loop.generation, "test")
	if !m.motion.nextRetry.IsZero() || m.events.lastEvent == "autopilot_edge_unavailable" {
		t.Fatalf("a superseded failure set retry=%v trace=%q", m.motion.nextRetry, m.events.lastEvent)
	}
}

// Lock order for an autonomous Edge pause: the mode loop takes the control
// gate with TryLock and holds it through the device call; user Stop and Pause
// cancel the loop's operation first, so neither may wait on that call.
func TestUserControlOvertakesAutonomousEdgePauseInFlight(t *testing.T) {
	for _, control := range []string{"stop", "pause"} {
		t.Run(control, func(t *testing.T) {
			engine := &fakeEngine{}
			clock := &fakeClock{now: time.Unix(0, 0)}
			decider := &fakeDecider{decisions: []Decision{
				{Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30, DurationMillis: 8000}},
				{Hold: true, EdgeAction: "pause", EdgePlanID: "plan"},
			}}
			manager := newAutopilotManager(t, engine, clock, decider, nil)
			manager.options.AutopilotSettings = func() config.AutopilotSettings {
				return config.AutopilotSettings{AllowEdgeControls: true}
			}
			entered := make(chan struct{})
			manager.options.ApplyAutopilotEdge = func(ctx context.Context, _, plan string, generation uint64) error {
				turn, err := manager.AutopilotEdgeTurn(generation, plan, "")
				if err != nil {
					return err
				}
				finish, _ := manager.BeginEdgePause(turn)
				close(entered)
				<-ctx.Done() // a device call that returns only on cancellation
				finish(false)
				return ctx.Err()
			}
			if _, err := manager.Start(t.Context(), ModeAutopilot); err != nil {
				t.Fatalf("Start: %v", err)
			}
			waitForAutonomousStart(t, manager, engine)
			waitFor(t, 2*time.Second, func() bool {
				select {
				case <-entered:
					return true
				default:
					clock.Advance(time.Second)
					return false
				}
			})
			done := make(chan struct{})
			go func() {
				defer close(done)
				if control == "stop" {
					manager.NotifyUserStop()
					return
				}
				finish, admitted := manager.BeginUserPause()
				finish(admitted)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatalf("user %s waited on the autonomous Edge pause's device call", control)
			}
		})
	}
}

func TestEdgeAutopilotChoosesDurationAndReturn(t *testing.T) {
	for _, style := range []string{"previous", "gentle"} {
		t.Run(style, func(t *testing.T) {
			m, e, clock := edgeManager(t)
			m.loop.mode = ModeAutopilot
			calls := 0
			m.options.DecideEdge = func(context.Context, EdgeInput) (EdgeDecision, error) {
				calls++
				return EdgeDecision{HoldSeconds: 12, ResumeSpeed: 25, ResumeStyle: style}, nil
			}
			if _, err := m.ActivateEdge(t.Context()); err != nil {
				t.Fatal(err)
			}
			if calls != 0 {
				t.Fatal("activation waited for inference")
			}
			m.tickEdge(t.Context())
			clock.Advance(11 * time.Second)
			m.tickEdge(t.Context())
			if len(e.targets) != 1 || calls != 1 || m.Status().EdgeHold.ResumeAt == "" {
				t.Fatal("incorrect planned deadline")
			}
			clock.Advance(time.Second)
			m.tickEdge(t.Context())
			if m.Status().EdgeHold != nil || len(e.targets) != 2 || e.Snapshot().Target.SpeedPercent != 25 {
				t.Fatal("planned return not applied")
			}
			if (e.Snapshot().Target.Flow != nil) != (style == "gentle") {
				t.Fatal("return style ignored")
			}
			if e.Snapshot().Target.Source != ModeAutopilot {
				t.Fatal("return lost Autopilot ownership")
			}
		})
	}
}

func TestEdgeLatePlanCannotBeatNewerIntent(t *testing.T) {
	for _, action := range []string{"stop", "pause", "chat", "settings"} {
		t.Run(action, func(t *testing.T) {
			m, e, clock := edgeManager(t)
			m.loop.mode = ModeAutopilot
			entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			m.options.DecideEdge = func(context.Context, EdgeInput) (EdgeDecision, error) {
				close(entered)
				<-release
				return EdgeDecision{HoldSeconds: 8, ResumeSpeed: 50, ResumeStyle: "previous"}, nil
			}
			if _, err := m.ActivateEdge(t.Context()); err != nil {
				t.Fatal(err)
			}
			go func() { defer close(done); m.tickEdge(t.Context()) }()
			<-entered
			switch action {
			case "stop":
				m.NotifyUserStop()
				e.setState(false, false)
			case "pause":
				finish, _ := m.BeginUserPause()
				e.setState(true, true)
				finish(true)
			case "chat":
				id := m.NotifyChatActivity()
				m.NotifyChatActivityComplete(id)
			case "settings":
				m.NotifyAutopilotSettingsChanged()
			}
			close(release)
			<-done
			clock.Advance(time.Minute)
			m.tickEdge(t.Context())
			if _, targets := e.counts(); targets != 1 {
				t.Fatal("stale model result changed motion")
			}
			if status := m.Status().EdgeHold; status != nil && status.Automatic {
				t.Fatal("stale automatic return still armed")
			}
		})
	}
}

func TestEdgeFailureNeverRestartsOrEscalates(t *testing.T) {
	for _, failure := range []string{"model", "invalid", "disconnected", "new_plan"} {
		t.Run(failure, func(t *testing.T) {
			m, e, clock := edgeManager(t)
			m.loop.mode = ModeAutopilot
			m.options.DecideEdge = func(context.Context, EdgeInput) (EdgeDecision, error) {
				if failure == "model" {
					return EdgeDecision{}, errors.New("refused")
				}
				if failure == "invalid" {
					return EdgeDecision{HoldSeconds: 8, ResumeSpeed: 100, ResumeStyle: "previous"}, nil
				}
				return EdgeDecision{HoldSeconds: 8, ResumeSpeed: 25, ResumeStyle: "previous"}, nil
			}
			if _, err := m.ActivateEdge(t.Context()); err != nil {
				t.Fatal(err)
			}
			m.tickEdge(t.Context())
			if failure == "disconnected" {
				e.setState(false, false)
			}
			if failure == "new_plan" {
				e.mu.Lock()
				e.targets = append(e.targets, e.target)
				e.mu.Unlock()
			}
			clock.Advance(time.Minute)
			m.tickEdge(t.Context())
			if status := m.Status().EdgeHold; (status == nil && failure != "disconnected") || (status != nil && status.Automatic) {
				t.Fatalf("unsafe state %+v", status)
			}
			if starts, _ := e.counts(); starts != 0 {
				t.Fatal("hold recovered a stopped device")
			}
		})
	}
}

func TestEdgeUnavailableForStoppedPausedAndFiniteMotion(t *testing.T) {
	for _, kind := range []string{"stopped", "paused", "media", "program"} {
		t.Run(kind, func(t *testing.T) {
			m, e, _ := edgeManager(t)
			switch kind {
			case "stopped":
				e.setState(false, false)
			case "paused":
				e.setState(true, true)
			case "media":
				e.target.MediaID = "video"
			case "program":
				e.target.ProgramID = "finite"
			}
			if _, err := m.ActivateEdge(t.Context()); err == nil {
				t.Fatal("unsupported activation admitted")
			}
			if starts, targets := e.counts(); starts+targets != 0 {
				t.Fatal("unsupported activation touched motion")
			}
		})
	}
}

func TestEdgeObservationDoesNotDoubleAdoptPendingChat(t *testing.T) {
	m, e, _ := edgeManager(t)
	m.loop.mode = ModeAutopilot
	if _, err := m.ActivateEdge(t.Context()); err != nil {
		t.Fatal(err)
	}
	generation := m.PrepareChatTarget()
	target := motion.MotionTarget{PatternID: motion.PatternStroke, SpeedPercent: 30, Source: "chat"}
	if _, err := e.ApplyTargetIfCurrent(t.Context(), target, "chat", e.Snapshot().PlanID); err != nil {
		t.Fatal(err)
	}
	if m.Status().EdgeHold != nil {
		t.Fatal("old hold survived a newer chat target")
	}
	if len(m.history.recentSpeeds) != 0 {
		t.Fatal("observation prematurely adopted chat")
	}
	if !m.NotifyChatTarget(generation, target) {
		t.Fatal("observation invalidated pending chat adoption")
	}
	if len(m.history.recentSpeeds) != 1 {
		t.Fatal("chat was not adopted exactly once")
	}
}

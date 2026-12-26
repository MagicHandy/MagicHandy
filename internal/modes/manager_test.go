package modes

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// fakeEngine implements the narrow Engine surface for manager behavior tests.
type fakeEngine struct {
	mu           sync.Mutex
	running      bool
	paused       bool
	target       motion.MotionTarget
	starts       []motion.MotionTarget
	targets      []motion.MotionTarget
	reasons      []string
	startErr     error
	targetErr    error
	startEntered chan struct{}
	startRelease chan struct{}
	startOnce    sync.Once
	// now and targetAt simulate a Freestyle window's playhead: one stroke per
	// fakeStrokeMillis from the moment the window was applied.
	now      func() time.Time
	targetAt time.Time
	// fault is why the last run ended by itself; a new start clears it.
	fault *motion.Fault
}

const fakeStrokeMillis = 800

func (f *fakeEngine) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now()
}

// freestyleProgressLocked mirrors the engine's progress readout for a
// Freestyle window. Caller holds f.mu.
func (f *fakeEngine) freestyleProgressLocked() *motion.FreestyleProgress {
	flow := f.target.Flow
	if !f.running || flow == nil || flow.Freestyle == nil {
		return nil
	}
	window := flow.Freestyle
	total := int64(window.Strokes * fakeStrokeMillis)
	elapsed := min(total, max(0, f.clock().Sub(f.targetAt).Milliseconds()))
	playing := window.StartStroke + min(window.Strokes-1, int(elapsed/fakeStrokeMillis))
	end := window.StartStroke + window.Strokes
	return &motion.FreestyleProgress{Seed: flow.Seed, StartStroke: window.StartStroke, EndStroke: end,
		PlayingStroke: playing, EditableStroke: min(end, playing+3), RemainingMillis: total - elapsed,
		StrokeMillis: fakeStrokeMillis}
}

func (f *fakeEngine) Start(ctx context.Context, target motion.MotionTarget, _ config.MotionSettings) (motion.ActiveMotionState, error) {
	if f.startEntered != nil {
		f.startOnce.Do(func() { close(f.startEntered) })
	}
	if f.startRelease != nil {
		select {
		case <-ctx.Done():
			return motion.ActiveMotionState{}, ctx.Err()
		case <-f.startRelease:
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return motion.ActiveMotionState{}, f.startErr
	}
	f.running = true
	f.paused = false
	f.fault = nil
	f.target = target
	f.targetAt = f.clock()
	f.starts = append(f.starts, target)
	return motion.ActiveMotionState{Running: true, Target: target}, nil
}

func (f *fakeEngine) ApplyTarget(_ context.Context, target motion.MotionTarget, reason string) (motion.ActiveMotionState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.targets = append(f.targets, target)
	f.reasons = append(f.reasons, reason)
	if f.targetErr != nil {
		return motion.ActiveMotionState{}, f.targetErr
	}
	f.target = target
	f.targetAt = f.clock()
	return motion.ActiveMotionState{Running: f.running, Target: target}, nil
}

func (f *fakeEngine) Snapshot() motion.ActiveMotionState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return motion.ActiveMotionState{Running: f.running, Paused: f.paused, Target: f.target,
		Freestyle: f.freestyleProgressLocked(), Fault: f.fault}
}

func (f *fakeEngine) setState(running bool, paused bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = running
	f.paused = paused
}

func (f *fakeEngine) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.starts), len(f.targets)
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newTestManager(t *testing.T, engine *fakeEngine, clock *fakeClock, traces *diagnostics.TraceRing) *Manager {
	t.Helper()
	engine.mu.Lock()
	engine.now = clock.Now
	engine.mu.Unlock()
	manager, err := NewManager(Options{
		Ensure:   func(context.Context) (Engine, error) { return engine, nil },
		Current:  func() Engine { return engine },
		Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
		Traces:   traces,
		Now:      clock.Now,
		Tick:     2 * time.Millisecond,
		Seed:     42,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Shutdown)
	return manager
}

func TestStatusPublishesAuthoritativeDeadlinesFromOneSnapshot(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, time.August, 22, 12, 0, 0, 250_000_000, time.UTC)}
	manager := newTestManager(t, &fakeEngine{}, clock, diagnostics.NewTraceRing(16))
	motionDue := clock.Now().Add(14*time.Second + 500*time.Millisecond)
	speechDue := clock.Now().Add(47*time.Second + 250*time.Millisecond)
	manager.mu.Lock()
	manager.loop.mode = ModeAutopilot
	manager.motion.segmentIdx = 3
	manager.motion.deadline = motionDue
	manager.speech.deadline = speechDue
	manager.mu.Unlock()

	status := manager.Status()
	if status.StatusAt != clock.Now().Format(time.RFC3339Nano) {
		t.Fatalf("status observation = %q, want %q", status.StatusAt, clock.Now().Format(time.RFC3339Nano))
	}
	if status.MotionChangeDueAt != motionDue.Format(time.RFC3339Nano) ||
		status.SegmentDueAt != motionDue.Format(time.RFC3339Nano) ||
		status.SpeechDueAt != speechDue.Format(time.RFC3339Nano) {
		t.Fatalf("absolute deadlines = %+v", status)
	}
	if status.MotionChangeMs != 14_500 || status.SegmentEndsMs != 14_500 || status.SpeechMs != 47_250 {
		t.Fatalf("deadline fallbacks = %+v", status)
	}

	clock.Advance(500 * time.Millisecond)
	updated := manager.Status()
	if updated.MotionChangeDueAt != status.MotionChangeDueAt || updated.MotionChangeMs != 14_000 {
		t.Fatalf("deadline changed instead of remaining time: before=%+v after=%+v", status, updated)
	}
}

func waitFor(t *testing.T, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition not reached in time")
}

func waitForAutonomousStart(t *testing.T, manager *Manager, engine *fakeEngine) {
	t.Helper()
	waitFor(t, 2*time.Second, func() bool {
		starts, _ := engine.counts()
		status := manager.Status()
		// Autopilot arms the segment before recording its decision source.
		// Wait for both before callers inspect the completed startup status.
		return starts == 1 && status.SegmentIndex >= 1 &&
			(status.Mode != ModeAutopilot || status.DecisionSource != "")
	})
}

func TestTransientStartFailureRetainsRecoveryBackoff(t *testing.T) {
	clock := &fakeClock{now: time.Unix(100, 0)}
	manager := &Manager{
		options: Options{Now: clock.Now, Traces: diagnostics.NewTraceRing(8)}, loop: modeLoopState{mode: ModeAutopilot,
			generation: 7},
	}
	manager.handleStartFailure(ModeAutopilot, 7, "start_failed", errors.New("temporary transport timeout"))

	manager.mu.Lock()
	active := manager.loop.mode == ModeAutopilot
	retryAt := manager.motion.nextRetry
	manager.mu.Unlock()
	if !active {
		t.Fatal("transient start failure opened the unsafe-state circuit")
	}
	if got := retryAt.Sub(clock.Now()); got != restartBackoff {
		t.Fatalf("transient retry delay = %v, want %v", got, restartBackoff)
	}
	rows := manager.options.Traces.Rows()
	if len(rows) != 1 || rows[0].Reason != "start_failed" || rows[0].Planner == nil ||
		rows[0].Planner.Note != "temporary transport timeout" {
		t.Fatalf("transient failure trace = %+v", rows)
	}
}

func TestTerminalFailureCannotStopNewerModeGeneration(t *testing.T) {
	manager := &Manager{
		options: Options{Traces: diagnostics.NewTraceRing(8)}, loop: modeLoopState{mode: ModeAutopilot,
			generation: 8},
	}
	manager.stopLoopAtGeneration(ModeAutopilot, 7, "unsafe_startup_state")

	manager.mu.Lock()
	mode := manager.loop.mode
	generation := manager.loop.generation
	manager.mu.Unlock()
	if mode != ModeAutopilot || generation != 8 {
		t.Fatalf("stale terminal failure changed newer run: mode=%q generation=%d", mode, generation)
	}
	if rows := manager.options.Traces.Rows(); len(rows) != 0 {
		t.Fatalf("stale terminal failure trace = %+v, want none", rows)
	}
}

func TestFreestyleContinuesOneStreamWithoutRestarting(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	traces := diagnostics.NewTraceRing(256)
	manager := newTestManager(t, engine, clock, traces)

	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	// Play each window close to its end; the manager continues the stream.
	for range 4 {
		before := manager.Status().SegmentIndex
		clock.Advance(90 * time.Second)
		waitFor(t, 2*time.Second, func() bool { return manager.Status().SegmentIndex > before })
	}

	engine.mu.Lock()
	starts, targets := append([]motion.MotionTarget(nil), engine.starts...), append([]motion.MotionTarget(nil), engine.targets...)
	engine.mu.Unlock()
	if len(starts) != 1 || len(targets) < 4 {
		t.Fatalf("starts=%d continuations=%d, want one start and every window a continuation", len(starts), len(targets))
	}
	first := starts[0].Flow
	if first == nil || first.Freestyle == nil || first.Freestyle.StartStroke != 0 {
		t.Fatalf("first window = %+v, want a stream from stroke 0", first)
	}
	previous := first.Freestyle.StartStroke
	for _, target := range targets {
		window := target.Flow.Freestyle
		if target.Flow.Seed != first.Seed || window.StartStroke <= previous || window.FromStroke != 0 {
			t.Fatalf("continuation left the stream: seed %d->%d start %d after %d", first.Seed, target.Flow.Seed, window.StartStroke, previous)
		}
		previous = window.StartStroke
	}
	rows := 0
	for _, row := range traces.Rows() {
		if row.Planner != nil && row.Planner.Event == "freestyle_continue" {
			if row.Planner.Seed != int64(first.Seed) || row.Planner.Style == "" || row.Planner.PatternIdentifier != "freestyle_stream" {
				t.Fatalf("continuation row incomplete: %+v", row.Planner)
			}
			rows++
		}
	}
	if rows < 4 {
		t.Fatalf("continuation rows = %d, want >= 4", rows)
	}
}

func retargetCount(engine *fakeEngine) int {
	_, targets := engine.counts()
	return targets
}

func userPauseLatched(manager *Manager) bool {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	return manager.user.paused
}

type userControlResult struct {
	finish   func(bool)
	admitted bool
}

func TestFreestyleSuspendsWhilePausedAndUserPauseIsNeverOverridden(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))

	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	finishPause, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("Pause was not admitted")
	}
	engine.setState(false, true) // Engine.Pause completed.
	finishPause(true)
	clock.Advance(300 * time.Second)
	time.Sleep(30 * time.Millisecond)
	starts, retargets := engine.counts()
	if starts != 1 || retargets != 0 {
		t.Fatalf("paused freestyle acted: starts=%d retargets=%d", starts, retargets)
	}

	// Resume: the stream continues.
	engine.setState(true, false)
	finishResume, admitted := manager.BeginUserResume()
	if !admitted {
		t.Fatal("Resume was not admitted")
	}
	finishResume(true)
	clock.Advance(300 * time.Second)
	waitFor(t, time.Second, func() bool { return retargetCount(engine) >= 1 })
	if status := manager.Status(); status.Freestyle == nil || status.Freestyle.Shape != config.FreestyleShapeSteady {
		t.Fatalf("Freestyle status = %+v", status.Freestyle)
	}
}

func TestOverlappingPauseFailureKeepsConfirmedLatch(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	firstPause, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("first Pause was not admitted")
	}
	manager.mu.Lock()
	firstPauseID := manager.user.intentID
	manager.mu.Unlock()

	duplicate := make(chan userControlResult, 1)
	go func() {
		finish, ok := manager.BeginUserPause()
		duplicate <- userControlResult{finish: finish, admitted: ok}
	}()
	waitFor(t, time.Second, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return manager.user.intentID == firstPauseID+1
	})

	engine.setState(false, false)
	clock.Advance(5 * time.Minute)
	time.Sleep(30 * time.Millisecond)
	firstPause(true)
	duplicateResult := <-duplicate
	if !duplicateResult.admitted {
		t.Fatal("newer duplicate Pause was not admitted")
	}
	// Even if the duplicate reports an ordinary failure, the earlier confirmed
	// Pause still owns the latch.
	duplicateResult.finish(false)
	if !userPauseLatched(manager) {
		t.Fatal("failed duplicate Pause released an earlier confirmed Pause")
	}
	if starts, retargets := engine.counts(); starts != 1 || retargets != 0 {
		t.Fatalf("paused mode acted during overlapping Pause: starts=%d retargets=%d", starts, retargets)
	}
}

func TestUserControlOrderingKeepsNewestPauseLatched(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	initialPause, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("initial Pause was not admitted")
	}
	engine.setState(false, true)
	initialPause(true)

	blocker, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("Pause blocker was not admitted")
	}
	manager.mu.Lock()
	blockerID := manager.user.intentID
	manager.mu.Unlock()

	resumeReady := make(chan userControlResult, 1)
	go func() {
		finish, ok := manager.BeginUserResume()
		resumeReady <- userControlResult{finish: finish, admitted: ok}
	}()
	waitFor(t, time.Second, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return manager.user.intentID == blockerID+1
	})

	pauseReady := make(chan userControlResult, 1)
	go func() {
		finish, ok := manager.BeginUserPause()
		pauseReady <- userControlResult{finish: finish, admitted: ok}
	}()
	waitFor(t, time.Second, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return manager.user.intentID == blockerID+2
	})

	blocker(true)
	for resumeReady != nil || pauseReady != nil {
		select {
		case result := <-resumeReady:
			if result.admitted {
				result.finish(false)
				t.Fatal("stale Resume was admitted after a newer Pause")
			}
			result.finish(false)
			resumeReady = nil
		case result := <-pauseReady:
			if !result.admitted {
				result.finish(false)
				t.Fatal("newest Pause was not admitted")
			}
			result.finish(true)
			pauseReady = nil
		case <-time.After(time.Second):
			t.Fatal("queued Pause/Resume controls did not complete")
		}
	}

	if !userPauseLatched(manager) {
		t.Fatal("newest Pause did not retain the latch")
	}
	clock.Advance(5 * time.Minute)
	time.Sleep(30 * time.Millisecond)
	if starts, retargets := engine.counts(); starts != 1 || retargets != 0 {
		t.Fatalf("paused mode acted after stale Resume: starts=%d retargets=%d", starts, retargets)
	}
}

func TestFreestyleStopsAfterUserStopInsteadOfRestarting(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))

	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	manager.NotifyUserStop()
	engine.setState(false, false)
	clock.Advance(300 * time.Second)
	time.Sleep(30 * time.Millisecond)

	if manager.Status().Active {
		t.Fatal("freestyle still active after user stop")
	}
	if starts, _ := engine.counts(); starts != 1 {
		t.Fatalf("starts = %d after user stop, want 1", starts)
	}
}

func TestUserStopCancelsInFlightFreestyleStart(t *testing.T) {
	engine := &fakeEngine{
		startEntered: make(chan struct{}),
		startRelease: make(chan struct{}),
	}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatal(err)
	}
	select {
	case <-engine.startEntered:
	case <-time.After(time.Second):
		t.Fatal("freestyle start did not enter the engine")
	}

	done := make(chan struct{})
	go func() {
		manager.NotifyUserStop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("user stop did not cancel the in-flight mode start")
	}
	if starts, _ := engine.counts(); starts != 0 {
		t.Fatalf("cancelled mode start reached motion: %d starts", starts)
	}
}

func TestFreestyleRetargetFailureHonorsBackoff(t *testing.T) {
	engine := &fakeEngine{targetErr: errors.New("temporary retarget failure")}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatal(err)
	}
	waitForAutonomousStart(t, manager, engine)
	clock.Advance(150 * time.Second)
	waitFor(t, time.Second, func() bool { _, targets := engine.counts(); return targets == 1 })
	time.Sleep(30 * time.Millisecond)
	if _, targets := engine.counts(); targets != 1 {
		t.Fatalf("retarget attempts during backoff = %d, want 1", targets)
	}
	clock.Advance(restartBackoff + time.Millisecond)
	waitFor(t, time.Second, func() bool { _, targets := engine.counts(); return targets == 2 })
}

func TestChatKeepaliveRestartsOnlyAfterRecovery(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	traces := diagnostics.NewTraceRing(64)
	manager := newTestManager(t, engine, clock, traces)

	if _, err := manager.Start(context.Background(), ModeChat); err != nil {
		t.Fatalf("Start chat: %v", err)
	}
	// No target yet: nothing to keep alive.
	time.Sleep(20 * time.Millisecond)
	if starts, _ := engine.counts(); starts != 0 {
		t.Fatalf("keepalive started without a chat target: %d", starts)
	}

	target := motion.MotionTarget{Source: "chat", PatternID: motion.PatternPulse, SpeedPercent: 30}
	handoffGeneration := manager.PrepareChatTarget()
	manager.NotifyChatTarget(handoffGeneration, target)
	engine.setState(false, false) // engine idle from a recovery stop
	waitFor(t, time.Second, func() bool { starts, _ := engine.counts(); return starts == 1 })

	// A paused engine is a user decision: keepalive must never override it.
	engine.setState(false, true)
	time.Sleep(30 * time.Millisecond)
	if starts, _ := engine.counts(); starts != 1 {
		t.Fatalf("keepalive restarted paused motion: %d starts", starts)
	}

	// After an explicit user/chat stop, keepalive stands down entirely.
	manager.NotifyChatStop()
	engine.setState(false, false)
	if _, err := manager.Start(context.Background(), ModeChat); err != nil {
		t.Fatalf("restart chat mode: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if starts, _ := engine.counts(); starts != 1 {
		t.Fatalf("keepalive restarted after user stop: %d starts", starts)
	}

	rows := traces.Rows()
	sawKeepalive := false
	for _, row := range rows {
		if row.Planner != nil && row.Planner.Event == "chat_keepalive_restart" {
			sawKeepalive = true
		}
	}
	if !sawKeepalive {
		t.Fatal("keepalive restart left no planner trace row")
	}
}

func TestChatKeepaliveDoesNotReplayCompletedFiniteProgram(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))

	if _, err := manager.Start(context.Background(), ModeChat); err != nil {
		t.Fatalf("Start chat: %v", err)
	}
	program := &motion.ProgramDefinition{
		ID:             "one-shot",
		Name:           "One shot",
		DurationMillis: 500,
		Points: []motion.CurvePoint{
			{TimeMillis: 0, PositionPercent: 20},
			{TimeMillis: 500, PositionPercent: 80},
		},
	}
	handoffGeneration := manager.PrepareChatTarget()
	if !manager.NotifyChatTarget(handoffGeneration, motion.MotionTarget{
		Source: "chat", ProgramID: program.ID, Program: program, SpeedPercent: 30,
	}) {
		t.Fatal("finite target handoff was unexpectedly stale")
	}

	engine.setState(false, false) // normal finite-program completion
	time.Sleep(30 * time.Millisecond)
	if starts, _ := engine.counts(); starts != 0 {
		t.Fatalf("keepalive replayed a completed finite target: %d starts", starts)
	}
	if status := manager.Status(); status.WaitingForChat {
		t.Fatalf("completed target was discarded from chat status: %+v", status)
	}
}

func TestFreshChatModeDoesNotReuseStoppedSessionTarget(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeChat); err != nil {
		t.Fatal(err)
	}
	handoffGeneration := manager.PrepareChatTarget()
	manager.NotifyChatTarget(handoffGeneration, motion.MotionTarget{
		Source: "chat", PatternID: motion.PatternPulse, SpeedPercent: 30,
	})
	engine.setState(true, false)
	manager.Stop("mode_switch")
	engine.setState(false, false)
	if _, err := manager.Start(context.Background(), ModeChat); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	if starts, _ := engine.counts(); starts != 0 {
		t.Fatalf("fresh chat mode restarted a prior session target: %d starts", starts)
	}
	if status := manager.Status(); !status.WaitingForChat {
		t.Fatalf("fresh chat mode status = %+v, want waiting for a new target", status)
	}
}

func TestStaleChatTargetHandoffCannotClearUserStop(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeChat); err != nil {
		t.Fatal(err)
	}

	handoffGeneration := manager.PrepareChatTarget()
	finishStop := manager.BeginUserStop()
	defer finishStop()
	accepted := manager.NotifyChatTarget(handoffGeneration, motion.MotionTarget{
		Source: "chat", PatternID: motion.PatternPulse, SpeedPercent: 30,
	})
	finishStop()
	if accepted {
		t.Fatal("chat target handoff overtook an explicit user stop")
	}

	manager.mu.Lock()
	userStopped := manager.user.stopped
	chatTarget := manager.chat.target
	pending := manager.chat.pending
	manager.mu.Unlock()
	if !userStopped || chatTarget != nil || pending {
		t.Fatalf("stale handoff changed stopped state: stopped=%t target=%+v pending=%t", userStopped, chatTarget, pending)
	}
	if status := manager.Status(); status.Active {
		t.Fatalf("stale handoff reactivated mode: %+v", status)
	}
}

func TestBeginUserStopSerializesNextModeStartUntilDrained(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatal(err)
	}
	finishStop := manager.BeginUserStop()
	t.Cleanup(finishStop)
	startDone := make(chan error, 1)
	go func() {
		_, err := manager.Start(context.Background(), ModeChat)
		startDone <- err
	}()
	select {
	case err := <-startDone:
		t.Fatalf("next mode started before user Stop drained: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	finishStop()
	select {
	case err := <-startDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("next mode remained blocked after user Stop drained")
	}
}

func TestUserStopInvalidatesModeStartQueuedBehindPause(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatal(err)
	}
	waitForAutonomousStart(t, manager, engine)

	blocker, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("Pause blocker was not admitted")
	}
	manager.mu.Lock()
	blockerID := manager.user.intentID
	manager.mu.Unlock()

	startDone := make(chan error, 1)
	go func() {
		_, err := manager.Start(context.Background(), ModeChat)
		startDone <- err
	}()
	waitFor(t, time.Second, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return manager.user.intentID == blockerID+1
	})

	// Stop does not wait for the Pause/Resume execution gate. It invalidates the
	// queued start first and retains lifecycle authority through its drain.
	finishStop := manager.BeginUserStop()
	blocker(false)
	finishStop()
	select {
	case err := <-startDone:
		if err == nil || !strings.Contains(err.Error(), "superseded") {
			t.Fatalf("queued start error = %v, want superseded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("queued mode start remained blocked after user Stop")
	}
	if status := manager.Status(); status.Active {
		t.Fatalf("mode restarted after user Stop: %+v", status)
	}
}

func TestNewModeStartSupersedesQueuedResume(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatal(err)
	}
	waitForAutonomousStart(t, manager, engine)

	blocker, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("Pause blocker was not admitted")
	}
	manager.mu.Lock()
	blockerID := manager.user.intentID
	manager.mu.Unlock()

	type resumeResult struct {
		finish   func(bool)
		admitted bool
	}
	resumeReady := make(chan resumeResult, 1)
	go func() {
		finish, ok := manager.BeginUserResume()
		resumeReady <- resumeResult{finish: finish, admitted: ok}
	}()
	waitFor(t, time.Second, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return manager.user.intentID == blockerID+1
	})

	startDone := make(chan error, 1)
	go func() {
		_, err := manager.Start(context.Background(), ModeChat)
		startDone <- err
	}()
	waitFor(t, time.Second, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()
		return manager.user.intentID == blockerID+2
	})

	blocker(true)
	result := <-resumeReady
	if result.admitted {
		result.finish(false)
		t.Fatal("queued Resume was admitted after a newer mode start")
	}
	result.finish(false)
	select {
	case err := <-startDone:
		if err != nil {
			t.Fatalf("newer mode start: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("newer mode start remained blocked")
	}
	if status := manager.Status(); status.Mode != ModeChat {
		t.Fatalf("mode = %q, want chat", status.Mode)
	}
}

func TestModeSwitchReplacesActiveMode(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))

	if _, err := manager.Start(context.Background(), ModeFreestyle); err != nil {
		t.Fatalf("Start freestyle: %v", err)
	}
	status, err := manager.Start(context.Background(), ModeChat)
	if err != nil {
		t.Fatalf("switch to chat: %v", err)
	}
	if status.Mode != ModeChat {
		t.Fatalf("mode = %q, want chat", status.Mode)
	}
	if _, err := manager.Start(context.Background(), "story"); err == nil {
		t.Fatal("unknown mode accepted")
	}
}

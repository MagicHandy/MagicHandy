package modes

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

type fakeDecider struct {
	mu        sync.Mutex
	decisions []Decision
	errs      []error
	inputs    []DecisionInput
	calls     int
}

func (d *fakeDecider) decide(_ context.Context, input DecisionInput) (Decision, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.inputs = append(d.inputs, input)
	index := d.calls
	d.calls++
	if index < len(d.errs) && d.errs[index] != nil {
		return Decision{}, d.errs[index]
	}
	if index < len(d.decisions) {
		return d.decisions[index], nil
	}
	if len(d.decisions) > 0 {
		return d.decisions[len(d.decisions)-1], nil
	}
	return Decision{}, errors.New("no scripted decision")
}

func (d *fakeDecider) callCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls
}

type announceLog struct {
	mu   sync.Mutex
	says []string
}

func (a *announceLog) announce(_ context.Context, say string, _ SpeechSource) Announcement {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.says = append(a.says, say)
	return Announcement{Published: true}
}

func (a *announceLog) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.says...)
}

func newAutopilotManager(t *testing.T, engine *fakeEngine, clock *fakeClock, decider *fakeDecider, announcer *announceLog) *Manager {
	t.Helper()
	options := Options{
		Ensure:   func(context.Context) (Engine, error) { return engine, nil },
		Current:  func() Engine { return engine },
		Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
		Traces:   diagnostics.NewTraceRing(256),
		Now:      clock.Now,
		Tick:     2 * time.Millisecond,
		Seed:     42,
	}
	if decider != nil {
		options.Decide = decider.decide
	}
	if announcer != nil {
		options.Announce = announcer.announce
	}
	manager, err := NewManager(options)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Shutdown)
	return manager
}

func TestAutopilotRequiresDecisionStep(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	manager := newAutopilotManager(t, engine, clock, nil, nil)

	if _, err := manager.Start(context.Background(), ModeAutopilot); err == nil {
		t.Fatal("expected autopilot start to fail without a decision step")
	}
}

func TestAutopilotStopsInsteadOfRetryingUnsafeStartupState(t *testing.T) {
	engine := &fakeEngine{startErr: fmt.Errorf("%w: measured position is outside recoverable travel", motion.ErrUnsafeStartupState)}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{Dynamic: &motion.DynamicDefinition{
			CenterPercent: 50,
			SpanPercent:   30,
		}, SpeedPercent: 28},
	}}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, time.Second, func() bool { return !manager.Status().Active })
	clock.Advance(time.Hour)
	time.Sleep(20 * time.Millisecond)
	if calls := decider.callCount(); calls != 1 {
		t.Fatalf("unsafe startup decisions = %d, want one attempt with no retry loop", calls)
	}

	var sawFailure, sawCircuitOpen bool
	for _, row := range manager.options.Traces.Rows() {
		if row.Reason == "start_failed" && row.Planner != nil &&
			strings.Contains(row.Planner.Note, motion.ErrUnsafeStartupState.Error()) {
			sawFailure = true
		}
		if row.Reason == "mode_stopped" && row.Planner != nil && row.Planner.Note == "unsafe_startup_state" {
			sawCircuitOpen = true
		}
	}
	if !sawFailure || !sawCircuitOpen {
		t.Fatalf("unsafe startup trace failure=%t circuit_open=%t rows=%+v", sawFailure, sawCircuitOpen, manager.options.Traces.Rows())
	}
}

func TestAutopilotAppliesModelDecisionWithoutCoupledSpeech(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	announcer := &announceLog{}
	library := &motion.PatternDefinition{ID: "warmup-wave", Name: "Warmup wave"}
	decider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{PatternID: "warmup-wave", SpeedPercent: 35},
		Pattern: library,
		Say:     "This motion-turn line must be ignored.",
	}}}
	manager := newAutopilotManager(t, engine, clock, decider, announcer)

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	engine.mu.Lock()
	target := engine.starts[0]
	engine.mu.Unlock()
	if target.PatternID != "warmup-wave" || target.Pattern != library {
		t.Fatalf("model decision target = %+v, want curated library pattern attached", target)
	}
	if target.Source != ModeAutopilot || target.Label != "Autopilot" {
		t.Fatalf("target label/source = %q/%q, want Autopilot/autopilot", target.Label, target.Source)
	}
	if announced := announcer.all(); len(announced) != 0 {
		t.Fatalf("motion decision unexpectedly announced %v", announced)
	}

	status := manager.Status()
	if status.Mode != ModeAutopilot || status.DecisionSource != "model" || status.LastSay != "" {
		t.Fatalf("status = %+v, want motion-only model decision", status)
	}
	if status.SegmentEndsMs <= 0 {
		t.Fatal("model decision without duration must receive a deterministic bounded duration")
	}
}

func TestAutopilotFallsBackToPlannerOnDecisionFailure(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{errs: []error{errors.New("model unavailable")}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	engine.mu.Lock()
	target := engine.starts[0]
	engine.mu.Unlock()
	builtin := map[motion.PatternID]bool{motion.PatternFullSweeps: true, motion.PatternPaceWave: true, motion.PatternBaseVariation: true}
	if !builtin[target.PatternID] {
		t.Fatalf("fallback target pattern = %q, want a deterministic builtin", target.PatternID)
	}
	if status := manager.Status(); status.DecisionSource != "fallback" {
		t.Fatalf("decision source = %q, want fallback", status.DecisionSource)
	}
}

func TestDynamicAutopilotHoldAtStartupNeverFallsBackToPattern(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{{
		Hold: true, Next: TimingNormal, Variability: VariabilityNormal,
	}}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	manager.options.MotionGenerationMode = func() string { return config.LLMMotionModeDynamic }

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, time.Second, func() bool {
		if decider.callCount() < 1 {
			return false
		}
		for _, row := range manager.options.Traces.Rows() {
			if row.Reason == "start_waiting_for_model" {
				return true
			}
		}
		return false
	})

	starts, retargets := engine.counts()
	if starts != 0 || retargets != 0 {
		t.Fatalf("Dynamic startup hold dispatched legacy motion: starts=%d retargets=%d", starts, retargets)
	}
	foundWaiting := false
	for _, row := range manager.options.Traces.Rows() {
		if row.Reason == "start_waiting_for_model" {
			foundWaiting = true
		}
		if row.Planner != nil && row.Planner.PatternIdentifier != "" &&
			row.Planner.PatternIdentifier != "dynamic" {
			t.Fatalf("Dynamic startup trace contains catalog pattern: %+v", row.Planner)
		}
	}
	if !foundWaiting {
		t.Fatal("Dynamic startup hold did not enter the model-waiting retry path")
	}
}

func TestAutopilotHoldKeepsCurrentSegmentWithoutDrift(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	library := &motion.PatternDefinition{ID: "custom-wave", Name: "Custom wave"}
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{PatternID: library.ID, SpeedPercent: 40, DurationMillis: 4000}, Pattern: library},
		{Hold: true, Say: "Staying right here."},
	}}
	announcer := &announceLog{}
	manager := newAutopilotManager(t, engine, clock, decider, announcer)

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	// Cross the first segment boundary so the hold decision runs.
	clock.Advance(150 * time.Second)
	waitFor(t, time.Second, func() bool {
		return decider.callCount() >= 2 && manager.Status().DecisionSource == "hold"
	})
	_, retargets := engine.counts()
	if retargets != 0 {
		t.Fatalf("scheduler-only hold produced %d engine retargets", retargets)
	}
	if announced := announcer.all(); len(announced) != 0 {
		t.Fatalf("motion hold unexpectedly announced %v", announced)
	}
	decider.mu.Lock()
	if len(decider.inputs) < 2 {
		decider.mu.Unlock()
		t.Fatal("hold decision did not receive a second input")
	}
	input := decider.inputs[1]
	decider.mu.Unlock()
	if input.CurrentPatternID != library.ID || input.CurrentSpeed != 40 {
		t.Fatalf("hold input current motion = %+v, want the live custom wave at 40%%", input)
	}
}

func TestAutopilotReportsAccumulatedPhraseSamenessWithoutForcingAChange(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(100, 0)}
	initial := motion.DynamicDefinition{
		CenterPercent: 50, SpanPercent: 20, VariationPercent: 30, SegmentSeconds: 12,
	}
	samePhrase := initial
	samePhrase.SegmentSeconds = 16
	changedPhrase := initial
	changedPhrase.VariationPercent = 55
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{SpeedPercent: 45, Dynamic: &initial}, Next: TimingNormal, Variability: VariabilityNormal},
		{Hold: true, Next: TimingNormal, Variability: VariabilitySettled},
		{Segment: Segment{SpeedPercent: 52, Dynamic: &samePhrase}, Next: TimingNormal, Variability: VariabilityNormal},
		{Segment: Segment{SpeedPercent: 52, Dynamic: &changedPhrase}, Next: TimingNormal, Variability: VariabilityNormal},
		{Hold: true, Next: TimingNormal, Variability: VariabilitySettled},
	}}
	manager := newAutopilotManager(t, engine, clock, decider, nil)
	manager.options.MotionGenerationMode = func() string { return config.LLMMotionModeDynamic }

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	for wantCalls := 2; wantCalls <= 5; wantCalls++ {
		clock.Advance(150 * time.Second)
		waitFor(t, time.Second, func() bool { return autopilotDecisionSettled(manager, decider, clock, wantCalls) })
	}

	decider.mu.Lock()
	inputs := append([]DecisionInput(nil), decider.inputs...)
	decider.mu.Unlock()
	if len(inputs) < 5 {
		t.Fatalf("received %d decisions, want 5", len(inputs))
	}
	if inputs[1].SecondsAtCurrentPhrase != 150 || inputs[1].DecisionsAtCurrentPhrase != 0 || inputs[1].ConsecutiveHolds != 0 {
		t.Fatalf("first reconsideration phrase facts = %+v", inputs[1])
	}
	if inputs[2].SecondsAtCurrentPhrase != 300 || inputs[2].DecisionsAtCurrentPhrase != 1 || inputs[2].ConsecutiveHolds != 1 {
		t.Fatalf("facts after one hold = %+v", inputs[2])
	}
	if inputs[3].SecondsAtCurrentPhrase != 450 || inputs[3].DecisionsAtCurrentPhrase != 2 || inputs[3].ConsecutiveHolds != 0 {
		t.Fatalf("speed/horizon-only update reset phrase facts = %+v", inputs[3])
	}
	if inputs[4].SecondsAtCurrentPhrase != 150 || inputs[4].DecisionsAtCurrentPhrase != 0 || inputs[4].ConsecutiveHolds != 0 {
		t.Fatalf("semantic phrase change did not reset facts = %+v", inputs[4])
	}
	foundTraceFacts := false
	for _, row := range manager.options.Traces.Rows() {
		if row.Planner != nil && strings.Contains(row.Planner.Note,
			"phrase_age=450s phrase_decisions=2 hold_streak=0") {
			foundTraceFacts = true
			break
		}
	}
	if !foundTraceFacts {
		t.Fatal("decision trace omitted the model-visible accumulated phrase facts")
	}
}

func autopilotDecisionSettled(manager *Manager, decider *fakeDecider, clock *fakeClock, wantCalls int) bool {
	if decider.callCount() < wantCalls {
		return false
	}
	now := clock.Now()
	manager.mu.Lock()
	defer manager.mu.Unlock()
	return manager.motion.deadline.After(now)
}

func TestInteractiveChatTargetSuspendsAndReplacesAutopilotState(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30, DurationMillis: 4000}},
		{Hold: true},
	}}
	manager := newAutopilotManager(t, engine, clock, decider, nil)
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	// Make the superseded segment's texture deterministically due during the
	// handoff. The new target must never inherit this speed waypoint.
	manager.mu.Lock()
	manager.motion.swayPoints = []swayPoint{{
		generation:   manager.loop.generation,
		at:           clock.Now().Add(time.Second),
		speedPercent: 36,
	}}
	manager.mu.Unlock()
	handoffGeneration := manager.PrepareChatTarget()
	clock.Advance(150 * time.Second)
	time.Sleep(20 * time.Millisecond)
	if calls := decider.callCount(); calls != 1 {
		t.Fatalf("Autopilot decided while interactive target was pending: %d calls", calls)
	}

	definition, _ := motion.BuiltinPatternDefinition(motion.PatternPulse)
	focus := &motion.AreaFocus{MinPercent: 0, MaxPercent: 34}
	interactive := motion.MotionTarget{
		Source: "chat", PatternID: motion.PatternPulse, Pattern: &definition,
		SpeedPercent: 28, AreaFocus: focus,
	}
	if _, err := engine.ApplyTarget(t.Context(), interactive, "chat_target"); err != nil {
		t.Fatalf("interactive ApplyTarget: %v", err)
	}
	if !manager.NotifyChatTarget(handoffGeneration, interactive) {
		t.Fatal("interactive target handoff was unexpectedly stale")
	}
	if status := manager.Status(); status.DecisionSource != "interactive" {
		t.Fatalf("status after chat handoff = %+v, want interactive source", status)
	}
	manager.mu.Lock()
	dwell := manager.motion.deadline.Sub(clock.Now())
	manager.mu.Unlock()
	if dwell < 20*time.Second || dwell > 60*time.Second {
		t.Fatalf("interactive target dwell = %s, want bounded natural motion cadence", dwell)
	}

	clock.Advance(150 * time.Second)
	waitFor(t, time.Second, func() bool { return decider.callCount() >= 2 })
	engine.mu.Lock()
	held := engine.targets[len(engine.targets)-1]
	targetCount := len(engine.targets)
	engine.mu.Unlock()
	if held.PatternID != motion.PatternPulse || held.SpeedPercent != 28 || held.AreaFocus == nil || *held.AreaFocus != *focus {
		t.Fatalf("Autopilot Hold reverted the chat target: %+v", held)
	}
	if targetCount != 1 {
		t.Fatalf("Autopilot Hold produced %d post-start retargets, want only the interactive target", targetCount)
	}

	decider.mu.Lock()
	lastInput := decider.inputs[len(decider.inputs)-1]
	decider.mu.Unlock()
	if lastInput.CurrentPatternID != motion.PatternPulse || lastInput.CurrentSpeed != 28 ||
		lastInput.CurrentAreaFocus == nil || *lastInput.CurrentAreaFocus != *focus {
		t.Fatalf("post-chat decision input = %+v, want the interactive target", lastInput)
	}
	assertChatSetPaceMarked(t, lastInput.RecentSpeeds, 28)
}

// The pace chat set stays marked for planning that is not shown the words.
func assertChatSetPaceMarked(t *testing.T, steps []SpeedStep, speed int) {
	t.Helper()
	if len(steps) < 2 || steps[len(steps)-1].SpeedPercent != speed || !steps[len(steps)-1].Interactive || steps[0].Interactive {
		t.Fatalf("post-chat speed history = %+v, want the chat-set pace marked", steps)
	}
}

func TestPhraseAgeUsesAccumulatedPerceptualDifference(t *testing.T) {
	manager := &Manager{}
	baseDynamic := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{
		CenterPercent: 50, SpanPercent: 40, SpanMinPercent: 20,
		SpanProfile: motion.DynamicSpanProfileWander, VariationPercent: 68,
	})
	baseSummary := &motion.PerceptualSummary{
		PositionMinPercent: 30, PositionMaxPercent: 70,
		MeanStrokePercent: 30, StrokeLengthCV: 0.18,
		MinimumLocalStrokeCV: 0.11, MinimumLocalStrokeRange: 12,
		SpanProfile:                    motion.DynamicSpanProfileWander,
		CommandedPeakVelocityPerSecond: 220,
	}
	startedAt := time.Unix(100, 0)
	manager.observeAutopilotPhraseLocked(startedAt, segmentChoice{
		segment:           Segment{SpeedPercent: 52, Dynamic: &baseDynamic},
		appliedPerceptual: baseSummary,
	})

	smallDynamic := baseDynamic
	smallDynamic.CenterPercent += 2
	smallDynamic.SpanPercent += 2
	smallDynamic.PhraseSeed = 0
	smallSummary := *baseSummary
	smallSummary.PositionMinPercent = 31
	smallSummary.PositionMaxPercent = 73
	manager.observeAutopilotPhraseLocked(startedAt.Add(time.Minute), segmentChoice{
		segment:           Segment{SpeedPercent: 54, Dynamic: &smallDynamic},
		appliedPerceptual: &smallSummary,
	})
	if manager.history.phraseChangedAt != startedAt || manager.history.decisionsAtCurrentPhrase != 1 {
		t.Fatalf("small felt edit reset phrase facts: changed=%s decisions=%d",
			manager.history.phraseChangedAt, manager.history.decisionsAtCurrentPhrase)
	}

	largeDynamic := baseDynamic
	largeDynamic.CenterPercent = 64
	largeDynamic.SpanPercent = 68
	largeDynamic.SpanProfile = motion.DynamicSpanProfileContrast
	largeDynamic.PhraseSeed = 0
	largeSummary := *baseSummary
	largeSummary.PositionMinPercent = 30
	largeSummary.PositionMaxPercent = 98
	largeSummary.MeanStrokePercent = 48
	largeSummary.StrokeLengthCV = 0.30
	largeSummary.MinimumLocalStrokeRange = 24
	largeSummary.SpanProfile = motion.DynamicSpanProfileContrast
	changedAt := startedAt.Add(2 * time.Minute)
	manager.observeAutopilotPhraseLocked(changedAt, segmentChoice{
		segment:           Segment{SpeedPercent: 58, Dynamic: &largeDynamic},
		appliedPerceptual: &largeSummary,
	})
	if manager.history.phraseChangedAt != changedAt || manager.history.decisionsAtCurrentPhrase != 0 {
		t.Fatalf("macro felt edit did not reset phrase facts: changed=%s decisions=%d",
			manager.history.phraseChangedAt, manager.history.decisionsAtCurrentPhrase)
	}

	seedOnly := largeDynamic
	seedOnly.PhraseSeed++
	seedSummary := largeSummary
	seedSummary.MinimumLocalStrokeCV += 0.03
	manager.observeAutopilotPhraseLocked(changedAt.Add(time.Minute), segmentChoice{
		segment:           Segment{SpeedPercent: 58, Dynamic: &seedOnly},
		appliedPerceptual: &seedSummary,
	})
	if manager.history.phraseChangedAt != changedAt || manager.history.decisionsAtCurrentPhrase != 1 {
		t.Fatalf("seed-only micro refresh became a new semantic phrase: changed=%s decisions=%d",
			manager.history.phraseChangedAt, manager.history.decisionsAtCurrentPhrase)
	}
}

func TestRecentPositionBandMemoryIsBoundedAndObservational(t *testing.T) {
	manager := &Manager{}
	for index := range 6 {
		manager.rememberPositionBandLocked(&motion.PerceptualSummary{
			PositionMinPercent: float64(20 + index),
			PositionMaxPercent: float64(70 + index),
		})
	}
	want := []PositionBand{
		{MinimumPercent: 22, MaximumPercent: 72},
		{MinimumPercent: 23, MaximumPercent: 73},
		{MinimumPercent: 24, MaximumPercent: 74},
		{MinimumPercent: 25, MaximumPercent: 75},
	}
	if !reflect.DeepEqual(manager.history.recentPositionBands, want) {
		t.Fatalf("recent position bands = %+v, want %+v", manager.history.recentPositionBands, want)
	}
	manager.rememberPositionBandLocked(&motion.PerceptualSummary{PositionMinPercent: 50, PositionMaxPercent: 50})
	if !reflect.DeepEqual(manager.history.recentPositionBands, want) {
		t.Fatalf("invalid band changed history: %+v", manager.history.recentPositionBands)
	}
}

func TestAutopilotAnnouncementContextCancelsWithStop(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30},
	}}}
	entered := make(chan struct{})
	canceled := make(chan struct{})
	options := Options{
		Ensure:   func(context.Context) (Engine, error) { return engine, nil },
		Current:  func() Engine { return engine },
		Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
		Now:      clock.Now,
		Tick:     2 * time.Millisecond,
		Decide:   decider.decide,
		DecideSpeech: func(context.Context, DecisionInput) (Decision, error) {
			return Decision{Hold: true, Say: "This line is in flight.", Next: TimingNormal}, nil
		},
		AutopilotSettings: func() config.AutopilotSettings {
			settings := config.DefaultAutopilotSettings()
			settings.SpeechCadence = config.AutopilotSpeechCustom
			settings.SpeechMinSeconds = 8
			settings.SpeechMaxSeconds = 8
			return settings
		},
		Announce: func(ctx context.Context, _ string, _ SpeechSource) Announcement {
			close(entered)
			<-ctx.Done()
			close(canceled)
			return Announcement{}
		},
	}
	manager, err := NewManager(options)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Shutdown)
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	clock.Advance(9 * time.Second)

	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("announcement did not start")
	}
	finishStop := manager.BeginUserStop()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		finishStop()
		t.Fatal("announcement context was not canceled by Stop")
	}
	finishStop()
}

func TestAutopilotSpeechClockIsIndependentAndPlaybackAware(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	motionDecider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30},
		Next:    TimingLater,
	}}}
	var speechMu sync.Mutex
	speechCalls := 0
	manager, err := NewManager(Options{
		Ensure:   func(context.Context) (Engine, error) { return engine, nil },
		Current:  func() Engine { return engine },
		Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
		AutopilotSettings: func() config.AutopilotSettings {
			settings := config.DefaultAutopilotSettings()
			settings.MotionCadence = config.AutopilotMotionCustom
			settings.MotionMinSeconds = 60
			settings.MotionMaxSeconds = 60
			settings.SpeechCadence = config.AutopilotSpeechCustom
			settings.SpeechMinSeconds = 8
			settings.SpeechMaxSeconds = 8
			return settings
		},
		Now:    clock.Now,
		Tick:   2 * time.Millisecond,
		Seed:   42,
		Decide: motionDecider.decide,
		DecideSpeech: func(context.Context, DecisionInput) (Decision, error) {
			speechMu.Lock()
			speechCalls++
			speechMu.Unlock()
			return Decision{Hold: true, Say: "An independent line.", Next: TimingSoon}, nil
		},
		Announce: func(context.Context, string, SpeechSource) Announcement {
			return Announcement{Published: true, RequestID: "speech-1", AwaitPlayback: true}
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Shutdown)
	if _, err := manager.Start(t.Context(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	clock.Advance(9 * time.Second)
	waitFor(t, time.Second, func() bool {
		speechMu.Lock()
		defer speechMu.Unlock()
		return speechCalls == 1 && manager.Status().SpeechWaitingPlayback
	})
	if calls := motionDecider.callCount(); calls != 1 {
		t.Fatalf("speech deadline triggered %d motion decisions, want first start only", calls)
	}
	if status := manager.Status(); !status.SpeechWaitingPlayback || status.SpeechMs != 0 {
		t.Fatalf("waiting status = %+v", status)
	}
	if !manager.NotifySpeechPlaybackComplete("speech-1") {
		t.Fatal("playback acknowledgement was not accepted")
	}
	status := manager.Status()
	if status.SpeechWaitingPlayback || status.SpeechMs < 7_000 || status.SpeechMs > 8_000 {
		t.Fatalf("post-playback speech clock = %+v", status)
	}
	if manager.NotifySpeechPlaybackComplete("speech-1") {
		t.Fatal("duplicate playback acknowledgement was accepted")
	}
}

func TestAutopilotSpeechMotionPreservesSpeechTimingChoice(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	motionDecider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30},
		Next:    TimingLater,
	}}}
	manager, err := NewManager(Options{
		Ensure:   func(context.Context) (Engine, error) { return engine, nil },
		Current:  func() Engine { return engine },
		Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
		AutopilotSettings: func() config.AutopilotSettings {
			settings := config.DefaultAutopilotSettings()
			settings.MotionCadence = config.AutopilotMotionCustom
			settings.MotionMinSeconds = 60
			settings.MotionMaxSeconds = 60
			settings.SpeechCadence = config.AutopilotSpeechCustom
			settings.SpeechMinSeconds = 8
			settings.SpeechMaxSeconds = 24
			return settings
		},
		Now:    clock.Now,
		Tick:   2 * time.Millisecond,
		Seed:   42,
		Decide: motionDecider.decide,
		DecideSpeech: func(context.Context, DecisionInput) (Decision, error) {
			return Decision{
				Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 34},
				Say:     "A timed motion line.",
				Next:    TimingLater,
			}, nil
		},
		Announce: func(context.Context, string, SpeechSource) Announcement {
			return Announcement{Published: true, RequestID: "speech-motion-1", AwaitPlayback: true}
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Shutdown)
	if _, err := manager.Start(t.Context(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	clock.Advance(121 * time.Second)
	waitFor(t, time.Second, func() bool { return manager.Status().SpeechWaitingPlayback })
	manager.mu.Lock()
	timing := manager.speech.nextTiming
	manager.mu.Unlock()
	if timing != TimingLater {
		t.Fatalf("speech timing = %q, want later after speech-owned motion", timing)
	}
	if !manager.NotifySpeechPlaybackComplete("speech-motion-1") {
		t.Fatal("playback acknowledgement was not accepted")
	}
	if remaining := manager.Status().SpeechMs; remaining < 15_000 || remaining > 24_000 {
		t.Fatalf("later speech delay = %d ms, want 15-24 seconds", remaining)
	}
}

func TestAutopilotSpeechPublicationFailureDoesNotApplyMotion(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	motionDecider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30},
		Next:    TimingLater,
	}}}
	announcementAttempted := make(chan struct{})
	var announcementOnce sync.Once
	manager, err := NewManager(Options{
		Ensure:   func(context.Context) (Engine, error) { return engine, nil },
		Current:  func() Engine { return engine },
		Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
		AutopilotSettings: func() config.AutopilotSettings {
			settings := config.DefaultAutopilotSettings()
			settings.MotionCadence = config.AutopilotMotionCustom
			settings.MotionMinSeconds = 60
			settings.MotionMaxSeconds = 60
			settings.SpeechCadence = config.AutopilotSpeechCustom
			settings.SpeechMinSeconds = 8
			settings.SpeechMaxSeconds = 8
			return settings
		},
		Now:    clock.Now,
		Tick:   2 * time.Millisecond,
		Seed:   42,
		Decide: motionDecider.decide,
		DecideSpeech: func(context.Context, DecisionInput) (Decision, error) {
			return Decision{
				Segment:     Segment{PatternID: motion.PatternStroke, SpeedPercent: 40},
				Say:         "A line that cannot be published.",
				Next:        TimingNormal,
				Variability: VariabilityRestless,
			}, nil
		},
		Announce: func(context.Context, string, SpeechSource) Announcement {
			announcementOnce.Do(func() { close(announcementAttempted) })
			return Announcement{}
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Shutdown)
	if _, err := manager.Start(t.Context(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	clock.Advance(9 * time.Second)
	select {
	case <-announcementAttempted:
	case <-time.After(time.Second):
		t.Fatal("speech publication was not attempted")
	}
	engine.mu.Lock()
	reasons := append([]string(nil), engine.reasons...)
	engine.mu.Unlock()
	for _, reason := range reasons {
		if reason == "autopilot_speech" {
			t.Fatalf("failed speech publication applied coupled motion: reasons = %v", reasons)
		}
	}
}

func TestAutopilotChatActivityBlocksAutonomousWorkUntilComplete(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30}},
		{Hold: true, Next: TimingLater},
	}}
	manager := newAutopilotManager(t, engine, clock, decider, nil)
	if _, err := manager.Start(t.Context(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	activityID := manager.NotifyChatActivity()
	clock.Advance(150 * time.Second)
	time.Sleep(20 * time.Millisecond)
	if calls := decider.callCount(); calls != 1 {
		t.Fatalf("Autopilot made %d decisions during interactive chat, want first start only", calls)
	}
	manager.NotifyChatActivityComplete(activityID)
	waitFor(t, time.Second, func() bool { return decider.callCount() >= 2 })
}

func TestAutopilotCadenceRandomnessDoesNotPerturbPatternPlanner(t *testing.T) {
	newManager := func() *Manager {
		engine := &fakeEngine{}
		manager, err := NewManager(Options{
			Ensure:   func(context.Context) (Engine, error) { return engine, nil },
			Current:  func() Engine { return engine },
			Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
			Seed:     42,
		})
		if err != nil {
			t.Fatalf("NewManager: %v", err)
		}
		return manager
	}
	withCadence := newManager()
	withoutCadence := newManager()

	firstWith, _ := withCadence.nextPlannedSegment()
	firstWithout, _ := withoutCadence.nextPlannedSegment()
	withCadence.mu.Lock()
	for range 5 {
		withCadence.sampleMotionDelayLocked(TimingNormal)
		withCadence.sampleSpeechDelayLocked(TimingNormal)
	}
	withCadence.mu.Unlock()
	secondWith, _ := withCadence.nextPlannedSegment()
	secondWithout, _ := withoutCadence.nextPlannedSegment()

	if !reflect.DeepEqual(firstWith, firstWithout) || !reflect.DeepEqual(secondWith, secondWithout) {
		t.Fatalf(
			"cadence sampling changed pattern sequence: with=%+v/%+v without=%+v/%+v",
			firstWith,
			secondWith,
			firstWithout,
			secondWithout,
		)
	}
}

func TestAutopilotUserStopEndsModeWithoutRestart(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{{Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30, DurationMillis: 8000}}}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	manager.NotifyUserStop()
	engine.setState(false, false)
	callsAfterStop := decider.callCount()
	clock.Advance(30 * time.Second)
	time.Sleep(20 * time.Millisecond)

	if status := manager.Status(); status.Active {
		t.Fatalf("autopilot still active after user stop: %+v", status)
	}
	starts, _ := engine.counts()
	if starts != 1 {
		t.Fatalf("engine restarted after user stop: %d starts", starts)
	}
	if decider.callCount() != callsAfterStop {
		t.Fatal("decision step ran again after user stop")
	}
}

func TestAutopilotUserPauseCoversTransientIdleGapWithoutRestart(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{Dynamic: &motion.DynamicDefinition{
			CenterPercent: 50, SpanPercent: 42, SpanMinPercent: 24,
			SpanProfile: motion.DynamicSpanProfileWander, VariationPercent: 60,
		}, SpeedPercent: 30},
	}}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	callsBeforePause := decider.callCount()
	manager.mu.Lock()
	manager.motion.swayPoints = []swayPoint{{
		generation: manager.loop.generation, at: clock.Now().Add(time.Minute), speedPercent: 34,
	}}
	manager.mu.Unlock()

	finishPause, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("initial Pause was not admitted")
	}
	manager.mu.Lock()
	if len(manager.motion.swayPoints) != 1 || manager.motion.swayPoints[0].generation != manager.loop.generation {
		manager.mu.Unlock()
		t.Fatal("Pause invalidated the preserved intra-segment speed schedule")
	}
	manager.mu.Unlock()
	// Engine.Pause has killed dispatch but is waiting for transport Stop. This
	// is the exact live race: Running=false arrives before Paused=true.
	engine.setState(false, false)
	clock.Advance(5 * time.Minute)
	time.Sleep(30 * time.Millisecond)
	finishPause(true)
	engine.setState(false, true)

	if starts, retargets := engine.counts(); starts != 1 || retargets != 0 {
		t.Fatalf("paused Autopilot acted during transient idle: starts=%d retargets=%d", starts, retargets)
	}
	if calls := decider.callCount(); calls != callsBeforePause {
		t.Fatalf("paused Autopilot made %d decisions, want %d", calls, callsBeforePause)
	}
	if status := manager.Status(); !status.Active {
		t.Fatalf("Pause ended Autopilot instead of suspending it: %+v", status)
	}

	engine.setState(true, false)
	finishResume, admitted := manager.BeginUserResume()
	if !admitted {
		t.Fatal("Resume was not admitted")
	}
	finishResume(true)
	clock.Advance(5 * time.Minute)
	waitFor(t, time.Second, func() bool { return retargetCount(engine) >= 1 })
	if starts, _ := engine.counts(); starts != 1 {
		t.Fatalf("Resume replaced the preserved stream: starts=%d, want 1", starts)
	}
}

func TestAutopilotFailedPauseReleasesRecoveryLatch(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	decider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{PatternID: motion.PatternStroke, SpeedPercent: 30},
	}}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)

	finishPause, admitted := manager.BeginUserPause()
	if !admitted {
		t.Fatal("Pause was not admitted")
	}
	engine.setState(false, false)
	finishPause(false)
	clock.Advance(5 * time.Minute)
	waitFor(t, time.Second, func() bool {
		starts, _ := engine.counts()
		return starts >= 2
	})
	if status := manager.Status(); !status.Active {
		t.Fatalf("failed Pause ended Autopilot: %+v", status)
	}
}

func TestAutopilotTraceRecordsDecisionSource(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	traces := diagnostics.NewTraceRing(64)
	decider := &fakeDecider{decisions: []Decision{{
		Segment: Segment{PatternID: motion.PatternTease, SpeedPercent: 25, DurationMillis: 5000},
		Say:     "hello",
	}}}
	options := Options{
		Ensure:   func(context.Context) (Engine, error) { return engine, nil },
		Current:  func() Engine { return engine },
		Settings: func() config.MotionSettings { return config.DefaultSettings().Motion },
		Traces:   traces,
		Now:      clock.Now,
		Tick:     2 * time.Millisecond,
		Seed:     42,
		Decide:   decider.decide,
	}
	manager, err := NewManager(options)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(manager.Shutdown)

	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, time.Second, func() bool {
		for _, row := range traces.Rows() {
			if row.Planner != nil && row.Planner.Event == "autopilot_start" &&
				row.Planner.SegmentIndex == 1 && strings.Contains(row.Planner.Note, "model") && strings.Contains(row.Planner.Note, "say") {
				return true
			}
		}
		return false
	})
}

// A hold the human asked for behaves exactly like any other hold; only the
// reported source differs, so status can say why Autopilot leaves motion alone.
func TestAutopilotRequestedHoldKeepsSegmentAndReportsWhy(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	library := &motion.PatternDefinition{ID: "custom-wave", Name: "Custom wave"}
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{PatternID: library.ID, SpeedPercent: 40, DurationMillis: 4000}, Pattern: library},
		{Hold: true, Requested: true},
	}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	clock.Advance(150 * time.Second)
	waitFor(t, time.Second, func() bool {
		return decider.callCount() >= 2 && manager.Status().DecisionSource == "requested_hold"
	})
	if _, retargets := engine.counts(); retargets != 0 {
		t.Fatalf("requested hold produced %d engine retargets", retargets)
	}
}

// A chat turn that leaves the motion unchanged can still say something the
// planner must answer. It plans again as soon as the turn completes instead of
// waiting out the rest of the segment; chat activity alone does not.
func TestAutopilotReconsidersPromptlyAfterUnchangedChat(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	library := &motion.PatternDefinition{ID: "custom-wave", Name: "Custom wave"}
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{PatternID: library.ID, SpeedPercent: 40, DurationMillis: 4000}, Pattern: library},
		{Segment: Segment{PatternID: library.ID, SpeedPercent: 18, DurationMillis: 4000}, Pattern: library},
	}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	clock.Advance(time.Second)

	manager.NotifyChatActivityComplete(manager.NotifyChatActivity())
	time.Sleep(50 * time.Millisecond)
	if calls := decider.callCount(); calls != 1 {
		t.Fatalf("chat activity alone re-planned early: %d decisions", calls)
	}

	activity := manager.NotifyChatActivity()
	manager.ReconsiderAfterChat()
	manager.NotifyChatActivityComplete(activity)
	waitFor(t, time.Second, func() bool { return decider.callCount() >= 2 })
}

// Motion-only decisions are never published as dialogue, so the planner
// learns what pace its recent stretches used, and how long ago, from the
// scheduler. Without it a slow stretch never looked old enough to rebuild.
func TestAutopilotRemembersRecentStretchSpeeds(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	library := &motion.PatternDefinition{ID: "custom-wave", Name: "Custom wave"}
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{PatternID: library.ID, SpeedPercent: 40, DurationMillis: 4000}, Pattern: library},
		{Segment: Segment{PatternID: library.ID, SpeedPercent: 18, DurationMillis: 4000}, Pattern: library},
		{Segment: Segment{PatternID: library.ID, SpeedPercent: 16, DurationMillis: 4000}, Pattern: library},
	}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	advanceUntil(t, clock, func() bool { return decider.callCount() >= 3 })
	decider.mu.Lock()
	speeds := decider.inputs[2].RecentSpeeds
	decider.mu.Unlock()
	if len(speeds) != 2 || speeds[0].SpeedPercent != 40 || speeds[1].SpeedPercent != 18 || speeds[0].SecondsAgo <= speeds[1].SecondsAgo {
		t.Fatalf("recent stretch speeds %+v", speeds)
	}
}

// A slow stretch is held for a minute or two before it rebuilds, so the speed
// history covers three minutes rather than a fixed number of stretches.
func TestRecentStretchSpeedsCoverThreeMinutes(t *testing.T) {
	var m Manager
	start := time.Unix(0, 0)
	for i := range 20 {
		m.rememberSpeedLocked(15, start.Add(time.Duration(i)*14*time.Second), i == 19, nil)
	}
	steps := m.recentSpeedStepsLocked(start.Add(19 * 14 * time.Second))
	if len(steps) != 13 || steps[0].SecondsAgo != 168 || steps[len(steps)-1].SecondsAgo != 0 {
		t.Fatalf("recent stretch speeds %+v", steps)
	}
	// A speed set through chat stays marked, without any of the words.
	if steps[0].Interactive || !steps[len(steps)-1].Interactive {
		t.Fatalf("chat-set speed not marked: %+v", steps)
	}
}

// A person can ask for a pattern that played earlier, so the scheduler keeps
// the run's recent distinct continuous scores, newest first; a score that
// comes back replaces its older entry.
func TestAutopilotRemembersEarlierDistinctScores(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	flow := func(anchor int) *motion.FlowSpec {
		spec := motion.DefaultFlowSpec()
		spec.AnchorPercent = anchor
		return &spec
	}
	decider := &fakeDecider{decisions: []Decision{
		{Segment: Segment{Flow: flow(0), SpeedPercent: 30, DurationMillis: 4000}},
		{Segment: Segment{Flow: flow(100), SpeedPercent: 30, DurationMillis: 4000}},
		{Segment: Segment{Flow: flow(0), SpeedPercent: 40, DurationMillis: 4000}},
		{Segment: Segment{Flow: flow(50), SpeedPercent: 40, DurationMillis: 4000}},
		{Segment: Segment{Flow: flow(25), SpeedPercent: 40, DurationMillis: 4000}},
	}}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	advanceUntil(t, clock, func() bool { return len(manager.EarlierScores()) == 3 })
	// Anchors 0, 100, 0, 50 played before 25: the returning 0 is listed once,
	// newest first, and the playing score is not an earlier one.
	earlier := manager.EarlierScores()
	if earlier[0].Flow.AnchorPercent != 50 || earlier[1].Flow.AnchorPercent != 0 || earlier[2].Flow.AnchorPercent != 100 ||
		earlier[0].StartedSecondsAgo >= earlier[1].StartedSecondsAgo || earlier[1].StartedSecondsAgo >= earlier[2].StartedSecondsAgo {
		t.Fatalf("earlier scores %+v", earlier)
	}
}

// A planner shown only the playing score flipped between two templates every
// stretch. Motion planning also receives the scores just played, newest
// first, while the playing score is never listed as an earlier one.
func TestAutopilotPlanningSeesRecentScores(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	var decisions []Decision
	for _, anchor := range []int{0, 100, 50, 25} {
		spec := motion.DefaultFlowSpec()
		spec.AnchorPercent = anchor
		decisions = append(decisions, Decision{Segment: Segment{Flow: &spec, SpeedPercent: 30, DurationMillis: 4000}})
	}
	decider := &fakeDecider{decisions: decisions}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	advanceUntil(t, clock, func() bool {
		decider.mu.Lock()
		defer decider.mu.Unlock()
		return decider.calls >= 4
	})
	decider.mu.Lock()
	defer decider.mu.Unlock()
	for _, input := range decider.inputs {
		if input.CurrentFlow == nil || input.CurrentFlow.AnchorPercent != 50 {
			continue
		}
		var anchors []int
		for _, score := range input.RecentScores {
			anchors = append(anchors, score.Flow.AnchorPercent)
		}
		if !slices.Equal(anchors, []int{100, 0}) {
			t.Fatalf("recent scores while anchor 50 plays = %v, want [100 0]", anchors)
		}
		return
	}
	t.Fatal("no planning input while anchor 50 played")
}

func TestRecentPlanningScoresKeepsTheNewestThreeWithinThreeMinutes(t *testing.T) {
	spec := motion.DefaultFlowSpec()
	scores := []EarlierScore{
		{Flow: &spec, StartedSecondsAgo: 12}, {Flow: &spec, StartedSecondsAgo: 30}, {Flow: &spec, StartedSecondsAgo: 70},
		{Flow: &spec, StartedSecondsAgo: 90},
	}
	if got := recentPlanningScores(scores, nil); len(got) != 3 || got[2].StartedSecondsAgo != 70 {
		t.Fatalf("recent planning scores = %+v", got)
	}
	// A score kept for chat recall because the person spoke during it long ago
	// is not a recent stretch.
	old := []EarlierScore{{Flow: &spec, StartedSecondsAgo: 20}, {Flow: &spec, StartedSecondsAgo: 400}}
	if got := recentPlanningScores(old, nil); len(got) != 1 {
		t.Fatalf("recent planning scores = %+v", got)
	}
	// Auto timing can hold a score for five minutes. It is still something
	// just felt when replaced, even though it began outside the window.
	long := []EarlierScore{
		{Flow: &spec, StartedSecondsAgo: 310, PlayedSeconds: 300},
		{Flow: &spec, StartedSecondsAgo: 480, PlayedSeconds: 300},
		{Flow: &spec, StartedSecondsAgo: 481, PlayedSeconds: 300},
	}
	if got := recentPlanningScores(long, nil); len(got) != 2 || got[0].PlayedSeconds != 300 {
		t.Fatalf("long recently finished scores = %+v", got)
	}
}

// v1.4.0 answers "faster" near the speed limit by easing a slower direction.
// The person still feels the same strokes, so that pace edit must not make a
// long-running pattern look new or push other patterns out of the planner's
// memory. The exact earlier version stays available to "go back".
func TestEasingADirectionForPaceKeepsThePhraseAge(t *testing.T) {
	flow := func(anchor, up, down int) *motion.FlowSpec {
		spec := motion.DefaultFlowSpec()
		spec.AnchorPercent = anchor
		if up != 0 {
			spec.DirectionalPace = &motion.DirectionalPace{UpRatePercent: up, DownRatePercent: down}
		}
		return &spec
	}
	manager := &Manager{}
	start := time.Unix(1000, 0)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	autonomous := func(seconds int, spec *motion.FlowSpec) {
		manager.observeAutopilotPhraseLocked(at(seconds), segmentChoice{segment: Segment{Flow: spec, SpeedPercent: 40}})
	}
	chat := func(seconds int, spec *motion.FlowSpec) {
		manager.history.currentPhraseHeard = true
		manager.observeInteractivePhraseLocked(at(seconds), Segment{Flow: spec, SpeedPercent: 60}, nil)
	}
	autonomous(0, flow(0, 0, 0))
	autonomous(20, flow(50, 0, 0))
	autonomous(40, flow(100, 66, 100))
	chat(60, flow(100, 82, 100))
	chat(80, flow(100, 95, 100))
	chat(100, flow(100, 0, 0))
	if !manager.history.phraseChangedAt.Equal(at(40)) {
		t.Fatalf("three requests for more speed reset the phrase age to %v", manager.history.phraseChangedAt.Sub(start))
	}
	recall := manager.earlierScoresLocked(at(110))
	if len(recall) == 0 || recall[0].Flow.DirectionalPace == nil || recall[0].Flow.DirectionalPace.UpRatePercent != 95 || recall[0].PlayedSeconds != 20 {
		t.Fatalf("the exact earlier version is not recallable: %+v", recall)
	}
	var anchors []int
	for _, score := range recentPlanningScores(recall, manager.history.currentPhrase.Flow) {
		anchors = append(anchors, score.Flow.AnchorPercent)
	}
	if !slices.Equal(anchors, []int{50, 0}) {
		t.Fatalf("planner's recent ideas %v, want the two other patterns", anchors)
	}
	// A new, reversed or stronger accent changes how the strokes feel.
	for i, spec := range []*motion.FlowSpec{flow(100, 80, 100), flow(100, 100, 80), flow(100, 100, 60), flow(0, 100, 80)} {
		seconds := 120 + 20*i
		autonomous(seconds, spec)
		if !manager.history.phraseChangedAt.Equal(at(seconds)) || manager.history.decisionsAtCurrentPhrase != 0 {
			t.Fatalf("texture change %d kept the previous phrase age", i)
		}
	}
	if got := len(manager.earlierScoresLocked(at(300))); got > 6 {
		t.Fatalf("recall memory grew to %d scores", got)
	}
}

// Planning can change the character every stretch, so a score that played
// while the person spoke stays recallable after newer scores would have pushed
// it out.
func TestAutopilotKeepsScoresHeardWhileThePersonSpoke(t *testing.T) {
	engine := &fakeEngine{}
	clock := &fakeClock{now: time.Unix(0, 0)}
	var decisions []Decision
	for _, anchor := range []int{0, 100, 50, 25, 75, 10, 90} {
		spec := motion.DefaultFlowSpec()
		spec.AnchorPercent = anchor
		decisions = append(decisions, Decision{Segment: Segment{Flow: &spec, SpeedPercent: 30, DurationMillis: 4000}})
	}
	decider := &fakeDecider{decisions: decisions}
	manager := newAutopilotManager(t, engine, clock, decider, &announceLog{})
	if _, err := manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForAutonomousStart(t, manager, engine)
	advanceUntil(t, clock, func() bool { return len(manager.EarlierScores()) == 1 })
	// The person speaks while anchor 100 plays.
	manager.NotifyChatActivityComplete(manager.NotifyChatActivity())
	advanceUntil(t, clock, func() bool {
		earlier := manager.EarlierScores()
		return len(earlier) > 0 && earlier[0].Flow.AnchorPercent == 10
	})
	var anchors []int
	for _, score := range manager.EarlierScores() {
		anchors = append(anchors, score.Flow.AnchorPercent)
	}
	if !slices.Equal(anchors, []int{10, 75, 25, 100}) {
		t.Fatalf("earlier anchors %v, want the three latest and the heard 100", anchors)
	}
}

// advanceUntil keeps the fake clock moving in small steps until cond holds,
// so a test does not depend on how many ticks one planning boundary takes.
func advanceUntil(t *testing.T, clock *fakeClock, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached while advancing the clock")
		}
		clock.Advance(10 * time.Second)
		time.Sleep(2 * time.Millisecond)
	}
}

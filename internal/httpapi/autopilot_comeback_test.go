package httpapi

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// A brief change makes two edits a couple of seconds apart. On the real engine
// both have to join the stream already playing: no Stop, no jump, and the
// interrupted motion exactly as it was.
func TestBriefChangeSplicesIntoTheLiveStream(t *testing.T) {
	flow := func(low, anchor int) *motion.FlowSpec {
		spec := motion.DefaultFlowSpec()
		spec.MinPercent, spec.AnchorPercent = low, anchor
		return &spec
	}
	fake := transport.NewFake()
	engine, err := motion.NewEngine(motion.EngineOptions{Transport: fake, Traces: diagnostics.NewTraceRing(512)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "test") })
	limits := config.DefaultSettings().Motion
	limits.SpeedMinPercent, limits.SpeedMaxPercent = 10, 70
	decisions := []modes.Decision{
		{Segment: modes.Segment{Flow: flow(0, 50), SpeedPercent: 55}, NextCheck: 2 * time.Second},
		{Segment: modes.Segment{Flow: flow(45, 100), SpeedPercent: 30}, NextCheck: 30 * time.Second, ReturnAfter: 2 * time.Second},
	}
	calls := 0
	manager, err := modes.NewManager(modes.Options{
		Ensure:  func(context.Context) (modes.Engine, error) { return engine, nil },
		Current: func() modes.Engine { return engine }, Settings: func() config.MotionSettings { return limits },
		MotionGenerationMode: func() string { return config.LLMMotionModeLayered }, Traces: diagnostics.NewTraceRing(64), Seed: 7,
		Decide: func(context.Context, modes.DecisionInput) (modes.Decision, error) {
			decision := decisions[min(calls, len(decisions)-1)]
			calls++
			return decision, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Shutdown)
	if _, err := manager.Start(t.Context(), modes.ModeAutopilot); err != nil {
		t.Fatal(err)
	}
	wait := func(what string, done func(motion.MotionTarget) bool) {
		t.Helper()
		for deadline := time.Now().Add(12 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if state := engine.Snapshot(); state.Running && state.Target.Flow != nil && done(state.Target) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v", what, engine.Snapshot().Target)
			}
		}
	}
	wait("start", func(target motion.MotionTarget) bool { return target.SpeedPercent == 55 })
	before := engine.Snapshot().Target
	stops := len(stopCommands(fake))
	wait("the brief change never played", func(target motion.MotionTarget) bool { return target.Flow.MinPercent == 45 })
	changed := time.Now()
	wait("the interrupted motion never came back", func(target motion.MotionTarget) bool { return target.Flow.MinPercent == 0 })
	if played := time.Since(changed); played < 1700*time.Millisecond || played > 3*time.Second {
		t.Fatalf("the change played for %s, want about 2 s", played)
	}
	if back := engine.Snapshot().Target; back.SpeedPercent != before.SpeedPercent || back.Flow.AnchorPercent != before.Flow.AnchorPercent {
		t.Fatalf("came back as %+v, want %+v", back, before)
	}
	time.Sleep(1500 * time.Millisecond)
	if !engine.Snapshot().Running || len(stopCommands(fake)) != stops {
		t.Fatal("a brief change stopped the stream")
	}

	checkSentPath(t, fake)
}

// "Keep it exactly like this" is about what the person feels while saying it.
// During a brief change that is the change, not the motion it interrupted.
func TestAskingToStayKeepsABriefChange(t *testing.T) {
	fake := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{Transport: fake, MotionTransport: fake, LLMProvider: &scriptedLLMProvider{}})
	t.Cleanup(s.Close)
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.LLM.MotionGenerationMode = config.LLMMotionModeLayered
		return x
	})
	accent := motion.DefaultFlowSpec()
	accent.MinPercent, accent.AnchorPercent = 45, 100
	usual := motion.DefaultFlowSpec()
	calls := 0
	manager, err := modes.NewManager(modes.Options{
		Ensure: func(context.Context) (modes.Engine, error) {
			engine, admission, err := s.motionEngineForStart()
			return admittedMotionEngine{Engine: engine, admission: admission}, err
		},
		Current: func() modes.Engine {
			if engine := s.currentMotionEngine(); engine != nil {
				return engine
			}
			return nil
		},
		Settings: func() config.MotionSettings { x, _ := s.store.Snapshot(); return x.EffectiveMotion() },
		Traces:   s.traces, Tick: 5 * time.Millisecond, Seed: 7,
		Decide: func(ctx context.Context, _ modes.DecisionInput) (modes.Decision, error) {
			if held, ok := s.requestedAutopilotHold(ctx); ok {
				return held, nil
			}
			if calls++; calls == 1 {
				return modes.Decision{Segment: modes.Segment{Flow: &usual, SpeedPercent: 30}, NextCheck: 2 * time.Second}, nil
			}
			return modes.Decision{Segment: modes.Segment{Flow: &accent, SpeedPercent: 25}, NextCheck: time.Minute, ReturnAfter: 2 * time.Second}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.modes = manager
	t.Cleanup(manager.Shutdown)
	if _, err := manager.Start(t.Context(), modes.ModeAutopilot); err != nil {
		t.Fatal(err)
	}
	band := func() int {
		if engine := s.currentMotionEngine(); engine != nil && engine.Snapshot().Target.Flow != nil {
			return engine.Snapshot().Target.Flow.MinPercent
		}
		return -1
	}
	for deadline := time.Now().Add(8 * time.Second); band() != accent.MinPercent; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the brief change never played")
		}
	}
	session, err := s.chatLog.ActiveSessionIDContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	stay := true
	activity := manager.NotifyChatActivity()
	s.afterLiveChatTurn(session, chat.AssistantResponse{StayUnchanged: &stay})
	manager.NotifyChatActivityComplete(activity)
	for deadline := time.Now().Add(2800 * time.Millisecond); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if got := band(); got != accent.MinPercent {
			t.Fatalf("asked to stay, but the motion changed to a band from %d%%", got)
		}
	}
}

// checkSentPath follows what was sent, letting later points replace the tail
// they revise, and fails on a jump no stroke could make.
func checkSentPath(t *testing.T, fake *transport.Fake) {
	t.Helper()
	path := map[int64]float64{}
	var times []int64
	for _, command := range fake.Commands() {
		if command.PointsAdd == nil || len(command.PointsAdd.Points) == 0 {
			continue
		}
		for len(times) > 0 && times[len(times)-1] >= command.PointsAdd.Points[0].TimeMillis {
			times = times[:len(times)-1]
		}
		for _, point := range command.PointsAdd.Points {
			times = append(times, point.TimeMillis)
			path[point.TimeMillis] = point.PositionPercent
		}
	}
	for i := 1; i < len(times); i++ {
		elapsed := float64(times[i]-times[i-1]) / 1000
		if rate := math.Abs(path[times[i]]-path[times[i-1]]) / elapsed; rate > 480 {
			t.Fatalf("the stream jumps from %.1f to %.1f in %.0f ms", path[times[i-1]], path[times[i]], 1000*elapsed)
		}
	}
	if len(times) < 40 {
		t.Fatalf("only %d points were sent", len(times))
	}
}

func stopCommands(fake *transport.Fake) []transport.Command {
	var stops []transport.Command
	for _, command := range fake.Commands() {
		if command.Kind == transport.CommandKindStop {
			stops = append(stops, command)
		}
	}
	return stops
}

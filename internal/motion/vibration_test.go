package motion

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func TestVibrationEnvelopeBoundsAndContinuity(t *testing.T) {
	for _, mode := range []string{"steady", "wave", "pulse", "off", "follow"} {
		for _, period := range []float64{0.5, 3, 30} {
			spec := VibrationSpec{Mode: mode, MinPercent: 10, MaxPercent: 85, PeriodSeconds: period}
			if mode == "steady" {
				spec.MinPercent, spec.PeriodSeconds = spec.MaxPercent, 0
			}
			if mode == "off" || mode == "follow" {
				spec.MinPercent, spec.MaxPercent, spec.PeriodSeconds = 0, 0, 0
			}
			if err := spec.Validate(); err != nil {
				t.Fatal(err)
			}
			plan := vibrationPlan{spec: spec}
			previous := plan.LevelAt(0)
			for at := int64(1); at < 60_000; at++ {
				value := plan.LevelAt(at)
				if math.IsNaN(value) || value < 0 || value > 100 || math.Abs(value-previous) > 2 {
					t.Fatalf("%s period=%g at=%d value=%g previous=%g", mode, period, at, value, previous)
				}
				previous = value
			}
		}
	}
}

func TestIndependentVibrationUsesTheChosenLevelWithoutARetargetRamp(t *testing.T) {
	e := &Engine{}
	e.setVibrationLocked(VibrationSpec{Mode: "steady", MinPercent: 20, MaxPercent: 20}, 0)
	e.setVibrationLocked(VibrationSpec{Mode: "steady", MinPercent: 80, MaxPercent: 80}, 3000)
	if level := e.vibration.LevelAt(3000); level != 80 {
		t.Fatalf("independent level was forced through a ramp: %v", level)
	}
	e.setVibrationLocked(VibrationSpec{Mode: "wave", MinPercent: 10, MaxPercent: 90, PeriodSeconds: 4}, 4000)
	if e.vibration.LevelAt(4000) != 10 || e.vibration.LevelAt(6000) != 90 {
		t.Fatal("wave no longer uses its chosen range and period")
	}
}

func TestCanceledVibrationEditDoesNotStopHealthyRun(t *testing.T) {
	linear, scalar := transport.NewFake(), transport.NewFake()
	owner := transport.NewLinkedSession([]transport.LinkedParticipant{{ID: "handy", Transport: linear}, {ID: "vibrator", Transport: scalar}}, false)
	e := newTestEngine(t, owner, diagnostics.NewTraceRing(64), time.Hour)
	if _, err := e.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = e.Stop(context.Background(), "cleanup") })
	before := e.Snapshot()
	count := len(scalar.Commands())
	admission := e.AdmissionGeneration()
	e.commandMu.Lock()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := e.ApplyVibration(ctx, VibrationSpec{Mode: "off"}, admission); done <- err }()
	cancel()
	e.commandMu.Unlock()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	after := e.Snapshot()
	if !after.Running || after.Generation != before.Generation || after.Target.Vibration != nil || count != len(scalar.Commands()) {
		t.Fatal("canceled turn changed or stopped output")
	}
}

func TestLinearTargetPromotesVibrationOnlyThroughPreparedStart(t *testing.T) {
	linear, scalar := transport.NewFake(), transport.NewFake()
	owner := transport.NewLinkedSession([]transport.LinkedParticipant{{ID: "handy", Transport: linear}, {ID: "vibrator", Transport: scalar}}, false)
	e := newTestEngine(t, owner, diagnostics.NewTraceRing(64), time.Hour)
	target := testTarget()
	target.VibrationOnly, target.Vibration = true, &VibrationSpec{Mode: "steady", MinPercent: 30, MaxPercent: 30}
	if _, err := e.Start(t.Context(), target, config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = e.Stop(context.Background(), "cleanup") })
	after, err := e.ApplyTarget(t.Context(), testTarget(), "library_or_autopilot")
	if err != nil || !after.Running || after.Target.VibrationOnly || after.Target.Vibration == nil {
		t.Fatalf("promotion failed: %+v %v", after, err)
	}
	if countCommands(linear.Commands(), transport.CommandKindPointsPlay) != 1 || countCommands(linear.Commands(), transport.CommandKindStrokeWindow) != 1 {
		t.Fatal("Handy was not prepared and started")
	}
}

func TestRetiredVibratorCannotReportSuccessfulEditOrStopHealthyHandy(t *testing.T) {
	linear, scalar := transport.NewFake(), transport.NewFake()
	owner := transport.NewLinkedSession([]transport.LinkedParticipant{{ID: "handy", Transport: linear}, {ID: "vibrator", Transport: scalar}}, true)
	e := newTestEngine(t, owner, diagnostics.NewTraceRing(64), time.Hour)
	if _, err := e.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = e.Stop(context.Background(), "cleanup") })
	// Retire through the real linked failure policy by making the scalar owner
	// unhealthy, then sample diagnostics as the engine health loop does.
	if _, err := scalar.Stop(t.Context(), transport.StopCommand{Reason: "lost"}); err != nil {
		t.Fatal(err)
	}
	_ = owner.Diagnostics()
	status := owner.(transport.LinkedSessionStatusProvider).LinkedSessionStatus()
	if len(status.RetiredDevices) != 1 || status.RetiredDevices[0] != "vibrator" {
		t.Fatalf("not retired: %+v", status)
	}
	count := len(linear.Commands())
	_, err := e.ApplyVibration(t.Context(), VibrationSpec{Mode: "steady", MinPercent: 40, MaxPercent: 40}, e.AdmissionGeneration())
	if !errors.Is(err, transport.ErrVibrationUnavailable) || !e.Snapshot().Running || len(linear.Commands()) != count || e.Snapshot().Target.Vibration != nil {
		t.Fatalf("retired output affected survivor: %v", err)
	}
}

func TestVibrationChangePreservesLinearPlanAndStopFence(t *testing.T) {
	linear, scalar := transport.NewFake(), transport.NewFake()
	owner := transport.NewLinkedSession([]transport.LinkedParticipant{{ID: "handy", Label: "Handy", Transport: linear}, {ID: "vibrator", Label: "Vibrator", Transport: scalar}}, false)
	engine := newTestEngine(t, owner, diagnostics.NewTraceRing(64), time.Hour)
	if _, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "cleanup") })
	before := engine.Snapshot()
	linearBefore := len(linear.Commands())
	admission := engine.AdmissionGeneration()
	spec := VibrationSpec{Mode: "wave", MinPercent: 15, MaxPercent: 70, PeriodSeconds: 4}
	after, err := engine.ApplyVibration(t.Context(), spec, admission)
	if err != nil {
		t.Fatal(err)
	}
	if after.PlanID != before.PlanID || after.NextSampleMillis != before.NextSampleMillis || after.Target.SpeedPercent != before.Target.SpeedPercent || !reflect.DeepEqual(after.Target.Flow, before.Target.Flow) || len(linear.Commands()) != linearBefore {
		t.Fatal("vibration edit touched the Handy plan or dispatch")
	}
	last := scalar.Commands()[len(scalar.Commands())-1].PointsAdd
	if last == nil || len(last.Points) != 0 || last.Vibration == nil || len(last.Vibration.Points) < 2 {
		t.Fatalf("missing independent frame: %+v", last)
	}
	countBeforeRepair := len(scalar.Commands())
	if _, err := engine.ApplyVibrationIfCurrent(t.Context(), spec, admission, before.Generation); err == nil || len(scalar.Commands()) != countBeforeRepair {
		t.Fatal("stale repair overwrote a newer vibration change")
	}
	if _, err := engine.Stop(t.Context(), "stop"); err != nil {
		t.Fatal(err)
	}
	count := len(scalar.Commands())
	if _, err := engine.ApplyVibration(t.Context(), spec, admission); err == nil || len(scalar.Commands()) != count {
		t.Fatal("late change crossed Stop")
	}
}

func TestVibrationOnlyStartDoesNotDispatchToIdleHandy(t *testing.T) {
	linear, scalar := transport.NewFake(), transport.NewFake()
	owner := transport.NewLinkedSession([]transport.LinkedParticipant{{ID: "handy", Label: "Handy", Transport: linear}, {ID: "vibrator", Label: "Vibrator", Transport: scalar}}, false)
	engine := newTestEngine(t, owner, diagnostics.NewTraceRing(64), time.Hour)
	target := testTarget()
	target.VibrationOnly, target.Vibration = true, &VibrationSpec{Mode: "steady", MinPercent: 40, MaxPercent: 40}
	state, err := engine.Start(t.Context(), target, config.DefaultSettings().Motion)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "cleanup") })
	if !state.Running || len(linear.Commands()) != 0 || countCommands(scalar.Commands(), transport.CommandKindPointsPlay) != 1 {
		t.Fatal("vibration-only start reached idle Handy")
	}
	if owner.Diagnostics().PlaybackState == "stale" {
		t.Fatal("idle Handy was treated as failed participant")
	}
	if _, err := engine.Stop(t.Context(), "global_stop"); err != nil {
		t.Fatal(err)
	}
	if countCommands(linear.Commands(), transport.CommandKindStop) != 1 || countCommands(scalar.Commands(), transport.CommandKindStop) != 1 {
		t.Fatal("global Stop missed an output")
	}
}

// A linked run idles its stroker while only vibration plays. A stroker alone
// has nothing to idle it: it would play the positions the run carries, without
// being positioned first.
func TestVibrationOnlyRunNeedsAVibrator(t *testing.T) {
	stroker := transport.NewFake()
	engine := newTestEngine(t, stroker, diagnostics.NewTraceRing(64), time.Hour)
	target := testTarget()
	target.VibrationOnly, target.Vibration = true, &VibrationSpec{Mode: "steady", MinPercent: 40, MaxPercent: 40}
	state, err := engine.Start(t.Context(), target, config.DefaultSettings().Motion)
	if !errors.Is(err, transport.ErrVibrationUnavailable) || state.Running || len(stroker.Commands()) != 0 {
		t.Fatalf("a stroker took a vibration-only run: %v, %d commands", err, len(stroker.Commands()))
	}
	if _, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
		t.Fatalf("the refused run kept an ordinary one from starting: %v", err)
	}
	_, _ = engine.Stop(context.Background(), "cleanup")
}

// Only a linked run waits for a vibrator that may return, because its other
// devices play on. When the absent vibrator is all there is, the run is over.
func TestRunEndsWhenItsOnlyVibratorIsAway(t *testing.T) {
	device := newPlaybackStateTransport("playing")
	engine := newTestEngine(t, device, diagnostics.NewTraceRing(64), 5*time.Millisecond)
	if _, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "cleanup") })
	device.SetPlaybackState(transport.PlaybackStateAway)
	for deadline := time.Now().Add(2 * time.Second); engine.Snapshot().Running; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the run went on without its only device")
		}
	}
	if fault := engine.Snapshot().Fault; fault == nil {
		t.Fatal("the stop was not explained")
	}
}

func TestVibrationOnlyPauseResumeAndNewStart(t *testing.T) {
	linear, scalar := transport.NewFake(), transport.NewFake()
	owner := transport.NewLinkedSession([]transport.LinkedParticipant{{ID: "handy", Label: "Handy", Transport: linear}, {ID: "vibrator", Label: "Vibrator", Transport: scalar}}, false)
	engine := newTestEngine(t, owner, diagnostics.NewTraceRing(64), time.Hour)
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "cleanup") })
	target := testTarget()
	spec := VibrationSpec{Mode: "pulse", MinPercent: 10, MaxPercent: 60, PeriodSeconds: 3}
	target.VibrationOnly, target.Vibration = true, &spec
	if _, err := engine.Start(t.Context(), target, config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Pause(t.Context(), "pause"); err != nil {
		t.Fatal(err)
	}
	count := len(scalar.Commands())
	if _, err := engine.ApplyVibration(t.Context(), spec, engine.AdmissionGeneration()); err == nil || count != len(scalar.Commands()) {
		t.Fatal("model changed paused output")
	}
	resumed, err := engine.Resume(t.Context(), "resume")
	if err != nil || !resumed.Target.VibrationOnly || resumed.Target.Vibration == nil || *resumed.Target.Vibration != spec {
		t.Fatalf("resume lost envelope: %+v %v", resumed, err)
	}
	if countCommands(linear.Commands(), transport.CommandKindPointsPlay) != 0 {
		t.Fatal("resume started idle Handy")
	}
	if _, err := engine.Stop(t.Context(), "stop"); err != nil {
		t.Fatal(err)
	}
	started, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion)
	if err != nil || started.Target.Vibration != nil || started.Target.VibrationOnly {
		t.Fatalf("new run inherited override: %+v %v", started, err)
	}
}

func TestVibrationFollowCarriesARangeInPercentOfMax(t *testing.T) {
	for _, spec := range []VibrationSpec{
		{Mode: "follow"},
		{Mode: "follow", MaxPercent: 60},
		{Mode: "follow", MinPercent: 20, MaxPercent: 70},
	} {
		if err := spec.Validate(); err != nil {
			t.Fatalf("%+v: %v", spec, err)
		}
	}
	for _, spec := range []VibrationSpec{
		{Mode: "follow", MinPercent: 70, MaxPercent: 20},
		{Mode: "follow", MaxPercent: 60, PeriodSeconds: 2},
		{Mode: "off", MaxPercent: 10},
	} {
		if err := spec.Validate(); err == nil {
			t.Fatalf("accepted %+v", spec)
		}
	}
	e := &Engine{}
	e.setVibrationLocked(VibrationSpec{Mode: "follow", MinPercent: 20, MaxPercent: 70}, 0)
	frame := e.vibrationFrameLocked(0)
	if !frame.Follow || frame.FollowMinPercent != 20 || frame.FollowMaxPercent != 70 || len(frame.Points) != 0 {
		t.Fatalf("follow frame = %+v", frame)
	}
}

func TestFollowSpeedBandMatchesTheSavedSpeedLimits(t *testing.T) {
	settings := config.DefaultSettings().EffectiveMotion()
	low, high := FollowSpeedBand(settings)
	// Speed 20 and 80 on the original Handy: 102.6 and 325.7 mm/s over 110 mm.
	if math.Abs(low-0.933) > 0.005 || math.Abs(high-2.961) > 0.005 {
		t.Fatalf("band = %.3f..%.3f spans/s", low, high)
	}
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 50, 50
	if low, high := FollowSpeedBand(settings); low != high {
		t.Fatalf("a single saved speed gave %.3f..%.3f", low, high)
	}
}

func TestVibrationEnvelopeHorizonMatchesCloudRefillMargin(t *testing.T) {
	spec := VibrationSpec{Mode: "pulse", MinPercent: 20, MaxPercent: 100, PeriodSeconds: 2, Beats: 2, RestPercent: 50}
	e := &Engine{
		dispatchInterval:               200 * time.Millisecond,
		minimumBufferedLeadMillis:      1500,
		minimumMediaBufferedLeadMillis: 10_000,
		refillArrivalMarginMillis:      2500,
		latencyMillis:                  []int64{1216}, // capped at 1000 ms allowance
	}
	e.setVibrationLocked(spec, 0)

	frame := e.vibrationFrameLocked(10_000)
	if frame == nil || len(frame.Points) == 0 {
		t.Fatal("missing vibration frame")
	}
	if len(frame.Points) > transport.MaxVibrationFramePoints {
		t.Fatalf("frame points = %d > MaxVibrationFramePoints (%d)", len(frame.Points), transport.MaxVibrationFramePoints)
	}
	last := frame.Points[len(frame.Points)-1].TimeMillis
	if last < 15_200 {
		t.Fatalf("vibration horizon tail = %d ms, want >= 15200 ms (5.2 s ahead)", last)
	}
	if e.vibrationTail != last {
		t.Fatalf("vibrationTail = %d, want exact last point %d", e.vibrationTail, last)
	}
	if got := e.vibrationRefillLeadMillisLocked(); got != 3700 {
		t.Fatalf("vibrationRefillLeadMillisLocked = %d, want 3700", got)
	}
	// Media mode must keep the bounded refill trigger below the frame horizon so
	// dispatchVibrationIfNeeded never spams every 200 ms tick.
	e.plan.Target.Media = &MediaTimelineDefinition{}
	if refill, ahead := e.vibrationRefillLeadMillisLocked(), e.vibrationAheadMillisLocked(); refill >= ahead {
		t.Fatalf("media refill lead (%d) >= ahead (%d)", refill, ahead)
	}
}

type delayedLinkedPrimary struct {
	*transport.Fake
	delayOnAppend int64
	delay         time.Duration
	appends       atomic.Int64
}

func (p *delayedLinkedPrimary) MotionTimingCapabilities() transport.MotionTimingCapabilities {
	return transport.MotionTimingCapabilities{
		MinimumBufferedLead: 1500 * time.Millisecond,
		RefillArrivalMargin: 2500 * time.Millisecond,
	}
}

func (p *delayedLinkedPrimary) AppendPoints(ctx context.Context, cmd transport.AppendPointsCommand) (transport.CommandResult, error) {
	n := p.appends.Add(1)
	if p.delayOnAppend > 0 && n == p.delayOnAppend {
		timer := time.NewTimer(p.delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return transport.CommandResult{}, ctx.Err()
		case <-timer.C:
		}
	}
	return p.Fake.AppendPoints(ctx, cmd)
}

func TestFiniteProgramZeroesIndependentVibrationAtCompletion(t *testing.T) {
	e := &Engine{
		dispatchInterval:          200 * time.Millisecond,
		minimumBufferedLeadMillis: 1500,
		refillArrivalMarginMillis: 2500,
		plan: MotionPlan{
			Loop:          false,
			HandoffMillis: 0,
			PeriodMillis:  1235,
			PhaseOffset:   0,
		},
		vibrationResolution: VibrationResolution{OffsetMillis: 100},
	}
	e.setVibrationLocked(VibrationSpec{Mode: "steady", MinPercent: 80, MaxPercent: 80}, 0)

	frame := e.vibrationFrameLocked(500)
	if frame == nil || len(frame.Points) == 0 {
		t.Fatal("missing vibration frame")
	}
	if len(frame.Points) > transport.MaxVibrationFramePoints {
		t.Fatalf("points = %d > MaxVibrationFramePoints (%d)", len(frame.Points), transport.MaxVibrationFramePoints)
	}
	const cutoff = int64(1135) // 1235 ms completion - 100 ms positive timing offset
	sawCutoff := false
	for _, pt := range frame.Points {
		if pt.TimeMillis == cutoff {
			sawCutoff = true
		}
		if pt.TimeMillis >= cutoff && pt.LevelPercent != 0 {
			t.Fatalf("point at %d ms had nonzero level %v past finite cutoff %d ms", pt.TimeMillis, pt.LevelPercent, cutoff)
		}
		if pt.TimeMillis < cutoff && pt.LevelPercent != 80 {
			t.Fatalf("point at %d ms before cutoff had level %v, want 80", pt.TimeMillis, pt.LevelPercent)
		}
	}
	if !sawCutoff {
		t.Fatalf("expected explicit zero boundary knot at %d ms", cutoff)
	}
	if last := frame.Points[len(frame.Points)-1].TimeMillis; last < 3000 {
		t.Fatalf("frame lost coverage tail (%d ms) needed until engine completes cleanly", last)
	}
}

func TestLinkedStarvedParticipantRecordsStarvedFaultKind(t *testing.T) {
	primary := transport.NewFake()
	companion := newPlaybackStateTransport("playing")
	linked := transport.NewLinkedSession([]transport.LinkedParticipant{
		{ID: "handy", Label: "Handy", Transport: primary},
		{ID: "vibrator", Label: "Vibrator", Transport: companion},
	}, false)
	faults := &faultRecorder{}
	engine, err := NewEngine(EngineOptions{
		Transport:        linked,
		Traces:           diagnostics.NewTraceRing(128),
		ChunkSize:        4,
		SampleInterval:   25 * time.Millisecond,
		DispatchInterval: time.Hour,
		StreamIDPrefix:   "starve-linked",
		ArchiveFault:     faults.archive,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "cleanup") })

	companion.SetPlaybackState("starved")
	if err := engine.ensurePlaybackHealthy(t.Context(), engine.runEpoch, "append_points"); err == nil {
		t.Fatal("starved linked companion did not trigger recovery")
	}
	recorded, _ := faults.recorded()
	if len(recorded) == 0 || recorded[len(recorded)-1].Kind != FaultStarved {
		t.Fatalf("recorded faults = %+v, want kind %q", recorded, FaultStarved)
	}
}

func TestLinkedCloudSpikeKeepsIndependentVibrationCovered(t *testing.T) {
	primary := &delayedLinkedPrimary{
		Fake:          transport.NewFake(),
		delayOnAppend: 5,
		delay:         450 * time.Millisecond,
	}
	companion := transport.NewFake()
	linked := transport.NewLinkedSession([]transport.LinkedParticipant{
		{ID: "handy", Label: "Handy", Transport: primary},
		{ID: "vibrator", Label: "Vibrator", Transport: companion},
	}, false)
	faults := &faultRecorder{}
	engine, err := NewEngine(EngineOptions{
		Transport:        linked,
		Traces:           diagnostics.NewTraceRing(256),
		ChunkSize:        8,
		SampleInterval:   50 * time.Millisecond,
		DispatchInterval: 50 * time.Millisecond,
		StreamIDPrefix:   "cloud-vib",
		ArchiveFault:     faults.archive,
	})
	if err != nil {
		t.Fatal(err)
	}
	target := testTarget()
	target.Vibration = &VibrationSpec{Mode: "pulse", MinPercent: 25, MaxPercent: 100, PeriodSeconds: 2, Beats: 2, RestPercent: 50}
	if _, err := engine.Start(t.Context(), target, config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "cleanup") })

	// Wait until the delayed append completes and confirm every vibration frame
	// stayed well ahead of playback (surviving >3s spikes) with zero faults.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if primary.appends.Load() >= 6 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	snap := engine.Snapshot()
	if !snap.Running {
		t.Fatalf("linked engine stopped during Cloud latency spike: fault=%+v", snap.Fault)
	}
	if recorded, _ := faults.recorded(); len(recorded) > 0 {
		t.Fatalf("unexpected faults during Cloud latency spike: %+v", recorded)
	}
	var maxSpan int64
	for _, cmd := range companion.Commands() {
		if cmd.PointsAdd != nil && cmd.PointsAdd.Vibration != nil && len(cmd.PointsAdd.Vibration.Points) > 1 {
			pts := cmd.PointsAdd.Vibration.Points
			if len(pts) > transport.MaxVibrationFramePoints {
				t.Fatalf("vibration frame exceeded transport bound: %d", len(pts))
			}
			span := pts[len(pts)-1].TimeMillis - pts[0].TimeMillis
			if span > maxSpan {
				maxSpan = span
			}
		}
	}
	if maxSpan < 4000 {
		t.Fatalf("max vibration coverage span = %d ms, want >= 4000 ms for Cloud refill margin", maxSpan)
	}
}

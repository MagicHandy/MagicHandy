package motion

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func framesThrough(samples []MotionSample, through int64) []MotionSample {
	for i, sample := range samples {
		if sample.TimeMillis > through {
			return samples[:i]
		}
	}
	return samples
}

func busiestSecond(samples []MotionSample) int {
	best, left := 0, 0
	for i := range samples {
		for samples[i].TimeMillis-samples[left].TimeMillis >= 1000 {
			left++
		}
		best = max(best, i-left+1)
	}
	return best
}

// An edit used to give every stroke in its lookahead window the precise fit.
// On the Original Handy over Cloud the ordinary strokes after a join then
// carried four times the steady point rate for about a second, the density
// that stuttered in the October hardware comparison.
func TestSparseFitResumesAfterAJoin(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	short, err := FlowTarget(layeredSpeedFixture("short", 32), settings)
	if err != nil {
		t.Fatal(err)
	}
	steady := sparseReviewEngine(t, layeredSpeedFixture("short", 32), true)
	var reference []MotionSample
	for steady.nextSampleMillis < 8000 {
		points, err := steady.nextMotionSamplesLocked()
		if err != nil {
			t.Fatal(err)
		}
		reference = append(reference, points...)
	}
	limit := busiestSecond(reference) + 1
	for _, offset := range []int64{0, 433, 1217, 2500} {
		engine := sparseReviewEngine(t, layeredSpeedFixture("full", 25), true)
		for engine.nextSampleMillis < 5000+offset {
			if _, err := engine.nextMotionSamplesLocked(); err != nil {
				t.Fatal(err)
			}
		}
		anchor := engine.nextSampleMillis
		previous, history := engine.editPathLocked(anchor - 500)
		next := previous.Retarget("edit", short, settings, anchor, time.Unix(0, 0))
		engine.installEditLocked(previous, history, &next, anchor, anchor-500)
		join := engine.transition
		if join == nil {
			t.Fatal("the edit needs a join for this check")
		}
		var points []MotionSample
		for engine.nextSampleMillis < anchor+8000 {
			chunk, err := engine.nextMotionSamplesLocked()
			if err != nil {
				t.Fatal(offset, err)
			}
			points = append(points, chunk...)
		}
		settled := next.knotTimesBetween(join.endMillis, join.endMillis+next.PeriodMillis+1)[0]
		var after []MotionSample
		byTime := map[int64]MotionSample{}
		for _, point := range points {
			byTime[point.TimeMillis] = point
			if point.TimeMillis >= settled {
				after = append(after, point)
			}
		}
		if got := busiestSecond(after); got > limit {
			t.Fatalf("offset %d: %d points in one second after the join; the steady fit needs at most %d", offset, got, limit)
		}
		for _, at := range next.knotTimesBetween(settled, points[len(points)-1].TimeMillis) {
			point, ok := byTime[at]
			if !ok || math.Abs(point.PositionPercent-next.SampleAt(at).PositionPercent) > .5 {
				t.Fatal("the sparse fit moved or omitted an authored turn", offset, at)
			}
		}
		for i := 1; i < len(points); i++ {
			left, right := points[i-1], points[i]
			step := math.Abs(math.Round(right.PositionPercent) - math.Round(left.PositionPercent))
			if right.TimeMillis <= left.TimeMillis || step*1000/float64(right.TimeMillis-left.TimeMillis) > referenceTravelRateForSpeed(100, settings.HandyModel)+1e-9 {
				t.Fatal("encoded timing or velocity left its bound", offset, left, right)
			}
		}
	}
}

// A lookahead window's final probe is not a command. Two milliseconds after a
// real reversal it can round to the next whole percent, which no velocity
// limit allows. The fit must end at the reversal instead of stopping playback.
func TestArtificialFinalProbeLeavesItsLegToTheNextWindow(t *testing.T) {
	samples := []MotionSample{
		{TimeMillis: 0, PositionPercent: 60},
		{TimeMillis: 1000, PositionPercent: 12.4},
		{TimeMillis: 1002, PositionPercent: 12.6},
	}
	probes := append([]MotionSample(nil), samples...)
	mandatory := map[int64]struct{}{0: {}, 1000: {}}
	budget := samplingTolerance{position: wireApproximationTolerance}
	if _, err := fitQuantizedMotionTiming(samples, probes, mandatory, 1, 360, budget, 1); err == nil || !strings.Contains(err.Error(), "velocity limit") {
		t.Fatal("a fixed-length window must still reach its final probe", err)
	}
	fitted, err := fitQuantizedMotionTimingThrough(samples, probes, mandatory, 1, 360, budget, 1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if last := fitted[len(fitted)-1]; len(fitted) != 2 || last.TimeMillis != 1000 {
		t.Fatal("the window did not end at the reversal", fitted)
	}
	// A reversal before the required tail cannot end the window early.
	if _, err := fitQuantizedMotionTimingThrough(samples, probes, mandatory, 1, 360, budget, 1, 1001); err == nil {
		t.Fatal("the window ended before its required tail")
	}
}

// The default score at full pace on an Original Handy over Bluetooth stopped
// itself after 204 seconds for this reason in every release through 1.1.0.
func TestOriginalBluetoothFullPacePlaysPastARoundedFinalProbe(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	spec := DefaultFlowSpec()
	spec.SpeedPercent = 100
	target, err := FlowTarget(spec, settings)
	if err != nil {
		t.Fatal(err)
	}
	engine := &Engine{plan: NewMotionPlan("full-pace", target, settings, 0, 0, time.Unix(0, 0)), settings: settings,
		chunkSize: defaultChunkSize, sampleInterval: defaultSampleInterval, preservePlanKnots: true,
		positionResolutionPercent: 1, maximumChunkPoints: maximumAdaptiveChunkPoints}
	caps := (&transport.HandyBluetoothTransport{}).MotionSamplingCapabilities()
	engine.preferSparseGeneratedMotion = caps.PreferSparseGeneratedMotion
	engine.positionResolutionPercent = caps.PositionResolutionPercent
	engine.maximumChunkPoints = caps.MaximumPointsPerAppend
	limit := referenceTravelRateForSpeed(100, settings.HandyModel)
	var last *MotionSample
	for engine.nextSampleMillis < 206000 {
		points, err := engine.nextMotionSamplesLocked()
		if err != nil {
			t.Fatal(engine.nextSampleMillis, err)
		}
		for i := range points {
			if last != nil {
				step := math.Abs(math.Round(points[i].PositionPercent) - math.Round(last.PositionPercent))
				if points[i].TimeMillis <= last.TimeMillis || step*1000/float64(points[i].TimeMillis-last.TimeMillis) > limit+1e-9 {
					t.Fatal("a sent segment exceeds the velocity limit", *last, points[i])
				}
			}
			last = &points[i]
		}
	}
}

// A drift seed at full pace on a Handy 2 Standard stopped after 2.2 seconds:
// clamping an optional point against the window's unsent final probe failed
// the fidelity check.
func TestHandy2FullPaceDriftPlaysPastAnUnsentFidelityCheck(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	settings.HandyModel = config.HandyModel2Standard
	spec := DefaultFlowSpec()
	spec.SpeedPercent, spec.LoopCycles, spec.Seed, spec.VariationMode = 100, 16, 731, "drift"
	target, err := FlowTarget(spec, settings)
	if err != nil {
		t.Fatal(err)
	}
	engine := &Engine{plan: NewMotionPlan("drift", target, settings, 0, 0, time.Unix(0, 0)), settings: settings,
		chunkSize: defaultChunkSize, sampleInterval: defaultSampleInterval, preservePlanKnots: true}
	caps := (&transport.CloudRESTTransport{}).MotionSamplingCapabilities()
	engine.preferSparseGeneratedMotion = caps.PreferSparseGeneratedMotion
	engine.positionResolutionPercent = caps.PositionResolutionPercent
	engine.maximumChunkPoints = caps.MaximumPointsPerAppend
	for engine.nextSampleMillis < 6000 {
		if _, err := engine.nextMotionSamplesLocked(); err != nil {
			t.Fatal(engine.nextSampleMillis, err)
		}
	}
}

// A leg may be left for the next window only after a mandatory point.
// Ending anywhere else could move the natural cutoff.
func TestUnsentFinalLegStartsAtAMandatoryPoint(t *testing.T) {
	samples := []MotionSample{{TimeMillis: 0}, {TimeMillis: 1000}, {TimeMillis: 1002}}
	if !unsentFinalLeg(samples, 1, 2, map[int64]struct{}{1000: {}}, 1000) {
		t.Fatal("the leg after a mandatory point was fitted")
	}
	if unsentFinalLeg(samples, 1, 2, map[int64]struct{}{}, 1000) {
		t.Fatal("the window could end at an optional point")
	}
	if unsentFinalLeg(samples, 1, 2, map[int64]struct{}{1000: {}, 1002: {}}, 1000) {
		t.Fatal("a mandatory final point was dropped")
	}
}

package motion

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func sparseReviewEngine(t testing.TB, spec FlowSpec, enabled bool) *Engine {
	t.Helper()
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	target, err := FlowTarget(spec, settings)
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{plan: NewMotionPlan("sparse-review", target, settings, 0, 0, time.Unix(0, 0)), settings: settings,
		preservePlanKnots: true, preferSparseGeneratedMotion: enabled, positionResolutionPercent: 1,
		sampleInterval: defaultSampleInterval, chunkSize: defaultChunkSize, maximumChunkPoints: 100}
}

func BenchmarkSparseGeneratedFrame(b *testing.B) {
	for _, enabled := range []bool{false, true} {
		b.Run(fmt.Sprintf("sparse=%t", enabled), func(b *testing.B) {
			spec := DefaultFlowSpec()
			spec.MinPercent, spec.MaxPercent, spec.SpeedPercent = 0, 100, 58
			spec.RangeFloorPercent, spec.RangeCeilingPercent, spec.PaceVariationPercent = 28, 100, 0
			spec.Phrase = &FlowPhrase{Strokes: []PhraseStroke{
				{BottomPercent: 72, TopPercent: 100, Count: 2, RatePercent: 25},
				{BottomPercent: 0, TopPercent: 100, Count: 1, RatePercent: 25},
			}}
			engine := sparseReviewEngine(b, spec, enabled)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				engine.nextSampleMillis, engine.lastSample = 0, nil
				if _, err := engine.nextMotionSamplesLocked(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func sparseReviewSamples(t *testing.T, engine *Engine) []MotionSample {
	t.Helper()
	var result []MotionSample
	for engine.nextSampleMillis < min(int64(20000), engine.plan.PeriodMillis+1000) {
		points, err := engine.nextMotionSamplesLocked()
		if err != nil {
			t.Fatal(err)
		}
		result = append(result, points...)
	}
	return result
}

func TestSparseGeneratedSamplingPreservesTurnsClockAndBoundedPath(t *testing.T) {
	for _, speed := range []int{10, 58, 80} {
		for _, width := range []int{10, 28, 100} {
			for _, rate := range []int{12, 25, 100} {
				t.Run(fmt.Sprintf("speed%d-width%d-rate%d", speed, width, rate), func(t *testing.T) {
					spec := DefaultFlowSpec()
					spec.MinPercent, spec.MaxPercent, spec.SpeedPercent = 0, 100, speed
					spec.RangeFloorPercent, spec.RangeCeilingPercent, spec.PaceVariationPercent = width, 100, 0
					spec.Phrase = &FlowPhrase{Strokes: []PhraseStroke{
						{BottomPercent: 100 - width, TopPercent: 100, Count: 2, RatePercent: rate},
						{BottomPercent: 0, TopPercent: 100, Count: 1, RatePercent: rate},
					}}
					engine := sparseReviewEngine(t, spec, true)
					before := engine.plan
					points := sparseReviewSamples(t, engine)
					if !reflect.DeepEqual(before, engine.plan) {
						t.Fatal("sampling changed the planned geometry or clock")
					}
					checkSparseWireBounds(t, engine, before, points)
					if width == 28 && rate == 25 && speed == 58 {
						precise := sparseReviewSamples(t, sparseReviewEngine(t, spec, false))
						if len(points)*2 >= len(precise) {
							t.Fatal("accepted compound case did not retain the substantial point reduction", len(points), len(precise))
						}
					}
				})
			}
		}
	}
}

func TestSparsePreferenceLeavesUnacceptedPathsUnchanged(t *testing.T) {
	for _, mode := range []string{"accepted", "off", "immediate", "media", "transition", "handy2"} {
		t.Run(mode, func(t *testing.T) {
			spec := DefaultFlowSpec()
			engine := sparseReviewEngine(t, spec, true)
			switch mode {
			case "off":
				engine.preferSparseGeneratedMotion = false
			case "immediate":
				engine.minimumPointIntervalMillis = 110
			case "media":
				engine.plan.Target.Media = &MediaTimelineDefinition{}
			case "transition":
				engine.transition = newPlanTransition(engine.plan, nil, 0)
			case "handy2":
				engine.settings.HandyModel = config.HandyModel2Pro
			}
			times, mandatory, inTransition := motionProbeTimes(engine.plan, engine.transition, true, 0, 700, 25, 100)
			reference := make([]MotionSample, len(times))
			for i, at := range times {
				reference[i] = sampleMotionPath(engine.plan, engine.transition, at)
			}
			spans := engine.positionToleranceSpans(reference, mandatory, inTransition)
			sparse := slices.ContainsFunc(spans.tolerances, func(v float64) bool { return v != wireApproximationTolerance })
			if sparse != (mode == "accepted") {
				t.Fatal("changed an unaccepted fitting path", spans.tolerances)
			}
		})
	}
}

// One short stroke used to give every broad stroke in the loop its own small
// allowance, which made them as dense as the output that felt like stutter.
func TestShortStrokeDoesNotDensifyBroadStrokes(t *testing.T) {
	spec := DefaultFlowSpec()
	spec.MinPercent, spec.MaxPercent, spec.SpeedPercent = 0, 100, 40
	spec.RangeFloorPercent, spec.PaceVariationPercent = 100, 0
	spec.Phrase = &FlowPhrase{Strokes: []PhraseStroke{{BottomPercent: 0, TopPercent: 100, Count: 3, RatePercent: 100}}}
	perBroadStroke := func(spec FlowSpec) (float64, float64) {
		engine := sparseReviewEngine(t, spec, true)
		plan := engine.plan
		points := sparseReviewSamples(t, engine)
		checkSparseWireBounds(t, engine, plan, points)
		turns := plan.knotTimesBetween(0, points[len(points)-1].TimeMillis)
		var broad, sent, short, shortSent float64
		for i := 1; i < len(turns); i++ {
			count := 0.0
			for _, point := range points {
				if point.TimeMillis > turns[i-1] && point.TimeMillis <= turns[i] {
					count++
				}
			}
			if plan.strokeSpanAt((turns[i-1]+turns[i])/2) > 90 {
				broad, sent = broad+1, sent+count
			} else {
				short, shortSent = short+1, shortSent+count
			}
		}
		if short == 0 {
			short = 1
		}
		return sent / broad, shortSent / short
	}
	alone, _ := perBroadStroke(spec)
	spec.Phrase.Strokes = append(spec.Phrase.Strokes, PhraseStroke{BottomPercent: 88, TopPercent: 100, Count: 1, RatePercent: 100})
	spec.RangeFloorPercent = 12
	mixed, tip := perBroadStroke(spec)
	if mixed > alone*1.1 {
		t.Fatalf("a short stroke raised broad strokes from %.1f to %.1f points each", alone, mixed)
	}
	if tip < 2 {
		t.Fatalf("the short stroke lost its shape at %.1f points", tip)
	}
}

func TestSparsePreferenceIsImportedFromTransport(t *testing.T) {
	owner := &startupResolutionTransport{startupStateTransport: &startupStateTransport{Fake: transport.NewFake()}, capabilities: (&transport.CloudRESTTransport{}).MotionSamplingCapabilities()}
	engine, err := NewEngine(EngineOptions{Transport: owner})
	if err != nil {
		t.Fatal(err)
	}
	if !engine.preferSparseGeneratedMotion {
		t.Fatal("Cloud fitting preference did not reach the shared engine")
	}
}

func TestSparsePreferenceDoesNotAlterProtectedOutputFrames(t *testing.T) {
	for _, mode := range []string{"immediate", "transition", "handy2"} {
		t.Run(mode, func(t *testing.T) {
			var outputs [2][]MotionSample
			protectedThrough := int64(math.MaxInt64)
			for i, enabled := range []bool{false, true} {
				engine := sparseReviewEngine(t, DefaultFlowSpec(), enabled)
				switch mode {
				case "immediate":
					engine.minimumPointIntervalMillis, engine.preferredPointIntervalMillis = 50, 110
				case "transition":
					engine.nextSampleMillis = 1000
					engine.transition = newPlanTransition(engine.plan, nil, 1000)
					// The blend through its pinned end stays precise. The
					// ordinary strokes after it may use the sparse allowance.
					protectedThrough = engine.transition.endMillis
				case "handy2":
					engine.settings.HandyModel = config.HandyModel2Pro
				}
				var err error
				outputs[i], err = engine.nextMotionSamplesLocked()
				if err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(framesThrough(outputs[0], protectedThrough), framesThrough(outputs[1], protectedThrough)) {
				t.Fatal("preference altered a protected output frame")
			}
		})
	}
}

// Joins and crossfades between different plans keep the precise fit, with
// and without a sent tail, wherever the handoff falls. Chatter removal used
// to treat a span's end as a reversal and could drop a real turn there.
func TestSparsePreferenceKeepsJoinsBetweenDifferentPlansPrecise(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	from, err := FlowTarget(layeredSpeedFixture("full", 40), settings)
	if err != nil {
		t.Fatal(err)
	}
	to, err := FlowTarget(layeredSpeedFixture("short", 25), settings)
	if err != nil {
		t.Fatal(err)
	}
	previous := NewMotionPlan("previous", from, settings, 0, 0, time.Unix(0, 0))
	compared := 0
	for handoff := int64(2000); handoff < 6000; handoff += 29 {
		for _, kind := range []string{"crossfade", "join", "crossfade without tail"} {
			var outputs [2][]MotionSample
			var protectedFrom, protectedThrough int64
			for i, enabled := range []bool{false, true} {
				next := previous.Retarget("next", to, settings, handoff, time.Unix(0, 0))
				transition := newPlanTransition(previous, nil, handoff)
				if kind == "join" {
					transition = layeredTurnTransition(previous, nil, &next, handoff)
				}
				if transition == nil {
					break
				}
				engine := sparseReviewEngine(t, DefaultFlowSpec(), enabled)
				engine.plan, engine.transition, engine.nextSampleMillis = next, transition, handoff
				if kind != "crossfade without tail" {
					tail := previous.SampleAt(handoff - 1)
					engine.lastSample = &tail
				}
				outputs[i], err = engine.nextMotionSamplesLocked()
				if err != nil {
					t.Fatal(kind, handoff, err)
				}
				protectedFrom, protectedThrough = transition.startMillis, transition.endMillis
				if transition.stroke != nil {
					protectedFrom = transition.strokeStartMillis
				}
			}
			if outputs[1] == nil {
				continue
			}
			inside := func(samples []MotionSample) []MotionSample {
				var result []MotionSample
				for _, sample := range samples {
					if sample.TimeMillis >= protectedFrom && sample.TimeMillis <= protectedThrough {
						result = append(result, sample)
					}
				}
				return result
			}
			if !reflect.DeepEqual(inside(outputs[0]), inside(outputs[1])) {
				t.Fatalf("%s at %dms: the sparse preference altered the precise join", kind, handoff)
			}
			compared++
		}
	}
	if compared < 100 {
		t.Fatal("too few joins compared", compared)
	}
}

func checkSparseWireBounds(t *testing.T, engine *Engine, before MotionPlan, points []MotionSample) {
	t.Helper()
	byTime := make(map[int64]MotionSample, len(points))
	for _, point := range points {
		byTime[point.TimeMillis] = point
		if point.PositionPercent < 0 || point.PositionPercent > 100 || point.PlanID != before.ID {
			t.Fatal("point lost bounds or plan identity", point)
		}
	}
	for _, at := range before.knotTimesBetween(0, points[len(points)-1].TimeMillis) {
		point, ok := byTime[at]
		if !ok || math.Abs(point.PositionPercent-before.SampleAt(at).PositionPercent) > .5 {
			t.Fatal("sampling moved or omitted an authored turn", at)
		}
	}
	for i := 1; i < len(points); i++ {
		left, right := points[i-1], points[i]
		from, to := math.Round(left.PositionPercent), math.Round(right.PositionPercent)
		duration := right.TimeMillis - left.TimeMillis
		if duration <= 0 || math.Abs(to-from)*1000/float64(duration) > referenceTravelRateForSpeed(100, engine.settings.HandyModel)+1e-9 {
			t.Fatal("encoded timing or velocity left its bound", left, right)
		}
		// Every turn is a sent point, so one stroke owns this whole segment.
		limit := sparseStrokeTolerance(before.strokeSpanAt(left.TimeMillis+duration/2)) + .5
		for at := left.TimeMillis; at <= right.TimeMillis; at++ {
			encoded := from + (to-from)*float64(at-left.TimeMillis)/float64(duration)
			if math.Abs(encoded-before.SampleAt(at).PositionPercent) > limit+1e-9 {
				t.Fatal("encoded path exceeds the selected approximation budget", at, limit)
			}
		}
	}
}

package motion

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

func breathFixture(speed, variation int, centered bool) FlowSpec {
	spec := DefaultFlowSpec()
	spec.MinPercent, spec.MaxPercent, spec.SpeedPercent = 0, 100, speed
	spec.RangeFloorPercent, spec.RangeCeilingPercent = 100, 100
	spec.VariationMode, spec.MemoryCycles, spec.Seed = "drift", 10, 7919
	spec.PaceVariationPercent, spec.PaceCentered = variation, centered
	return spec
}

func strokeSpeeds(plan MotionPlan) (slowest, fastest float64) {
	knots := plan.curve.authoredKnots
	scale := float64(plan.PeriodMillis) / float64(plan.curve.duration)
	slowest = math.Inf(1)
	for i := 1; i < len(knots); i++ {
		rate := math.Abs(knots[i].PositionPercent-knots[i-1].PositionPercent) * 1000 / (float64(knots[i].TimeMillis-knots[i-1].TimeMillis) * scale)
		slowest, fastest = math.Min(slowest, rate), math.Max(fastest, rate)
	}
	return slowest, fastest
}

// Texture used to be paid for in average travel, so v1.1.0 cut the default to
// a swing of a few percent. Centered variation keeps the swing and the pace.
func TestCenteredVariationKeepsTheAverageAndTheSavedMaximum(t *testing.T) {
	for _, model := range []string{config.HandyModelOriginal, config.HandyModel2Standard, config.HandyModel2Pro} {
		for _, maximum := range []int{100, 48, 45} {
			settings := config.DefaultSettings().Motion
			settings.HandyModel, settings.SpeedMinPercent, settings.SpeedMaxPercent = model, 1, maximum
			plan := func(spec FlowSpec) MotionPlan {
				target, err := FlowTarget(spec, settings)
				if err != nil {
					t.Fatal(err)
				}
				return NewMotionPlan("breath", target, settings, 0, 0, time.Unix(0, 0))
			}
			below, centered := plan(breathFixture(45, 14, false)), plan(breathFixture(45, 14, true))
			slow, fast := strokeSpeeds(centered)
			if limit := referenceTravelRateForSpeed(maximum, model); fast > limit*1.001 {
				t.Errorf("%s at maximum %d: a stroke reached %.1f, above the saved %.1f", model, maximum, fast, limit)
			}
			if centered.Perceptual.Pace.EffectivePercent > 45.01 || centered.Perceptual.Pace.EffectivePercent < below.Perceptual.Pace.EffectivePercent+2 {
				t.Errorf("%s at maximum %d: average %.1f, eased-only average %.1f", model, maximum, centered.Perceptual.Pace.EffectivePercent, below.Perceptual.Pace.EffectivePercent)
			}
			if maximum == 100 && fast/slow < 1.07 {
				t.Errorf("%s: strokes vary by only %.1f%%", model, 100*(fast/slow-1))
			}
		}
	}
}

func TestOlderScoresReplayTheirOriginalVariation(t *testing.T) {
	spec := breathFixture(45, 12, false)
	limited, open := config.DefaultSettings().Motion, config.DefaultSettings().Motion
	limited.SpeedMinPercent, limited.SpeedMaxPercent = 1, 50
	open.SpeedMinPercent, open.SpeedMaxPercent = 1, 100
	a, err := FlowTarget(spec, limited)
	if err != nil {
		t.Fatal(err)
	}
	b, err := FlowTarget(spec, open)
	if err != nil {
		t.Fatal(err)
	}
	if a.prepared.id != b.prepared.id || !reflect.DeepEqual(a.prepared.curve, b.prepared.curve) || a.prepared.paceLimit != 0 {
		t.Fatal("a saved maximum changed an older score")
	}
	_, fast := strokeSpeeds(NewMotionPlan("older", b, open, 0, 0, time.Unix(0, 0)))
	if fast > referenceTravelRateForSpeed(45, open.HandyModel)*1.001 {
		t.Fatal("an older score rose above its own setting")
	}
}

func TestLoweringTheMaximumRefitsCenteredVariation(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	target, err := FlowTarget(breathFixture(45, 14, true), settings)
	if err != nil {
		t.Fatal(err)
	}
	previous := NewMotionPlan("before", target, settings, 0, 0, time.Unix(0, 0))
	settings.SpeedMaxPercent = 45
	next := previous.Retarget("after", previous.Target, settings, 5000, time.Unix(0, 0))
	if err := next.compilationError(); err != nil {
		t.Fatal(err)
	}
	if _, fast := strokeSpeeds(next); fast > referenceTravelRateForSpeed(45, settings.HandyModel)*1.001 {
		t.Fatal("playback kept strokes above the lowered maximum")
	}
	// The limit bounds a compile. It must not leak into the score itself.
	if !reflect.DeepEqual(*next.Target.Flow, breathFixture(45, 14, true)) {
		t.Fatalf("the saved maximum changed the score: %+v", *next.Target.Flow)
	}
}

package motion

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

// Two short tip flicks at their physical limit used to stretch the whole
// motif by 1.85, including base strokes and connectors with room to spare.
func TestDirectionalRegionSlowsOnlyTheConstrainedStrokes(t *testing.T) {
	model := config.HandyModelOriginal
	s := regionalPhraseFixture(100, false)
	s.DirectionalPace = &DirectionalPace{30, 100}
	s.Phrase.Regions[0].RatePercent = 35
	legs, requested := phraseLegs(s, model)
	curve, err := compilePhraseCurve(s, model)
	if err != nil {
		t.Fatal(err)
	}
	fitted := fittedLegMillis(t, legs, curve)
	assertStrokeContrast(t, legs, requested, fitted, false)
	constrained := 0
	for i, leg := range legs {
		low, high := math.Min(leg.from, leg.to), math.Max(leg.from, leg.to)
		if low >= 70 {
			if fitted[i] > requested[i] {
				constrained++
			}
			continue
		}
		if fitted[i] != requested[i] {
			t.Fatalf("stroke %g..%g took %d ms for a feasible %d ms request", low, high, fitted[i], requested[i])
		}
	}
	if constrained == 0 {
		t.Fatal("fixture did not constrain the tip flicks")
	}
}

// Raising the setting must raise travel for every mix of lengths and rates.
// A common clock held several of these at one pace from 40 to 74.
func TestMixedDirectionalStrokesRespondToSetting(t *testing.T) {
	limits := config.DefaultSettings().Motion
	limits.SpeedMinPercent, limits.SpeedMaxPercent = 1, 100
	motifs := map[string][]PhraseStroke{
		"shared top":    {{72, 100, 2, 100}, {0, 100, 1, 100}},
		"shared bottom": {{0, 28, 2, 100}, {0, 100, 1, 100}},
		"own rates":     {{72, 100, 2, 100}, {0, 100, 1, 85}},
		"moving ends":   {{70, 100, 2, 100}, {20, 60, 2, 100}, {0, 100, 1, 100}},
	}
	for _, model := range []string{config.HandyModelOriginal, config.HandyModel2Standard, config.HandyModel2Pro} {
		limits.HandyModel = model
		for name, strokes := range motifs {
			for _, upFast := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/%t", model, name, upFast), func(t *testing.T) {
					previous := 0.0
					for _, speed := range []int{30, 40, 50, 60, 74} {
						spec := layeredSpeedFixture("compound", speed)
						spec.DirectionalPace = &DirectionalPace{80, 100}
						if upFast {
							spec.DirectionalPace = &DirectionalPace{100, 80}
						}
						spec.Phrase = &FlowPhrase{Strokes: slices.Clone(strokes)}
						plan := directionalPhrasePlan(t, spec, limits)
						assertDirectionPlan(t, plan, model, upFast)
						legs, requested := phraseLegs(spec, model)
						assertStrokeContrast(t, legs, requested, fittedLegMillis(t, legs, plan.curve), upFast)
						fit := plan.Perceptual.Pace.EffectivePercent
						if fit <= previous+1 {
							t.Errorf("speed %d gave pace %.2f after %.2f", speed, fit, previous)
						}
						previous = fit
					}
				})
			}
		}
	}
}

func TestDirectionalPhraseKeepsContrastUnderPaceWaves(t *testing.T) {
	limits := config.DefaultSettings().Motion
	limits.SpeedMinPercent, limits.SpeedMaxPercent = 1, 100
	for _, speed := range []int{40, 60, 85} {
		spec := layeredSpeedFixture("compound", speed)
		spec.VariationMode, spec.PaceVariationPercent = "drift", 4
		spec.Layers = []FlowLayer{{Axis: "pace", Shape: "wave", PeriodCycles: 6, AmountPercent: 32, LowRatePercent: 74}}
		spec.DirectionalPace = &DirectionalPace{65, 100}
		plan := directionalPhrasePlan(t, spec, limits)
		assertDirectionPlan(t, plan, limits.HandyModel, false)
		legs, requested := phraseLegs(spec, limits.HandyModel)
		assertStrokeContrast(t, legs, requested, fittedLegMillis(t, legs, plan.curve), false)
	}
}

// Rounder turns reached symmetric motion in v1.1.0 but not motion with a
// directional accent, where unequal neighbors need them most.
func TestDirectionalTurnsAreRoundedWithoutChangingContrast(t *testing.T) {
	model := config.HandyModelOriginal
	for _, kind := range []string{"field", "phrase"} {
		for _, speed := range []int{25, 45, 60} {
			spec := layeredSpeedFixture("compound", speed)
			spec.DirectionalPace = &DirectionalPace{66, 100}
			legs, requested := phraseLegs(spec, model)
			if kind == "field" {
				spec = DefaultFlowSpec()
				spec.SpeedPercent, spec.DirectionalPace, spec.VariationMode = speed, &DirectionalPace{66, 100}, "drift"
				spec.RangeFloorPercent = 40
				legs, requested = flowLegs(spec, model)
			}
			plain := slices.Clone(legs)
			for i := range plain {
				plain[i].contrast = 0
			}
			budget := topSpeedBudget(speed, model)
			durations := slices.Clone(requested)
			original, err := fitLegCurves(plain, durations, budget)
			if err != nil {
				t.Fatal(err)
			}
			rounded := roundFittedTurns(plain, durations, budget, original)
			before, after := turnJerkJump(original), turnJerkJump(rounded)
			if after > .85*before {
				t.Errorf("%s at %d: turn jerk %.3g after %.3g, want a clear reduction at the same clock", kind, speed, after, before)
			}
			fitted := slices.Clone(requested)
			fit := fitDirectionalFieldCurves
			if kind == "phrase" {
				fit = fitDirectionalPhraseCurves
			}
			curves, err := fit(legs, fitted, budget, false)
			if err != nil {
				t.Fatal(err)
			}
			assertStrokeContrast(t, legs, requested, fitted, false)
			for i, c := range curves {
				if legTimeScale(c, budget.forLeg(legs[i])) > 1.000001 {
					t.Fatal("a rounded turn exceeded the shared envelope")
				}
				next := curves[(i+1)%len(curves)]
				if math.Abs(c.accelerationFloat(float64(c.duration))-next.accelerationFloat(0)) > 1e-8 {
					t.Fatal("a rounded turn lost acceleration continuity")
				}
			}
		}
	}
}

func TestSoftenedTurnsKeepTheirProfileUnderDirectionalPace(t *testing.T) {
	spec := layeredSpeedFixture("full", 45)
	spec.DirectionalPace, spec.TurnSoftnessPercent = &DirectionalPace{66, 100}, 40
	if spec.directionContrast() != 0 {
		t.Fatal("an explicitly soft turn joined the directional turn correction")
	}
}

func directionalPhrasePlan(t *testing.T, spec FlowSpec, limits config.MotionSettings) MotionPlan {
	t.Helper()
	spec.MinPercent, spec.MaxPercent = 100, 0
	for _, stroke := range spec.Phrase.Strokes {
		spec.MinPercent, spec.MaxPercent = min(spec.MinPercent, stroke.BottomPercent), max(spec.MaxPercent, stroke.TopPercent)
	}
	target, err := FlowTarget(spec, limits)
	if err != nil {
		t.Fatal(err)
	}
	return NewMotionPlan("directional", target, limits, 0, 0, time.Unix(0, 0))
}

func fittedLegMillis(t *testing.T, legs []gestureLeg, curve Curve) []int64 {
	t.Helper()
	knots := curve.authoredKnots
	if len(knots) != len(legs)+1 {
		t.Fatalf("changed stroke count: %d turns for %d strokes", len(knots), len(legs))
	}
	fitted := make([]int64, len(legs))
	for i, leg := range legs {
		if math.Abs(leg.to-knots[i+1].PositionPercent) > 1e-6 {
			t.Fatalf("turn %d moved", i)
		}
		fitted[i] = knots[i+1].TimeMillis - knots[i].TimeMillis
	}
	return fitted
}

// A stroke never plays faster than its request, and the slow way through it
// takes at least the same relative slowdown as the fast way.
func assertStrokeContrast(t *testing.T, legs []gestureLeg, requested, fitted []int64, upFast bool) {
	t.Helper()
	scale := func(i int) float64 { return float64(fitted[i]) / float64(requested[i]) }
	for i, leg := range legs {
		if fitted[i] < requested[i] {
			t.Fatalf("stroke %d played in %d ms, faster than its %d ms request", i, fitted[i], requested[i])
		}
		if (leg.to > leg.from) != upFast {
			continue
		}
		for _, j := range []int{(i + len(legs) - 1) % len(legs), (i + 1) % len(legs)} {
			if sameStrokeShare(leg, legs[j]) == 1 && scale(j) < scale(i)*.99 {
				t.Fatalf("stroke %d lost its directional contrast (%.3f beside %.3f)", i, scale(j), scale(i))
			}
		}
	}
}

func turnJerkJump(curves []Curve) float64 {
	sum := 0.0
	for i, c := range curves {
		next := curves[(i+1)%len(curves)]
		d := c.quintics[len(c.quintics)-1].jerk(1) - next.quintics[0].jerk(0)
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(curves)))
}

package motion

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

func TestRoundedTurnsKeepTheClockAndReduceJerkJumps(t *testing.T) {
	spec := DefaultFlowSpec()
	spec.Seed, spec.SpeedPercent, spec.LoopCycles, spec.VariationMode = 731, 27, 16, "drift"
	model := config.HandyModelOriginal
	budget := topSpeedBudget(spec.SpeedPercent, model)
	legs, times := flowLegs(spec, model)
	fit := func(fitter layeredCurveFitter) Curve {
		curves, err := fitter(legs, slices.Clone(times), budget)
		if err != nil {
			t.Fatal(err)
		}
		c, err := assembleLegCurve(legs, curves, "review")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	jumps := func(c Curve) float64 {
		var sum float64
		for i, q := range c.quintics {
			next := c.quintics[(i+1)%len(c.quintics)]
			if math.Abs(q.velocity(1)) > 1e-8 {
				continue
			}
			d := q.jerk(1) - next.jerk(0)
			sum += d * d
		}
		return math.Sqrt(sum)
	}
	before, after := fit(fitLegCurves), fit(fitRoundedLegs)
	if !slices.Equal(after.authoredKnots, before.authoredKnots) || after.duration != before.duration {
		t.Fatal("rounding moved a turn or changed the period")
	}
	if jumps(after) >= .5*jumps(before) || after.maximumJerkPerMillis3() > before.maximumJerkPerMillis3() {
		t.Fatal("rounded turns failed to reduce reversal jerk at equal pace")
	}
	legs[0].softness = .5
	if !slices.Equal(fit(fitLegCurves).accelerations, fit(fitRoundedLegs).accelerations) {
		t.Fatal("explicitly soft turns must keep their authored profile")
	}
}

func strokeReviewTarget(t *testing.T, settings config.MotionSettings, spec FlowSpec) MotionTarget {
	t.Helper()
	target, err := FlowTarget(spec, settings)
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func TestCreativeEditsJoinWithoutCancellationsOrSpeedBursts(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	for _, profile := range []string{config.HandyModelOriginal, config.HandyModel2Standard, config.HandyModel2Pro} {
		settings.HandyModel = profile
		for _, speed := range []int{12, 42, 75} {
			wide := fullSpeedGesture()
			wide.SpeedPercent, wide.LoopCycles = speed, 16
			narrow := DefaultFlowSpec()
			narrow.SpeedPercent, narrow.LoopCycles, narrow.Seed, narrow.VariationMode = speed, 16, 731, "drift"
			g := DefaultGestureSpec()
			g.FocusPercent, g.FocusWidthPercent, g.FocusRoamPercent, g.FocusMixPercent = 100, 18, 0, 100
			narrow.Gesture = &g
			varied := narrow
			other := DefaultGestureSpec()
			varied.Gesture = &other
			tempo := varied
			tempo.SpeedPercent = map[int]int{12: 40, 42: 63, 75: 28}[speed]
			for i, pair := range [][2]FlowSpec{{wide, narrow}, {narrow, wide}, {varied, tempo}} {
				old := NewMotionPlan("before", strokeReviewTarget(t, settings, pair[0]), settings, 0, 0, time.Time{})
				target := strokeReviewTarget(t, settings, pair[1])
				for _, phase := range []float64{.015, .17, .43, .93} {
					t.Run(fmt.Sprintf("%s/%d/%d/%.3f", profile, speed, i, phase), func(t *testing.T) {
						at := int64(float64(old.PeriodMillis) * phase)
						next := old.Retarget("next", target, settings, at, time.Time{})
						engine := Engine{plan: old}
						engine.installEditLocked(old, nil, &next, at, at-1)
						b := engine.transition
						if b == nil || b.stroke == nil {
							t.Fatal("representable edit used an oscillator blend")
						}
						q := *b.stroke
						peak := max(old.Perceptual.CommandedPeakVelocityPerSecond, next.Perceptual.CommandedPeakVelocityPerSecond)
						if !singleCrestJoin(q, q.position(1)-q.position(0)) || q.maximumVelocity()*1000 > peak+1e-6 {
							t.Fatal("splice brakes twice or surges past both plans")
						}
						assertLayeredSplice(t, old, next, b, settings)
					})
				}
			}
		}
	}
}

// Start from a real sampled tail. Starting a fresh sampler exactly at the edit
// misses both the 1 ms artificial anchor and the immediate command floor.
func TestGeneratedEditRespectsCommittedTailAndCommandSpacing(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.HandyModel = config.HandyModel2Pro
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	spec := layeredTransferFixture()
	spec.SpeedPercent, spec.LoopCycles = 42, 16
	tip := DefaultFlowSpec()
	tip.SpeedPercent, tip.LoopCycles, tip.Seed, tip.VariationMode = 42, 16, 731, "drift"
	tip.MinPercent, tip.MaxPercent, tip.RangeFloorPercent, tip.RangeCeilingPercent, tip.AnchorPercent = 0, 100, 15, 26, 100
	for _, floor := range []int64{0, 50, 110} {
		for _, cut := range []int64{1, 5000} {
			t.Run(fmt.Sprintf("%d/%d", floor, cut), func(t *testing.T) {
				old := NewMotionPlan("before", strokeReviewTarget(t, settings, spec), settings, 0, 0, time.Time{})
				old.fitStrokeInterval(floor)
				e := Engine{plan: old, settings: settings, preservePlanKnots: true, maximumChunkPoints: 100,
					minimumPointIntervalMillis: floor, preferredPointIntervalMillis: floor,
					chunkSize: defaultChunkSize, sampleInterval: defaultSampleInterval}
				if floor == 0 {
					e.positionResolutionPercent, e.preferSparseGeneratedMotion = 1, true
				}
				if floor == 110 {
					e.preferredPointIntervalMillis = 180
				}
				var last *MotionSample
				advance := func(to int64) {
					for e.nextSampleMillis < to {
						pts, err := e.nextMotionSamplesLocked()
						if err != nil {
							t.Fatal(err)
						}
						for _, p := range pts {
							if last != nil && p.TimeMillis-last.TimeMillis < max(floor, 1) {
								t.Fatal("command interval violated")
							}
							if last != nil && floor == 0 && math.Round(p.PositionPercent) == math.Round(last.PositionPercent) {
								t.Fatal("pinned an unnecessary plateau")
							}
							last = &p
						}
					}
				}
				advance(cut)
				at := e.nextSampleMillis
				next := old.Retarget("after", strokeReviewTarget(t, settings, tip), settings, at, time.Time{})
				e.installEditLocked(old, nil, &next, at, at-500)
				if e.transition == nil || e.transition.stroke == nil {
					t.Fatal("missed bounded transfer")
				}
				advance(e.transition.endMillis + 1200)
			})
		}
	}
}

func TestOnlySupportedImmediateOwnersStretchTightGeneratedTurns(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.HandyModel = config.HandyModel2Pro
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	spec := layeredTransferFixture()
	spec.SpeedPercent, spec.LoopCycles = 75, 16
	spec.Layers = append(spec.Layers, FlowLayer{Axis: "range", AmountPercent: 70, PeriodCycles: 5, Shape: "drift"})
	p := NewMotionPlan("tight", strokeReviewTarget(t, settings, spec), settings, 0, 0, time.Time{})
	before := p
	for _, ms := range []int64{0, 50, 200} {
		p.fitStrokeInterval(ms)
		if p.PeriodMillis != before.PeriodMillis {
			t.Fatalf("retimed for %d ms", ms)
		}
	}
	p.fitStrokeInterval(110)
	gap := reversalGap(p.curve.authoredKnots, p.curve.duration, true)
	if p.PeriodMillis <= before.PeriodMillis || gap*p.PeriodMillis < 110*p.curve.duration ||
		p.Perceptual.CommandedMeanTravelPerSecond >= before.Perceptual.CommandedMeanTravelPerSecond ||
		!slices.Contains(p.Perceptual.Pace.Limiters, paceLimiterReversalSpacing) {
		t.Fatal("tight turns must retain their rhythm at an honestly reported feasible pace")
	}
}

func TestDirectionalPaceEditIncreasesCommandedTravelWithoutMovingTurns(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	s := DefaultFlowSpec()
	s.MinPercent, s.MaxPercent, s.RangeFloorPercent, s.Seed = 5, 100, 10, 731
	g := DefaultGestureSpec()
	g.FocusPercent, g.FocusWidthPercent, g.FocusMixPercent, g.FocusRoamPercent = 100, 18, 100, 0
	g.ContrastPercent = 50
	s.Gesture = &g
	for _, model := range []string{config.HandyModelOriginal, config.HandyModel2Standard, config.HandyModel2Pro} {
		settings.HandyModel = model
		for _, side := range []string{"tip", "base"} {
			g.FasterDirection = side
			var previous MotionPlan
			for _, speed := range []int{36, 43} {
				s.SpeedPercent = speed
				p := NewMotionPlan("compare", strokeReviewTarget(t, settings, s), settings, 0, 0, time.Time{})
				pace := p.Perceptual.Pace
				if pace.RequestedPercent != speed || !pace.Limited || pace.EffectivePercent > float64(speed) || pace.EffectivePercent <= previous.Perceptual.Pace.EffectivePercent+.2 {
					t.Fatalf("%s %s %d lost its pace increase or hid the limit: %+v", model, side, speed, pace)
				}
				if previous.PeriodMillis > 0 {
					for i, k := range p.curve.authoredKnots {
						if previous.curve.authoredKnots[i].PositionPercent != k.PositionPercent {
							t.Fatal("changed reach to achieve pace")
						}
					}
				}
				previous = p
			}
		}
	}
}

func TestShortStrokesRetainTheFasterDirectionAfterFitting(t *testing.T) {
	s := DefaultFlowSpec()
	s.LoopCycles, s.RangeFloorPercent, s.SpeedPercent = 6, 10, 75
	g := DefaultGestureSpec()
	g.FocusWidthPercent, g.FocusMixPercent, g.FocusRoamPercent = 10, 100, 0
	s.Gesture = &g
	for _, direction := range []string{"tip", "base"} {
		g.FasterDirection = direction
		for _, contrast := range []int{1, 10, 50, 80} {
			g.ContrastPercent = contrast
			for _, variation := range []int{0, 50} {
				g.VariationPercent = variation
				for _, inertia := range []int{0, 25, 60, 90} {
					g.InertiaPercent = inertia
					c, err := compileGestureCurve(s, config.HandyModelOriginal)
					if err != nil {
						t.Fatal(err)
					}
					var toward, away int64
					for i, k := range c.authoredKnots[1:] {
						prev := c.authoredKnots[i]
						if (k.PositionPercent > prev.PositionPercent) == (direction == "tip") {
							toward += k.TimeMillis - prev.TimeMillis
						} else {
							away += k.TimeMillis - prev.TimeMillis
						}
					}
					if toward >= away {
						t.Fatalf("fitted %s contrast %d inertia %d variation %d lost the faster side (%d vs %d)", direction, contrast, inertia, variation, toward, away)
					}
				}
			}
		}
	}
}

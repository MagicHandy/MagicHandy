package motion

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

func mixedGestureFixture(seed uint32, mix int) FlowSpec {
	return FlowSpec{MinPercent: 0, MaxPercent: 100, SpeedPercent: 43, RangeFloorPercent: 10, MemoryCycles: 8, PaceVariationPercent: 10, Seed: seed,
		Gesture: &GestureSpec{FocusPercent: 0, FocusWidthPercent: 40, FocusMixPercent: mix, FasterDirection: "tip", ContrastPercent: 50,
			InertiaPercent: 25, ReboundCount: 3, ReboundDecayPercent: 70, VariationPercent: 50}}
}

// A live mixed request was valid, but the longest stroke reached only 80.72.
// Check the compiled turns, after flurry, landing, timing and shared fitting.
func TestMixedGestureFulfillsBothWidthsOnTheCompiledPath(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	for _, seed := range []uint32{3441561361, 1, 841, 731} {
		for _, tip := range []int{0, 100} {
			for _, cycles := range []int{4, 16, 64} {
				spec := mixedGestureFixture(seed, 50)
				spec.LoopCycles = cycles
				spec.Gesture.FocusPercent = tip
				target, err := FlowTarget(spec, settings)
				if err != nil {
					t.Fatal(err)
				}
				plan := NewMotionPlan("mix", target, settings, 0, 0, time.Time{})
				if err := plan.compilationError(); err != nil {
					t.Fatal(err)
				}
				wide, narrow := 0., 100.
				knots := plan.curve.authoredKnots
				for i := 0; i < len(knots)-1; i += 2 {
					lo, hi := knots[i].PositionPercent, knots[i+1].PositionPercent
					if (tip == 0 && math.Abs(lo) > 1e-7) || (tip == 100 && math.Abs(hi-100) > 1e-7) {
						t.Fatalf("seed %d lost its held end at %.3f..%.3f", seed, lo, hi)
					}
					wide, narrow = max(wide, hi-lo), min(narrow, hi-lo)
				}
				if wide < 100-1e-7 || narrow > 40+1e-7 || len(knots) != 2*cycles+1 {
					t.Fatalf("seed %d cycles %d: widest %.3f narrowest %.3f", seed, cycles, wide, narrow)
				}
			}
		}
	}
}

func TestMixedReachKeepsPureAndAlreadyCoveredBands(t *testing.T) {
	bands := []gestureBand{{low: 0, high: 100}, {low: 13, high: 70}, {low: 10, high: 46}}
	original := slices.Clone(bands)
	for _, mix := range []int{0, 50, 100} {
		spec := mixedGestureFixture(731, mix)
		fitMixedReach(spec, bands)
		if !slices.Equal(bands, original) {
			t.Fatal("changed existing coverage")
		}
		if mix != 50 {
			fitMixedReach(spec, bands[1:])
			if !slices.Equal(bands, original) {
				t.Fatal("added a reach extreme to an unmixed score")
			}
		}
	}
}

func TestMixedGestureKeepsARealTurnBetweenBands(t *testing.T) {
	for _, mix := range []int{20, 40, 50, 60, 80} {
		for seed := uint32(1); seed <= 120; seed++ {
			s := mixedGestureFixture(seed*2654435761, mix)
			s.LoopCycles = []int{4, 16, 64}[seed%3]
			s.Gesture.FocusWidthPercent = []int{10, 24, 40, 85}[seed%4]
			s.Gesture.FocusRoamPercent, s.Gesture.VariationPercent = 100*int(seed%2), 100
			s.MinPercent, s.MaxPercent = 3, 93
			bands := gestureBands(s)
			for i, b := range bands {
				next := bands[(i+1)%len(bands)]
				if b.low < 3 || b.high > 93 || b.high-b.low < 10-1e-7 || b.high <= next.low {
					t.Fatalf("seed %d mix %d invalid band %+v -> %+v", seed, mix, b, next)
				}
			}
		}
	}
}

func TestMixedReachLeavesRoamingAndPredominantlyLocalScoresAlone(t *testing.T) {
	// The seed already includes a local stroke. No forced wide excursion
	// on a score dominated by local work, or while the focus roams.
	for _, tc := range []struct{ mix, roam int }{{65, 0}, {80, 0}, {50, 100}} {
		s := mixedGestureFixture(123, tc.mix)
		s.Gesture.FocusRoamPercent = tc.roam
		initial := []gestureBand{{low: 0, high: 36}, {low: 0, high: 64}, {low: 0, high: 57}}
		result := slices.Clone(initial)
		fitMixedReach(s, result)
		if !slices.Equal(result, initial) {
			t.Fatalf("mix %d roam %d forced a full sweep", tc.mix, tc.roam)
		}
	}
}

func TestFractionalMixedTurnAtCommittedTailIsSentOnce(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.HandyModel = config.HandyModel2Standard
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	s := mixedGestureFixture(731, 50)
	s.LoopCycles, s.SpeedPercent = 16, 12
	s.Gesture.FocusPercent, s.Gesture.FasterDirection = 100, "base"
	target := strokeReviewTarget(t, settings, s)
	plan := NewMotionPlan("rounded", target, settings, 0, 0, time.Time{})
	plan.fitStrokeInterval(110)
	e := Engine{settings: settings, plan: plan, preservePlanKnots: true, chunkSize: defaultChunkSize, sampleInterval: defaultSampleInterval, maximumChunkPoints: 100,
		minimumPointIntervalMillis: 110, preferredPointIntervalMillis: 180, positionResolutionPercent: 1, resolutionAfterStrokeWindow: true}
	last := int64(-110)
	found := false
	for e.nextSampleMillis < 12000 {
		pts, err := e.nextMotionSamplesLocked()
		if err != nil {
			t.Fatal(err)
		}
		for _, pt := range pts {
			if pt.TimeMillis-last < 110 {
				t.Fatal("command interval violated")
			}
			// The rounded turn at 9003 ms ended an append. A probe at
			// 9004 ms differed by less than a millionth of a point.
			if pt.TimeMillis == 9003 {
				found = true
			}
			last = pt.TimeMillis
		}
	}
	if !found {
		t.Fatal("lost the actual turn")
	}
	probes := []MotionSample{plan.SampleAt(9003), plan.SampleAt(9004), plan.SampleAt(9005)}
	if !e.reprobesRoundedTurn(probes, nil) || e.reprobesRoundedTurn(probes, map[int64]struct{}{9004: {}}) {
		t.Fatal("failed to distinguish a duplicate probe from a required knot")
	}
	probes[0].PlanID = "other"
	if e.reprobesRoundedTurn(probes, nil) {
		t.Fatal("discarded the first turn of an edit")
	}
}

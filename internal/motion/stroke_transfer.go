package motion

import (
	"math"
	"sort"
)

// A long relocation into a short oscillation may be impossible to join at
// either reversal. Near the speed crest acceleration is small on both
// strokes. A bounded monotone connection can then carry the inherited
// velocity through the relocation without a false stop or catch-up burst.
func transferBetweenStrokes(old MotionPlan, next *MotionPlan, start int64, index int, budget legBudget) *planTransition {
	knots := old.curve.authoredKnots
	clock := old.PhaseAt(start) * float64(old.curve.duration)
	slot := sort.Search(len(knots), func(i int) bool { return float64(knots[i].TimeMillis) > clock }) - 1
	if slot < 0 || slot >= len(knots)-1 {
		return nil
	}
	factor := float64(old.PeriodMillis) / float64(old.curve.duration)
	// Try the current stroke and up to one further cycle. Keep playing the
	// original path up to a successful splice. Stop never waits for this time.
	for j := 0; j <= 2; j++ {
		seg := (slot + j) % (len(knots) - 1)
		crest := strokeCrestClock(old, seg)
		if slot+j >= len(knots)-1 {
			crest += float64(old.curve.duration)
		}
		// Dispatch timestamps are whole milliseconds. Test either side of the
		// acceleration zero to keep the incoming and outgoing directions aligned.
		for _, adjust := range []int64{0, 1, -1, 2} {
			at := start + int64(math.Floor((crest-clock)*factor)) + adjust
			if at < start || at > start+1500 {
				continue
			}
			if b := joinStrokeCrests(old, next, start, at, index, budget); b != nil {
				return b
			}
		}
	}
	// A plateau or a strongly biased stroke may have no usable crest.
	for offset := int64(25); offset <= 500; offset += 25 {
		if b := joinContinuousTurnWithin(old, next, start, start+offset, index, budget); b != nil {
			return b
		}
	}
	return nil
}

// Find an acceleration zero within a stroke. This is a candidate only.
// The same analytic velocity, acceleration, jerk and shape checks apply.
func strokeCrestClock(plan MotionPlan, i int) float64 {
	knots := plan.curve.authoredKnots
	lo, hi := float64(knots[i].TimeMillis), float64(knots[i+1].TimeMillis)
	for range 24 {
		mid := (lo + hi) * .5
		if (knots[i+1].PositionPercent-knots[i].PositionPercent)*plan.curve.accelerationFloat(mid) > 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

func joinStrokeCrests(old MotionPlan, next *MotionPlan, start, at int64, index int, budget legBudget) *planTransition {
	from := old.SampleAt(at).PositionPercent
	v, a := layeredPlanDerivatives(old, at)
	dest := next.curve.authoredKnots
	count := len(dest) - 1
	budget.velocity = min(budget.velocity, max(old.Perceptual.CommandedPeakVelocityPerSecond, next.Perceptual.CommandedPeakVelocityPerSecond))
	scale := float64(next.curve.duration) / float64(next.PeriodMillis)
	for _, offset := range nearbyStrokeOffsets {
		k := (index + offset%count + count) % count
		delta := dest[k+1].PositionPercent - dest[k].PositionPercent
		if delta*v <= 0 {
			continue
		}
		when := strokeCrestClock(*next, k)
		x := next.focus.apply(next.curve.sampleFloat(when))
		if (x-from)*v <= 0 {
			continue
		}
		vel := next.curve.velocityFloat(when) * scale * next.focus.gain()
		acc := next.curve.accelerationFloat(when) * scale * scale * next.focus.gain()
		if vel*v <= 0 {
			continue
		}
		preferred := int64(math.Round(2 * (x - from) / (v + vel)))
		if b := fitLayeredSpliceState(old, next, start, at, from, x, v, a, vel, acc, preferred, when/float64(next.curve.duration), budget); b != nil {
			return b
		}
	}
	return nil
}

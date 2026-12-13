package motion

import "math"

// fitRoundedLegs first resolves timing under the original limits. Then, at
// those exact times, improve the joint fit of ordinary motion. Explicit soft
// turns, rests, velocity-limited cruise ramps and authored rhythms have
// their own shape or timing requirements.
func fitRoundedLegs(legs []gestureLeg, durations []int64, budget legBudget) ([]Curve, error) {
	original, err := fitLegCurves(legs, durations, budget)
	if err != nil {
		return nil, err
	}
	for _, leg := range legs {
		if leg.cruise > 0 || leg.softness > 0 || leg.rest > 0 {
			return original, nil
		}
	}
	turns := gestureTurnAccelerations(legs, durations)
	changed := false
	for i, leg := range legs {
		prev := (i + len(legs) - 1) % len(legs)
		adjusted := balancedTurn(legs[prev], leg, float64(durations[prev]), float64(durations[i]), turns[i])
		if math.Abs(adjusted-turns[i]) > 1e-10 {
			turns[i] = adjusted
			changed = true
		}
	}
	if !changed {
		return original, nil
	}
	return refitRoundedLegs(legs, durations, budget, turns, original), nil
}

// The endpoint correction's contribution to jerk is proportional to
// acceleration error divided by leg time. Weight the two desired turn
// accelerations accordingly. Limit the correction on the longer or shorter-
// distance side to avoid braking twice inside a stroke. A normalized
// acceleration of six is that of a cubic smoothstep at a resting endpoint.
func balancedTurn(before, after gestureLeg, t0, t1, original float64) float64 {
	_, _, a := strokeProgress(before, 1)
	_, _, b := strokeProgress(after, 0)
	x := math.Abs(before.to-before.from) / (t0 * t0)
	y := math.Abs(after.to-after.from) / (t1 * t1)
	desired := (math.Abs(a)*x*t1 + math.Abs(b)*y*t0) / (t0 + t1)
	return math.Copysign(max(math.Abs(original), min(6*min(x, y), desired)), original)
}

// Both neighbors must agree on a turn. Keep the entire previous fit if a
// replacement is infeasible. This pass never changes the clock, stroke
// count, endpoint positions, or width of an authored stroke.
func refitRoundedLegs(legs []gestureLeg, durations []int64, budget legBudget, turns []float64, original []Curve) []Curve {
	candidate := make([]Curve, len(legs))
	for i, leg := range legs {
		c := gestureTurnCurve(leg, durations[i], turns[i], turns[(i+1)%len(legs)])
		if legTimeScale(c, budget.forLeg(leg)) > 1 {
			return original
		}
		for _, seg := range c.quintics {
			if !singleCrestJoin(seg, leg.to-leg.from) {
				return original
			}
		}
		candidate[i] = c
	}
	return candidate
}

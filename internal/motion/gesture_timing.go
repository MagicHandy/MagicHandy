package motion

import (
	"errors"
	"math"
)

// legBudget is the kinematic envelope a stroke sequence is fitted inside:
// peak velocity in percent per second, acceleration and jerk.
// cruiseRampFloor is the shortest cruise ramp share a stroke may try (ADR
// 0064); zero keeps the ordinary ramps. widenedLegMillis, when set, keeps an
// envelope wider than the runtime one from turning a stroke faster than that.
type legBudget struct {
	velocity, acceleration, jerk float64
	cruiseRampFloor              float64
	widenedLegMillis             float64
}

// Adjacent strokes share one acceleration at their reversal. Fit that joint
// curve, not isolated rest-to-rest legs, under the unchanged runtime envelope.
func fitGestureCurves(spec FlowSpec, legs []gestureLeg, handyModel string) ([]Curve, error) {
	durations := make([]int64, len(legs))
	rate := referenceTravelRateForSpeed(spec.SpeedPercent, handyModel)
	budget := topSpeedBudget(spec.SpeedPercent, handyModel)
	for i, leg := range legs {
		if leg.rest > 0 {
			durations[i] = int64(math.Ceil(leg.rest * 1000))
			continue
		}
		floor := legTimeScale(gestureLegCurve(leg, 1000), budget)
		if spec.Gesture.FasterDirection != "even" && (leg.to > leg.from) != (spec.Gesture.FasterDirection == "tip") {
			floor = directionalReturnFloor(leg, rate, floor, spec.Gesture.ContrastPercent)
		}
		seconds := math.Max(math.Abs(leg.to-leg.from)/rate*leg.weight, floor)
		durations[i] = int64(math.Ceil(seconds * 1000 * 1.002))
	}
	curves, err := fitRoundedLegs(legs, durations, budget)
	if err == nil && preserveGestureDirection(*spec.Gesture, legs, durations) {
		curves, err = fitRoundedLegs(legs, durations, budget)
	}
	if err != nil {
		return nil, errors.New("creative v2 joint timing did not converge inside motion limits")
	}
	return curves, nil
}

// The two directions travel equal distances over a loop. After fitting,
// short strokes can spend longer on the intended fast side when an inertial
// turn is expensive. Restore a minimum directional difference by stretching
// only the return. Keep relative timing within each side and recheck all
// bounds at the new shared turns.
func preserveGestureDirection(g GestureSpec, legs []gestureLeg, durations []int64) bool {
	if g.FasterDirection == "even" || g.ContrastPercent == 0 {
		return false
	}
	var fast, slow int64
	towardTip := g.FasterDirection == "tip"
	for i, leg := range legs {
		if (leg.to > leg.from) == towardTip {
			fast += durations[i]
		} else {
			slow += durations[i]
		}
	}
	minimum := float64(fast) * (1 + float64(g.ContrastPercent)/300)
	if slow == 0 || float64(slow) >= minimum {
		return false
	}
	// Round the cumulative time for a varying phrase so a one-millisecond
	// deficit does not add a millisecond on every return. Identical strokes
	// must remain identical when variation is off.
	var elapsed, fitted int64
	for i, leg := range legs {
		if (leg.to > leg.from) == towardTip {
			continue
		}
		if g.VariationPercent == 0 {
			durations[i] = int64(math.Ceil(float64(durations[i]) * minimum / float64(slow)))
			continue
		}
		elapsed += durations[i]
		end := int64(math.Ceil(float64(elapsed) * minimum / float64(slow)))
		durations[i], fitted = end-fitted, end
	}
	return true
}

// The requested clock already includes the directional accent. When the
// faster leg hits its physical floor, applying that entire ratio a second
// time to the return can freeze both clocks across many speed settings.
// Blend toward a smaller minimum contrast only under that pressure. Strong
// accents retain more of the ratio, with the full ratio at maximum contrast.
// The requested return time and every physical bound still apply.
func directionalReturnFloor(leg gestureLeg, rate, floor float64, strength int) float64 {
	contrast := .65 * leg.contrast
	fastTime := math.Abs(leg.to-leg.from) / rate * leg.weight * (1 - contrast) / (1 + contrast)
	retain := math.Pow(float64(strength)/80, 3)
	contrast *= retain + (1-retain)*min(1, fastTime/floor)
	return floor * (1 + contrast) / (1 - contrast)
}

// fitLegCurves lengthens any stroke whose joint curve exceeds the budget, then
// refits its neighbors' shared turns, until every stroke fits.
func fitLegCurves(legs []gestureLeg, durations []int64, budget legBudget) ([]Curve, error) {
	curves := make([]Curve, len(legs))
	for range 16 {
		turns := gestureTurnAccelerations(legs, durations)
		changed := false
		for i, leg := range legs {
			curves[i] = fitGestureTurn(curves[i], leg, durations[i], turns[i], turns[(i+1)%len(legs)])
			if scale := legTimeScale(curves[i], budget.forLeg(leg)); scale > 1 {
				durations[i] = int64(math.Ceil(float64(durations[i]) * scale * 1.002))
				changed = true
			}
		}
		if !changed {
			return curves, nil
		}
	}
	return nil, errors.New("joint stroke timing did not converge inside motion limits")
}

func legTimeScale(curve Curve, budget legBudget) float64 {
	scale := legEnvelopeScale(curve, budget)
	if budget.widenedLegMillis > 0 && float64(curve.duration)*scale < budget.widenedLegMillis {
		// A widened top-speed envelope (ADR 0064) may not turn a stroke faster
		// than immediate transports can command. A stroke the runtime envelope
		// already turns faster keeps that timing.
		base := budget
		base.acceleration, base.jerk = runtimeMaxAccelerationPercentPerSecond2, runtimeMaxJerkPercentPerSecond3
		scale = math.Max(scale, math.Min(legEnvelopeScale(curve, base), budget.widenedLegMillis/float64(curve.duration)))
	}
	return scale
}

func legEnvelopeScale(curve Curve, budget legBudget) float64 {
	floor := math.Max(float64(runtimeMinimumReversalGapMillis)/float64(curve.duration), curve.maximumVelocityPerMillis()*1000/budget.velocity)
	floor = math.Max(floor, math.Sqrt(curve.maximumAccelerationPerMillis2()*1e6/budget.acceleration))
	return math.Max(floor, math.Cbrt(curve.maximumJerkPerMillis3()*1e9/budget.jerk))
}

func gestureTurnAccelerations(legs []gestureLeg, durations []int64) []float64 {
	turns := make([]float64, len(legs))
	for i, leg := range legs {
		previous := (i + len(legs) - 1) % len(legs)
		_, _, before := strokeProgress(legs[previous], 1)
		_, _, after := strokeProgress(leg, 0)
		a := before * (legs[previous].to - legs[previous].from) / float64(durations[previous]*durations[previous])
		b := after * (leg.to - leg.from) / float64(durations[i]*durations[i])
		turns[i] = math.Copysign(math.Min(math.Abs(a), math.Abs(b)), b)
		if leg.contrast > 0 && leg.cruise == 0 && legs[previous].cruise == 0 {
			// Share part of the turn correction during the timing solve.
			// A full correction here can stretch the return and erase the
			// gain. The final fit can use the rest at the settled clock.
			balanced := balancedTurn(legs[previous], leg, float64(durations[previous]), float64(durations[i]), turns[i])
			turns[i] = (turns[i] + balanced) / 2
		}
	}
	return turns
}

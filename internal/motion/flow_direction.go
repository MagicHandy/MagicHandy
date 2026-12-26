package motion

import (
	"errors"
	"math"
	"slices"
)

// DirectionalPace scales travel toward the tip (up) and base (down), before
// the shared joint fitter. It never changes endpoints or turnaround shaping.
// Nil retains the historical symmetric clock; explicit rates are 1..100.
type DirectionalPace struct {
	UpRatePercent   int `json:"up_rate_percent"`
	DownRatePercent int `json:"down_rate_percent"`
}

func (s FlowSpec) validateDirectionalPace() error {
	if s.DirectionalPace == nil {
		return nil
	}
	p := s.DirectionalPace
	if p.UpRatePercent < 1 || p.UpRatePercent > 100 || p.DownRatePercent < 1 || p.DownRatePercent > 100 {
		return errors.New("directional_pace requires up_rate_percent and down_rate_percent within 1..100")
	}
	if !s.IsLayered() {
		return errors.New("directional_pace is supported by Layered field and phrase motion only")
	}
	return nil
}

func (s FlowSpec) directionRate(from, to float64) float64 {
	if s.DirectionalPace == nil {
		return 1
	}
	if to > from {
		return float64(s.DirectionalPace.UpRatePercent) / 100
	}
	return float64(s.DirectionalPace.DownRatePercent) / 100
}

func (s FlowSpec) hasDirectionalContrast() bool {
	return s.DirectionalPace != nil && s.DirectionalPace.UpRatePercent != s.DirectionalPace.DownRatePercent
}

// directionContrast is how much slower the slow direction is, 0 when equal.
// It lets the joint fitter share a turn between a fast and a slow stroke.
// Explicitly softened turns keep their authored profile.
func (s FlowSpec) directionContrast() float64 {
	if !s.hasDirectionalContrast() || s.TurnSoftnessPercent > 0 {
		return 0
	}
	up, down := float64(s.DirectionalPace.UpRatePercent), float64(s.DirectionalPace.DownRatePercent)
	return 1 - math.Min(up, down)/math.Max(up, down)
}

// Preserve explicit relative timing around the entire loop, including region
// connectors and the seam. This is the fallback when a local directional fit
// does not converge. Symmetric motion never uses it.
func fitLayeredRhythmCurves(legs []gestureLeg, durations []int64, budget legBudget) ([]Curve, error) {
	curves := make([]Curve, len(legs))
	for range 16 {
		// Evaluate the common clock directly. Fitting individual legs first
		// changes their shared turns and can overestimate the scale this
		// uniformly stretched curve actually needs.
		turns := gestureTurnAccelerations(legs, durations)
		factor := 1.0
		for i, leg := range legs {
			curves[i] = gestureTurnCurve(leg, durations[i], turns[i], turns[(i+1)%len(legs)])
			factor = math.Max(factor, legTimeScale(curves[i], budget.forLeg(leg)))
		}
		if factor <= 1 {
			return roundFittedTurns(legs, durations, budget, curves), nil
		}
		for i := range durations {
			durations[i] = int64(math.Ceil(float64(durations[i]) * factor * 1.002))
		}
	}
	return nil, errors.New("directional timing did not converge inside the shared motion envelope")
}

// directionCoupling is the share of a fast stroke's extra time that an
// adjacent slow stroke must also take, 0..1.
type directionCoupling func(fast, slow gestureLeg) float64

// A field has no counted motif whose entire clock must stretch together.
// Preserve its authored directional contrast locally at every reversal:
// when a fast-direction leg needs extra time, its two slow neighbors receive
// at least that same relative slowdown. Slow legs need not delay distant fast
// legs. This keeps a single tight reversal from throttling all 64 cycles.
// The ordinary joint fitter still owns bounds and acceleration continuity.
func fitDirectionalFieldCurves(legs []gestureLeg, durations []int64, budget legBudget, upFast bool) ([]Curve, error) {
	return fitDirectionalFieldPasses(legs, durations, budget, upFast, 16)
}

func fitDirectionalFieldPasses(legs []gestureLeg, durations []int64, budget legBudget, upFast bool, passes int) ([]Curve, error) {
	return fitDirectionalPasses(legs, durations, budget, upFast, passes, func(_, _ gestureLeg) float64 { return 1 })
}

// Counted strokes and regions name their own lengths and rates. A directional
// rate compares the two ways through one stroke, so only strokes of similar
// length share a slowdown. A short stroke at its physical limit then keeps its
// own contrast without slowing a long sweep, a connector or another group
// below the rate requested for it. Group rates stay relative to the selected
// speed, exactly as they do for a symmetric phrase.
func fitDirectionalPhraseCurves(legs []gestureLeg, durations []int64, budget legBudget, upFast bool) ([]Curve, error) {
	return fitDirectionalPasses(legs, durations, budget, upFast, 16, sameStrokeShare)
}

// sameStrokeShare is 1 for equal lengths and falls to 0 when one is at least
// twice the other, without a step between related motifs.
func sameStrokeShare(a, b gestureLeg) float64 {
	x, y := math.Abs(a.to-a.from), math.Abs(b.to-b.from)
	return math.Max(0, 2*math.Min(x, y)/math.Max(x, y)-1)
}

func fitDirectionalPasses(legs []gestureLeg, durations []int64, budget legBudget, upFast bool, passes int, coupling directionCoupling) ([]Curve, error) {
	requested := slices.Clone(durations)
	for range passes {
		curves, err := fitLegCurves(legs, durations, budget)
		if err != nil {
			return nil, err
		}
		changed := false
		for i, leg := range legs {
			if (leg.to > leg.from) != upFast || durations[i] <= requested[i] {
				continue
			}
			for _, neighbor := range []int{(i + len(legs) - 1) % len(legs), (i + 1) % len(legs)} {
				if minimum := coupledDuration(requested[neighbor], requested[i], durations[i], coupling(leg, legs[neighbor])); durations[neighbor] < minimum {
					durations[neighbor], changed = minimum, true
				}
			}
		}
		if !changed {
			return roundFittedTurns(legs, durations, budget, curves), nil
		}
	}
	// A difficult local fit may still have a valid common clock. Preserve that
	// safe, slower alternative instead of rejecting the whole selected pattern.
	copy(durations, requested)
	return fitLayeredRhythmCurves(legs, durations, budget)
}

// coupledDuration is the least time a slow stroke may take beside a fast one
// that grew from requested to fitted. The integer ceiling preserves a fully
// coupled contrast without rounding adding a millisecond on each pass.
func coupledDuration(slow, requested, fitted int64, share float64) int64 {
	if share >= 1 {
		return (fitted*slow + requested - 1) / requested
	}
	return slow + int64(math.Ceil(float64(slow)*share*float64(fitted-requested)/float64(requested)-1e-9))
}

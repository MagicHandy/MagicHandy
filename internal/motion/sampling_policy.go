package motion

import (
	"math"
	"sort"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

// Original Handy Cloud auditions favored a sparse representation over extra
// velocity-fit points. The trajectory, clocks and mandatory reversals remain
// unchanged; only optional samples use a larger approximation budget. Keep the
// preference off untested device profiles, immediate owners, imported media and
// transitions. The budget belongs to the stroke being drawn: a small stroke
// must not inherit a full-device error allowance, and one small stroke must
// not make every broad stroke in the loop dense again.

// generatedPositionToleranceBetween keeps the precise fit for a joining
// stroke, a crossfade or any span that crosses a change of plan. Ordinary
// strokes before and after the join keep their own allowance, so an
// edit no longer densifies a whole lookahead window. MagicHandy Mobile 0.1.10
// made the same correction after the hesitation review of 3 December 2026.
// The window's continuous refinement and retiming must also apply.
func (e *Engine) generatedPositionToleranceBetween(start, end int64) float64 {
	plan, ordinary := ordinaryPlanBetween(e.plan, e.transition, start, end)
	if !ordinary || !e.sparseGeneratedPlan(e.plan) || !e.sparseGeneratedPlan(plan) {
		return wireApproximationTolerance
	}
	return sparseStrokeTolerance(plan.strokeSpanAt(start + (end-start)/2))
}

// toleranceSpans divides a window at mandatory times. Span k runs from
// bounds[k] to bounds[k+1] and shares those endpoints with its neighbours.
type toleranceSpans struct {
	bounds     []int64
	tolerances []float64
}

// positionToleranceSpans splits a window at mandatory points only where the
// position allowance changes.
func (e *Engine) positionToleranceSpans(reference []MotionSample, mandatory map[int64]struct{}, inTransition bool) toleranceSpans {
	last := len(reference) - 1
	if last < 1 || (!inTransition && !e.sparseGeneratedPlan(e.plan)) {
		return toleranceSpans{tolerances: []float64{wireApproximationTolerance}}
	}
	spans := toleranceSpans{bounds: []int64{reference[0].TimeMillis}}
	first, anchor, tolerance := 0, 0, wireApproximationTolerance
	for index := 1; index <= last; index++ {
		at := reference[index].TimeMillis
		if _, pinned := mandatory[at]; !pinned && index != last {
			continue
		}
		next := e.generatedPositionToleranceBetween(reference[anchor].TimeMillis, at)
		if anchor > first && next != tolerance {
			spans.bounds = append(spans.bounds, reference[anchor].TimeMillis)
			spans.tolerances = append(spans.tolerances, tolerance)
			first = anchor
		}
		anchor, tolerance = index, next
	}
	spans.bounds = append(spans.bounds, reference[last].TimeMillis)
	spans.tolerances = append(spans.tolerances, tolerance)
	return spans
}

// each applies fit to every span of samples and joins the results, keeping
// each shared endpoint once. fit must keep the first and last sample.
func (s toleranceSpans) each(samples []MotionSample, fit func([]MotionSample, float64) []MotionSample) []MotionSample {
	if len(s.tolerances) == 1 {
		return fit(samples, s.tolerances[0])
	}
	var result []MotionSample
	first := 0
	for index, tolerance := range s.tolerances {
		last := len(samples) - 1
		if index < len(s.tolerances)-1 {
			if boundary, ok := sampleAt(samples, first, s.bounds[index+1]); ok {
				last = boundary
			} else {
				tolerance = s.minimumFrom(index)
			}
		}
		part := fit(samples[first:last+1], tolerance)
		if index > 0 && len(part) > 0 {
			part = part[1:]
		}
		result = append(result, part...)
		if last == len(samples)-1 {
			break
		}
		first = last
	}
	return result
}

// between returns the allowance for a segment. A segment that crosses a
// boundary, which mandatory points prevent, takes the most precise one.
func (s toleranceSpans) between(start, end int64) float64 {
	if len(s.tolerances) == 1 {
		return s.tolerances[0]
	}
	tolerance := math.Inf(1)
	for index, value := range s.tolerances {
		if s.bounds[index] < end && s.bounds[index+1] > start {
			tolerance = math.Min(tolerance, value)
		}
	}
	if math.IsInf(tolerance, 1) {
		return s.minimumFrom(0)
	}
	return tolerance
}

func (s toleranceSpans) minimumFrom(index int) float64 {
	tolerance := s.tolerances[index]
	for _, value := range s.tolerances[index:] {
		tolerance = math.Min(tolerance, value)
	}
	return tolerance
}

// sampleAt finds the sample at exactly this time, searching from index from.
func sampleAt(samples []MotionSample, from int, at int64) (int, bool) {
	for index := from; index < len(samples); index++ {
		if samples[index].TimeMillis == at {
			return index, true
		}
		if samples[index].TimeMillis > at {
			break
		}
	}
	return 0, false
}

// ordinaryPlanBetween returns the one plan that alone defines the path from
// start to end, if there is one.
func ordinaryPlanBetween(plan MotionPlan, transition *planTransition, start, end int64) (MotionPlan, bool) {
	for ; transition != nil; transition = transition.previousTransition {
		if start >= transition.endMillis {
			return plan, true
		}
		blend := transition.startMillis
		if transition.stroke != nil {
			blend = max(blend, transition.strokeStartMillis)
		}
		if end > blend {
			return MotionPlan{}, false
		}
		plan = transition.previousPlan
	}
	return plan, true
}

func (e *Engine) sparseGeneratedPlan(plan MotionPlan) bool {
	return e.preferSparseGeneratedMotion && e.preservePlanKnots && e.minimumPointIntervalMillis <= 0 &&
		e.positionResolutionPercent > 0 && plan.Target.Media == nil &&
		plan.Target.continuousCurve() && e.settings.HandyModel == config.HandyModelOriginal
}

// sparseStrokeTolerance is the accepted Cloud budget: at most three points
// and at most 12% of the stroke. An authored rest keeps the precise fit.
func sparseStrokeTolerance(span float64) float64 {
	return math.Max(wireApproximationTolerance, math.Min(3, span*.12))
}

// strokeSpanAt is the length of the authored stroke playing at this time.
func (p MotionPlan) strokeSpanAt(streamMillis int64) float64 {
	knots := p.curve.authoredKnots
	if len(knots) < 2 {
		return 0
	}
	clock := p.PhaseAt(streamMillis) * float64(p.curve.duration)
	index := sort.Search(len(knots)-2, func(i int) bool { return float64(knots[i+1].TimeMillis) > clock })
	return math.Abs(knots[index+1].PositionPercent - knots[index].PositionPercent)
}

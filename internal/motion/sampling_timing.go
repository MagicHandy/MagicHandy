package motion

import (
	"fmt"
	"math"
	"sort"
)

// fitSpacedMotionSamples retains true reversals and fits each intervening leg
// from the dense shared-path probes. The timing floor limits emitted commands,
// not the resolution at which we inspect the curve. Aliasing an unrepresentable
// reversal would change direction/rhythm, so reject it instead.
func fitSpacedMotionSamples(probes []MotionSample, floor int64) ([]MotionSample, map[int64]struct{}, error) {
	return fitSpacedMotionSamplesPreferred(probes, floor, floor)
}

// A wider preference reduces optional commands without turning a short but
// representable stroke into an error. Reversals and holds retain their exact
// times; only the hard floor can reject them. The transport still dispatches
// the resulting shared-engine points without another resampler.
func fitSpacedMotionSamplesPreferred(probes []MotionSample, floor, preferred int64) ([]MotionSample, map[int64]struct{}, error) {
	preferred = max(floor, preferred)
	anchors := motionSampleReversalAnchors(probes)
	// A lookahead window can end just after a turn. End at that turn rather
	// than forcing a short artificial tail; the next window will fit its leg.
	if len(anchors) > 2 && probes[anchors[len(anchors)-1]].TimeMillis-probes[anchors[len(anchors)-2]].TimeMillis < preferred {
		anchors = anchors[:len(anchors)-1]
	}
	mandatory := make(map[int64]struct{}, len(anchors))
	mandatory[probes[0].TimeMillis] = struct{}{}
	result := []MotionSample{probes[0]}
	var fit func(int, int)
	fit = func(left, right int) {
		worst, split := wireApproximationTolerance, -1
		for index := left + 1; index < right; index++ {
			if probes[index].TimeMillis-probes[left].TimeMillis < preferred || probes[right].TimeMillis-probes[index].TimeMillis < preferred {
				continue
			}
			if deviation := motionSampleError(probes[left], probes[right], probes[index]); deviation > worst {
				worst, split = deviation, index
			}
		}
		if split >= 0 {
			fit(left, split)
			fit(split, right)
			return
		}
		result = append(result, probes[right])
	}
	for index := 1; index < len(anchors); index++ {
		left, right := anchors[index-1], anchors[index]
		if probes[right].TimeMillis-probes[left].TimeMillis < floor {
			return nil, nil, fmt.Errorf("motion reversal at %dms after %dms is shorter than the transport's %dms command interval; slow the motion or use a buffered transport", probes[right].TimeMillis, probes[left].TimeMillis, floor)
		}
		fit(left, right)
		// The final probe is a window boundary, not necessarily a true knot.
		if right < len(probes)-1 {
			mandatory[probes[right].TimeMillis] = struct{}{}
		}
	}
	return result, mandatory, nil
}

// fitQuantizedMotionTiming aligns optional points with the time the plan
// reaches their encoded position. Rounding position while keeping its original
// time creates avoidable speed pulses, particularly beside a reversal. Fixed
// knots and the already submitted append tail keep their exact times.
// A final interval projection enforces the velocity ceiling after rounding.
func fitQuantizedMotionTiming(samples, probes []MotionSample, mandatory map[int64]struct{}, resolution, maximumVelocity float64, budget samplingTolerance, floor int64) ([]MotionSample, error) {
	return fitQuantizedMotionTimingThrough(samples, probes, mandatory, resolution, maximumVelocity, budget, floor, math.MaxInt64)
}

// fitQuantizedMotionTimingThrough also accepts the time a lookahead window
// must reach. The leg after the last fixed point at or beyond that time is
// never sent: the append is cut at or before that point, and the next window
// fits the leg again. Its final probe is artificial. Rounded just past a real
// reversal it can demand an impossible whole-percent step, and clamping
// against it can fail the fidelity check, so leave that leg unfitted rather
// than stopping playback. Every point that can be sent keeps both checks.
func fitQuantizedMotionTimingThrough(samples, probes []MotionSample, mandatory map[int64]struct{}, resolution, maximumVelocity float64, budget samplingTolerance, floor, requiredThrough int64) ([]MotionSample, error) {
	if len(samples) < 2 {
		return samples, nil
	}
	result := append([]MotionSample(nil), samples...)
	tolerance := budget.probeTolerance(probes, resolution)
	encoded := func(sample MotionSample) float64 {
		if resolution <= 0 {
			return sample.PositionPercent
		}
		return quantizedMotionPosition(sample.PositionPercent, resolution)
	}
	minimum := func(left, right MotionSample) int64 {
		return max(floor, int64(math.Ceil(math.Abs(encoded(right)-encoded(left))*1000/maximumVelocity-1e-9)))
	}
	for start := 0; start < len(result)-1; {
		end := start + 1
		for end < len(result)-1 {
			if _, fixed := mandatory[result[end].TimeMillis]; fixed {
				break
			}
			end++
		}
		if unsentFinalLeg(result, start, end, mandatory, requiredThrough) {
			result = result[:start+1]
			break
		}
		var err error
		if result, end, err = makeTimingRoom(result, start, end, minimum); err != nil {
			return nil, err
		}
		latest := make([]int64, end-start+1)
		originalTimes := make([]int64, end-start+1)
		for index := start; index <= end; index++ {
			originalTimes[index-start] = result[index].TimeMillis
		}
		alignCrossings := resolution > 0 && floor <= 1 && monotoneProbeInterval(probes, result[start].TimeMillis, result[end].TimeMillis)
		latest[end-start] = result[end].TimeMillis
		for index := end - 1; index > start; index-- {
			latest[index-start] = latest[index+1-start] - minimum(result[index], result[index+1])
		}
		for index := start + 1; index < end; index++ {
			at := result[index].TimeMillis
			if alignCrossings {
				at = boundedQuantizedCrossingTime(result, probes, index, start, end, resolution, tolerance, minimum)
			}
			result[index].TimeMillis = min(latest[index-start], max(result[index-1].TimeMillis+minimum(result[index-1], result[index]), at))
		}
		if alignCrossings {
			if err := verifyRetimedSamples(result[start:end+1], originalTimes, probes, resolution, budget); err != nil {
				return nil, err
			}
		}
		start = end
	}
	return result, nil
}

// makeTimingRoom removes optional samples between two fixed points until
// their whole-percent steps fit the time available. Integer millisecond
// rounding can consume the slack of a very fast straight leg. A reversal or
// hold is never removed.
func makeTimingRoom(result []MotionSample, start, end int, minimum func(MotionSample, MotionSample) int64) ([]MotionSample, int, error) {
	for {
		var needed int64
		for index := start + 1; index <= end; index++ {
			needed += minimum(result[index-1], result[index])
		}
		if needed <= result[end].TimeMillis-result[start].TimeMillis {
			return result, end, nil
		}
		if end-start == 1 {
			return nil, end, fmt.Errorf("quantized motion exceeds the transport timing or velocity limit between %dms and %dms; slow the motion", result[start].TimeMillis, result[end].TimeMillis)
		}
		remove, cost := start+1, math.Inf(1)
		for index := start + 1; index < end; index++ {
			if deviation := motionSampleError(result[index-1], result[index+1], result[index]); deviation < cost {
				remove, cost = index, deviation
			}
		}
		result = append(result[:remove], result[remove+1:]...)
		end--
	}
}

// unsentFinalLeg reports a final leg that starts at a mandatory point at or
// past the required tail and ends at an artificial probe. Ending the window
// at that mandatory point keeps the same natural cutoff.
func unsentFinalLeg(samples []MotionSample, start, end int, mandatory map[int64]struct{}, requiredThrough int64) bool {
	if end != len(samples)-1 || samples[start].TimeMillis < requiredThrough {
		return false
	}
	_, fixedStart := mandatory[samples[start].TimeMillis]
	_, fixedEnd := mandatory[samples[end].TimeMillis]
	return fixedStart && !fixedEnd
}

func verifyRetimedSamples(samples []MotionSample, originalTimes []int64, probes []MotionSample, resolution float64, budget samplingTolerance) error {
	for index := 1; index < len(samples); index++ {
		changed := samples[index-1].TimeMillis != originalTimes[index-1] || samples[index].TimeMillis != originalTimes[index]
		tolerance := quantizedIntervalTolerance(probes, samples[index-1].TimeMillis, samples[index].TimeMillis, resolution, budget)
		if changed && !wireSegmentFits(samples[index-1], samples[index], probes, resolution, tolerance) {
			return fmt.Errorf("quantized motion timing loses trajectory fidelity between %dms and %dms", samples[index-1].TimeMillis, samples[index].TimeMillis)
		}
	}
	return nil
}

// Reserve interpolation error for the probes bracketing this actual segment.
// A distant, sparse part of a transition must not consume the entire error
// budget of a densely inspected fast leg. The position budget and A*dt²/8
// bound are unchanged; only the interval used for that bound is corrected.
func quantizedIntervalTolerance(probes []MotionSample, start, end int64, resolution float64, budget samplingTolerance) float64 {
	first := sort.Search(len(probes), func(i int) bool { return probes[i].TimeMillis >= start })
	if first > 0 && (first == len(probes) || probes[first].TimeMillis > start) {
		first--
	}
	last := sort.Search(len(probes), func(i int) bool { return probes[i].TimeMillis >= end })
	return budget.probeTolerance(probes[first:min(last+1, len(probes))], resolution)
}

// Crossing alignment is only meaningful within one direction of travel. A
// transition or a missing knot must not let a point migrate to another stroke.
func monotoneProbeInterval(probes []MotionSample, start, end int64) bool {
	first := sort.Search(len(probes), func(i int) bool { return probes[i].TimeMillis >= start })
	direction := 0
	for index := first + 1; index < len(probes) && probes[index].TimeMillis <= end; index++ {
		next := curveDirection(probes[index].PositionPercent - probes[index-1].PositionPercent)
		if next != 0 {
			if direction != 0 && next != direction {
				return false
			}
			direction = next
		}
	}
	return true
}

func boundedQuantizedCrossingTime(samples, probes []MotionSample, index, start, end int, resolution, tolerance float64, minimum func(MotionSample, MotionSample) int64) int64 {
	original := samples[index].TimeMillis
	position := quantizedMotionPosition(samples[index].PositionPercent, resolution)
	candidate := quantizedCrossingTime(probes, samples[index], position, samples[start].TimeMillis, samples[end].TimeMillis)
	// A rounded extremum may be unreachable on this leg. Search only between
	// fixed anchors and retain the original timestamp if there is no crossing.
	// Restricting the correction to a fixed number of milliseconds leaves large
	// relative rate errors on slow/short strokes. Fidelity and velocity bounds,
	// rather than a timing heuristic, decide whether the crossing is usable.
	point := samples[index]
	point.TimeMillis = candidate
	if candidate-samples[index-1].TimeMillis >= minimum(samples[index-1], point) &&
		samples[index+1].TimeMillis-candidate >= minimum(point, samples[index+1]) &&
		wireSegmentFits(samples[index-1], point, probes, resolution, tolerance) && wireSegmentFits(point, samples[index+1], probes, resolution, tolerance) {
		return candidate
	}
	return original
}

func wireSegmentFits(left, right MotionSample, probes []MotionSample, resolution, tolerance float64) bool {
	if right.TimeMillis <= left.TimeMillis {
		return false
	}
	l, r := quantizedMotionPosition(left.PositionPercent, resolution), quantizedMotionPosition(right.PositionPercent, resolution)
	first := sort.Search(len(probes), func(i int) bool { return probes[i].TimeMillis >= left.TimeMillis })
	for index := first; index < len(probes) && probes[index].TimeMillis <= right.TimeMillis; index++ {
		probe := probes[index]
		fraction := float64(probe.TimeMillis-left.TimeMillis) / float64(right.TimeMillis-left.TimeMillis)
		if math.Abs(l+(r-l)*fraction-probe.PositionPercent) > tolerance {
			return false
		}
	}
	return true
}

func quantizedCrossingTime(probes []MotionSample, sample MotionSample, position float64, start, end int64) int64 {
	best, distance := sample.TimeMillis, math.Inf(1)
	first := sort.Search(len(probes), func(i int) bool { return probes[i].TimeMillis >= start }) + 1
	for index := first; index < len(probes) && probes[index].TimeMillis <= end; index++ {
		left, right := probes[index-1], probes[index]
		delta := right.PositionPercent - left.PositionPercent
		if delta == 0 || position < math.Min(left.PositionPercent, right.PositionPercent) || position > math.Max(left.PositionPercent, right.PositionPercent) {
			continue
		}
		at := float64(left.TimeMillis) + (position-left.PositionPercent)/delta*float64(right.TimeMillis-left.TimeMillis)
		if gap := math.Abs(at - float64(sample.TimeMillis)); gap < distance {
			best, distance = int64(math.Round(at)), gap
		}
	}
	return best
}

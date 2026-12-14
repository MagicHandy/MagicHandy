package motion

import (
	"math"
	"sort"
)

// refineContinuousSamples takes the position allowance of each segment's
// span, so ordinary strokes beside a join keep their sparse fit.
func (e *Engine) refineContinuousSamples(samples, reference []MotionSample, mandatory map[int64]struct{}, resolution float64, allowance func(start, end int64) float64, anchor *MotionSample, inTransition bool) []MotionSample {
	samples = removeRedundantQuantizedSamples(samples, resolution, mandatory)
	hasPrevious := anchor != nil
	if hasPrevious {
		samples = removeLeadingQuantizedDuplicates(samples, *anchor, resolution, mandatory)
		samples = append([]MotionSample{*anchor}, samples...)
	}
	// Removing duplicate positions can erase easing near a reversal. Restore
	// distinct points against the path, including the immutable append tail.
	tolerances := map[float64]float64{}
	samples = refineQuantizedMotionSamples(samples, reference, resolution, func(left, right MotionSample) float64 {
		position := allowance(left.TimeMillis, right.TimeMillis)
		tolerance, ok := tolerances[position]
		if !ok {
			tolerance = e.samplingTolerance(position).probeTolerance(reference, resolution)
			tolerances[position] = tolerance
		}
		return tolerance
	})
	if inTransition {
		samples = stabilizeTransitionSamples(samples, mandatory)
	}
	if hasPrevious {
		samples = samples[1:]
	}
	return samples
}

// refineQuantizedMotionSamples checks the final quantized segments after
// stationary-edge removal. Splits come only from the shared path probes and
// must round differently from both segment ends. Mandatory reversals, prior
// append tails and intentional holds stay intact. The usual chunk point cap
// still rejects content that cannot be represented within transport capacity.
// Each original segment, and any split of it, uses that segment's tolerance.
func refineQuantizedMotionSamples(samples, probes []MotionSample, resolution float64, toleranceFor func(left, right MotionSample) float64) []MotionSample {
	if len(samples) < 2 || len(probes) < 3 {
		return samples
	}
	tolerance := 0.0
	result := []MotionSample{samples[0]}
	var split func(MotionSample, MotionSample)
	split = func(left, right MotionSample) {
		lo := sort.Search(len(probes), func(i int) bool { return probes[i].TimeMillis > left.TimeMillis })
		hi := sort.Search(len(probes), func(i int) bool { return probes[i].TimeMillis >= right.TimeMillis })
		leftPosition := quantizedMotionPosition(left.PositionPercent, resolution)
		rightPosition := quantizedMotionPosition(right.PositionPercent, resolution)
		worstError, candidateError, candidate := 0.0, -1.0, -1
		for index := lo; index < hi; index++ {
			probe := probes[index]
			fraction := float64(probe.TimeMillis-left.TimeMillis) / float64(right.TimeMillis-left.TimeMillis)
			errorValue := math.Abs(probe.PositionPercent - (leftPosition + fraction*(rightPosition-leftPosition)))
			worstError = math.Max(worstError, errorValue)
			position := quantizedMotionPosition(probe.PositionPercent, resolution)
			if position != leftPosition && position != rightPosition && errorValue > candidateError {
				candidate, candidateError = index, errorValue
			}
		}
		if worstError > tolerance && candidate >= 0 {
			split(left, probes[candidate])
			split(probes[candidate], right)
			return
		}
		result = append(result, right)
	}
	for index := 1; index < len(samples); index++ {
		tolerance = toleranceFor(samples[index-1], samples[index])
		split(samples[index-1], samples[index])
	}
	return result
}

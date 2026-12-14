package motion

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

const (
	wireApproximationTolerance          = 0.3
	wireTimingApproximationFraction     = 0.06
	wireTimingApproximationFloorMillis  = int64(12)
	maximumAdaptiveChunkPoints          = 128
	maximumInternalProbePoints          = 512
	bufferedProbeIntervalMillis         = int64(5)
	maximumNaturalChunkLookaheadWindows = int64(3)
)

// knotTimesBetween maps authored curve knots onto stream time. Buffered owners
// can therefore preserve a short reversal or dwell even when it falls between
// unrelated fixed sampler ticks.
func (p MotionPlan) knotTimesBetween(startMillis, endMillis int64) []int64 {
	if endMillis <= startMillis || p.PeriodMillis <= 0 || p.curve.duration <= 0 {
		return nil
	}
	knots := p.curve.authoredKnots
	times := make([]int64, 0, min(len(knots), 32))
	if !p.Loop {
		streamTime := func(index int) int64 {
			phase := float64(knots[index].TimeMillis) / float64(p.curve.duration)
			return p.HandoffMillis + int64(math.Round((phase-p.PhaseOffset)*float64(p.PeriodMillis)))
		}
		first := sort.Search(len(knots), func(index int) bool {
			return streamTime(index) >= startMillis
		})
		for index := first; index < len(knots); index++ {
			at := streamTime(index)
			if at >= endMillis {
				break
			}
			if at >= p.HandoffMillis {
				times = append(times, at)
			}
		}
		return uniqueMillis(times)
	}

	for _, point := range knots {
		phase := float64(point.TimeMillis) / float64(p.curve.duration)

		firstCycle := int64(math.Ceil(
			float64(startMillis-p.HandoffMillis)/float64(p.PeriodMillis) - phase + p.PhaseOffset,
		))
		for cycle := firstCycle; ; cycle++ {
			at := p.HandoffMillis + int64(math.Round(
				(phase-p.PhaseOffset+float64(cycle))*float64(p.PeriodMillis),
			))
			if at >= endMillis {
				break
			}
			if at >= startMillis {
				times = append(times, at)
			}
		}
	}
	sort.Slice(times, func(left, right int) bool { return times[left] < times[right] })
	return uniqueMillis(times)
}

func motionProbeTimes(
	plan MotionPlan,
	transition *planTransition,
	preservePlanKnots bool,
	chunkStart, chunkEnd, probeIntervalMillis int64,
	maximumPoints int,
) ([]int64, map[int64]struct{}, bool) {
	transitionInChunk := transitionOverlaps(transition, chunkStart, chunkEnd)
	times := make([]int64, 0, int((chunkEnd-chunkStart)/probeIntervalMillis)+min(len(plan.curve.authoredKnots), maximumPoints))
	times = append(times, chunkStart)
	firstAlignedProbe := ((chunkStart + probeIntervalMillis - 1) / probeIntervalMillis) * probeIntervalMillis
	if firstAlignedProbe == chunkStart {
		firstAlignedProbe += probeIntervalMillis
	}
	for streamMillis := firstAlignedProbe; streamMillis < chunkEnd; streamMillis += probeIntervalMillis {
		times = append(times, streamMillis)
	}
	mandatory := make(map[int64]struct{}, 2)
	if preservePlanKnots {
		for _, at := range motionPathKnotTimes(plan, transition, chunkStart, chunkEnd) {
			times = append(times, at)
			if !motionPathBlendsAt(transition, at) {
				mandatory[at] = struct{}{}
			}
		}
	}
	if transitionInChunk {
		// Probe every boundary. Each transition in the chain decides its own
		// pins: a crossfade keeps the exact handoffs, but a C2 splice can join
		// mid-stroke, and pinning such a point one millisecond past the
		// submitted tail can force an impossible whole-percent step. True
		// turns are pinned above.
		for node := transition; node != nil; node = node.previousTransition {
			single := *node
			single.previousTransition = nil
			for _, at := range transitionBoundaryTimes(&single, chunkStart, chunkEnd) {
				times = append(times, at)
				if node.stroke == nil || !preservePlanKnots {
					mandatory[at] = struct{}{}
				}
			}
		}
	}
	sort.Slice(times, func(left, right int) bool { return times[left] < times[right] })
	return uniqueMillis(times), mandatory, transitionInChunk
}

// releaseUnreachableHandoff unpins a transition boundary, normally a
// crossfade start, that falls on the first unsent millisecond when the path
// crosses a whole percent in that millisecond. No command can make that
// step, and the sent tail already marks the old path at the handoff. A true
// turn stays pinned. As in motionProbeTimes, a knot inside a blend is not
// one: the incoming plan has no weight where a crossfade starts.
func (e *Engine) releaseUnreachableHandoff(times []int64, mandatory map[int64]struct{}, chunkStart int64, resolution float64) []int64 {
	tail := e.lastSample
	if tail == nil || resolution <= 0 || tail.TimeMillis != chunkStart-1 || len(times) == 0 || times[0] != chunkStart {
		return times
	}
	if _, pinned := mandatory[chunkStart]; !pinned ||
		(!motionPathBlendsAt(e.transition, chunkStart) && len(motionPathKnotTimes(e.plan, e.transition, chunkStart, chunkStart+1)) > 0) {
		return times
	}
	at := sampleMotionPath(e.plan, e.transition, chunkStart)
	if quantizedMotionPosition(at.PositionPercent, resolution) == quantizedMotionPosition(tail.PositionPercent, resolution) {
		return times
	}
	delete(mandatory, chunkStart)
	return times[1:]
}

func (e *Engine) nextMotionSamplesLocked() ([]MotionSample, error) {
	intervalMillis := e.sampleInterval.Milliseconds()
	chunkStart := e.nextSampleMillis
	chunkDuration := int64(e.chunkSize) * intervalMillis
	targetTail := chunkStart + chunkDuration
	probeIntervalMillis := intervalMillis
	if e.preservePlanKnots && probeIntervalMillis > bufferedProbeIntervalMillis {
		probeIntervalMillis = bufferedProbeIntervalMillis
	}
	positionResolution := e.effectivePositionResolutionPercentLocked()
	useNaturalCutoff := e.preservePlanKnots && (positionResolution > 0 || e.minimumPointIntervalMillis > 0)
	windowEnd := targetTail
	maximumWindowEnd := targetTail
	if useNaturalCutoff {
		windowEnd += chunkDuration
		maximumWindowEnd = chunkStart + maximumNaturalChunkLookaheadWindows*chunkDuration
	}
	maximumPoints := e.maximumChunkPoints
	if maximumPoints < 2 {
		maximumPoints = maximumAdaptiveChunkPoints
	}
	// Only a lookahead window has an optional final probe that the next
	// append can fit again. A fixed-length window must reach its tail.
	requiredThrough := int64(math.MaxInt64)
	if useNaturalCutoff {
		requiredThrough = targetTail
	}

	for {
		samples, mandatory, err := e.fitMotionWindowLocked(
			chunkStart,
			windowEnd,
			requiredThrough,
			probeIntervalMillis,
			maximumPoints,
			positionResolution,
		)
		if err != nil {
			return nil, err
		}
		if len(samples) == 0 {
			return nil, errors.New("motion sampler produced an empty output window")
		}

		cutoff, natural := len(samples)-1, true
		if useNaturalCutoff {
			cutoff, natural = naturalMotionChunkCutoff(samples, mandatory, targetTail)
		}
		if natural || windowEnd >= maximumWindowEnd {
			samples = samples[:cutoff+1]
			if len(samples) > maximumPoints {
				return nil, fmt.Errorf(
					"motion content has %d essential points in the %dms output window; trim or slow the content",
					len(samples), samples[len(samples)-1].TimeMillis-chunkStart,
				)
			}
			lastSample := samples[len(samples)-1]
			e.nextSampleMillis = targetTail
			if useNaturalCutoff {
				e.nextSampleMillis = lastSample.TimeMillis + 1
			}
			e.lastSample = &lastSample
			return samples, nil
		}
		windowEnd = min(maximumWindowEnd, windowEnd+chunkDuration)
	}
}

func (e *Engine) fitMotionWindowLocked(
	chunkStart int64,
	windowEnd int64,
	requiredThrough int64,
	probeIntervalMillis int64,
	maximumPoints int,
	positionResolution float64,
) ([]MotionSample, map[int64]struct{}, error) {
	minimumBoundedProbe := max(
		int64(1),
		(windowEnd-chunkStart+maximumInternalProbePoints-1)/maximumInternalProbePoints,
	)
	selectedProbeInterval := max(probeIntervalMillis, minimumBoundedProbe)
	times, mandatory, transitionInChunk := motionProbeTimes(
		e.plan, e.transition, e.preservePlanKnots,
		chunkStart, windowEnd, selectedProbeInterval, maximumPoints,
	)
	if transitionInChunk && e.minimumPointIntervalMillis == 0 {
		times = e.releaseUnreachableHandoff(times, mandatory, chunkStart, positionResolution)
	}

	samples := make([]MotionSample, 0, len(times)+1)
	hasPreviousAnchor := e.lastSample != nil && (len(times) == 0 || e.lastSample.TimeMillis < times[0])
	if hasPreviousAnchor {
		samples = append(samples, *e.lastSample)
	}
	for _, streamMillis := range times {
		samples = append(samples, sampleMotionPath(e.plan, e.transition, streamMillis))
	}
	if transitionInChunk {
		samples = stabilizeTransitionSamples(samples, mandatory)
	}
	referenceSamples := samples
	if e.minimumPointIntervalMillis > 0 {
		if hasPreviousAnchor && e.reprobesRoundedTurn(referenceSamples, mandatory) {
			referenceSamples = append(referenceSamples[:1], referenceSamples[2:]...)
		}
		return e.fitImmediateMotionSamples(referenceSamples, positionResolution, hasPreviousAnchor)
	}
	var anchor *MotionSample
	if hasPreviousAnchor {
		anchor = e.lastSample
	}
	// Each run of strokes keeps its own position allowance (see
	// positionToleranceSpans). Removing chatter still looks at the whole
	// window: a span's end is not a reversal.
	spans := e.positionToleranceSpans(referenceSamples, mandatory, transitionInChunk)
	samples = spans.each(samples, func(part []MotionSample, tolerance float64) []MotionSample {
		return simplifyMotionSamples(part, tolerance, mandatory)
	})
	if transitionInChunk {
		samples = stabilizeTransitionSamples(samples, mandatory)
	}
	if positionResolution > 0 {
		samples = spans.each(samples, func(part []MotionSample, tolerance float64) []MotionSample {
			return simplifyQuantizedMotionSamples(part, positionResolution, tolerance+positionResolution/2, mandatory, e.plan.Target.continuousCurve())
		})
		if transitionInChunk {
			samples = stabilizeTransitionSamples(samples, mandatory)
		}
	}
	if hasPreviousAnchor {
		samples = samples[1:]
	}
	if positionResolution <= 0 || !e.plan.Target.continuousCurve() {
		return samples, mandatory, nil
	}
	samples = e.refineContinuousSamples(samples, referenceSamples, mandatory, positionResolution, spans.between, anchor, transitionInChunk)
	samples, err := e.retimeToleranceSpans(samples, referenceSamples, mandatory, positionResolution, spans, anchor, requiredThrough)
	if err != nil {
		return nil, nil, err
	}
	return samples, mandatory, nil
}

// retimeToleranceSpans retimes each span at its own allowance. Spans meet at
// mandatory points, whose times never move, so this matches one pass over
// the window. Only the last span can end at an unsent lookahead probe.
func (e *Engine) retimeToleranceSpans(samples, reference []MotionSample, mandatory map[int64]struct{}, resolution float64, spans toleranceSpans, anchor *MotionSample, requiredThrough int64) ([]MotionSample, error) {
	var fitted []MotionSample
	first := 0
	for index, tolerance := range spans.tolerances {
		last, through := len(samples)-1, requiredThrough
		if index < len(spans.tolerances)-1 {
			if boundary, ok := sampleAt(samples, first, spans.bounds[index+1]); ok {
				last, through = boundary, math.MaxInt64
			} else {
				tolerance = spans.minimumFrom(index)
			}
		}
		part, err := e.retimeBufferedSpan(samples[first:last+1], reference, mandatory, resolution, tolerance, anchor, through)
		if err != nil {
			return nil, err
		}
		fitted = append(fitted, part...)
		if last == len(samples)-1 || len(fitted) == 0 {
			break
		}
		tail := fitted[len(fitted)-1]
		anchor, first = &tail, last+1
	}
	return fitted, nil
}

func (e *Engine) fitImmediateMotionSamples(reference []MotionSample, resolution float64, hasPrevious bool) ([]MotionSample, map[int64]struct{}, error) {
	preferred := e.minimumPointIntervalMillis
	if e.plan.Target.Media == nil && e.plan.Target.continuousCurve() {
		preferred = max(preferred, e.preferredPointIntervalMillis)
	}
	samples, mandatory, err := fitSpacedMotionSamplesPreferred(reference, e.minimumPointIntervalMillis, preferred)
	if err != nil {
		return nil, nil, err
	}
	if resolution > 0 && e.plan.Target.continuousCurve() {
		samples = removeRedundantQuantizedSamples(samples, resolution, mandatory)
	}
	samples, err = fitQuantizedMotionTiming(samples, reference, mandatory, resolution,
		referenceTravelRateForSpeed(100, e.settings.HandyModel), e.samplingTolerance(wireApproximationTolerance), e.minimumPointIntervalMillis)
	if err != nil {
		return nil, nil, err
	}
	if hasPrevious {
		samples = samples[1:]
	}
	return samples, mandatory, nil
}

func (e *Engine) retimeBufferedSamples(samples, reference []MotionSample, mandatory map[int64]struct{}, resolution, positionTolerance float64, hasPrevious bool) ([]MotionSample, error) {
	var anchor *MotionSample
	if hasPrevious {
		anchor = e.lastSample
	}
	return e.retimeBufferedSpan(samples, reference, mandatory, resolution, positionTolerance, anchor, math.MaxInt64)
}

func (e *Engine) retimeBufferedSpan(samples, reference []MotionSample, mandatory map[int64]struct{}, resolution, positionTolerance float64, anchor *MotionSample, requiredThrough int64) ([]MotionSample, error) {
	hasPrevious := anchor != nil
	if hasPrevious {
		samples = append([]MotionSample{*anchor}, samples...)
	}
	if e.transition == nil {
		fitted, err := fitQuantizedMotionTimingThrough(samples, reference, mandatory, resolution, referenceTravelRateForSpeed(100, e.settings.HandyModel), e.samplingTolerance(positionTolerance), 1, requiredThrough)
		if err != nil {
			return nil, err
		}
		if hasPrevious {
			fitted = fitted[1:]
		}
		return fitted, nil
	}
	if len(samples) == 0 {
		return samples, nil
	}
	// Only the already submitted tail and real trajectory anchors are fixed.
	// An arbitrary append cutoff is still unsent: pinning it injects a timing
	// pulse once per batch. The natural cutoff is selected after alignment.
	fitted := []MotionSample{samples[0]}
	for start := 0; start < len(samples)-1; {
		blendedEdge := func(index int) bool {
			return motionPathBlendsAt(e.transition, samples[index].TimeMillis) || motionPathBlendsAt(e.transition, samples[index+1].TimeMillis-1)
		}
		if blendedEdge(start) {
			fitted = append(fitted, samples[start+1])
			start++
			continue
		}
		end := start + 1
		for end < len(samples)-1 && !blendedEdge(end) {
			end++
		}
		through := int64(math.MaxInt64)
		if end == len(samples)-1 {
			through = requiredThrough
		}
		section, err := fitQuantizedMotionTimingThrough(samples[start:end+1], reference, mandatory, resolution,
			referenceTravelRateForSpeed(100, e.settings.HandyModel), e.samplingTolerance(positionTolerance), 1, through)
		if err != nil {
			return nil, err
		}
		fitted = append(fitted, section[1:]...)
		start = end
	}
	if hasPrevious {
		fitted = fitted[1:]
	}
	return fitted, nil
}

// naturalMotionChunkCutoff chooses a point that the trajectory fitter retained
// with future context. Ending every append at an unrelated sampler-window edge
// can make buffered firmware restart an otherwise continuous segment. The last
// point in a fit is forced, so it is natural only when it is an authored knot;
// otherwise the caller extends lookahead and fits again.
func naturalMotionChunkCutoff(
	samples []MotionSample,
	mandatory map[int64]struct{},
	targetTail int64,
) (int, bool) {
	for index, sample := range samples {
		if sample.TimeMillis < targetTail {
			continue
		}
		if index < len(samples)-1 {
			return index, true
		}
		_, authored := mandatory[sample.TimeMillis]
		return index, authored
	}
	return len(samples) - 1, false
}

// nextLinearMediaSamplesLocked emits the media curve's authored knots instead
// of ending every internal sampler window with an unrelated collinear point.
// Buffered HSP owners interpolate linearly between these points; extra window
// boundaries can make firmware restart an otherwise constant-velocity segment
// and become perceptible as a recurring micro-stop.
func (e *Engine) nextLinearMediaSamplesLocked(targetTailMillis int64) ([]MotionSample, error) {
	intervalMillis := e.sampleInterval.Milliseconds()
	chunkStart := e.nextSampleMillis
	desiredTail := max(
		targetTailMillis,
		chunkStart+int64(e.chunkSize)*intervalMillis,
	)
	maximumPoints := e.maximumChunkPoints
	if maximumPoints < 2 {
		maximumPoints = maximumAdaptiveChunkPoints
	}

	times := e.plan.finiteKnotTimesThrough(chunkStart, desiredTail, maximumPoints)
	if len(times) == 0 || times[len(times)-1] < desiredTail {
		// Once the final authored action has been reached, one stationary tail
		// lets a buffered owner satisfy its startup lead requirement. The engine
		// still stops at the finite plan duration.
		if len(times) < maximumPoints {
			times = append(times, desiredTail)
		}
	}
	if len(times) == 0 {
		return nil, errors.New("media sampler produced an empty output window")
	}

	samples := make([]MotionSample, len(times))
	for index, streamMillis := range times {
		samples[index] = e.plan.SampleAt(streamMillis)
	}
	e.nextSampleMillis = samples[len(samples)-1].TimeMillis + 1
	lastSample := samples[len(samples)-1]
	e.lastSample = &lastSample
	return samples, nil
}

func (p MotionPlan) finiteKnotTimesThrough(startMillis, tailMillis int64, maximumPoints int) []int64 {
	if p.Loop || p.PeriodMillis <= 0 || p.curve.duration <= 0 || maximumPoints <= 0 {
		return nil
	}
	knots := p.curve.authoredKnots
	streamTime := func(index int) int64 {
		phase := float64(knots[index].TimeMillis) / float64(p.curve.duration)
		return p.HandoffMillis + int64(math.Round((phase-p.PhaseOffset)*float64(p.PeriodMillis)))
	}
	first := sort.Search(len(knots), func(index int) bool {
		return streamTime(index) >= startMillis
	})
	times := make([]int64, 0, min(maximumPoints, len(knots)-first))
	for index := first; index < len(knots) && len(times) < maximumPoints; index++ {
		at := streamTime(index)
		if at < p.HandoffMillis || (len(times) > 0 && at == times[len(times)-1]) {
			continue
		}
		times = append(times, at)
		if at >= tailMillis {
			break
		}
	}
	return times
}

func (e *Engine) effectivePositionResolutionPercentLocked() float64 {
	resolution := e.positionResolutionPercent
	if resolution <= 0 || !e.resolutionAfterStrokeWindow {
		return resolution
	}
	strokeSpan := e.settings.StrokeMaxPercent - e.settings.StrokeMinPercent
	if strokeSpan <= 0 {
		return resolution
	}
	return math.Min(100, resolution*100/float64(strokeSpan))
}

func stabilizeTransitionSamples(samples []MotionSample, mandatory map[int64]struct{}) []MotionSample {
	result := append([]MotionSample(nil), samples...)
	for len(result) > 2 {
		anchors := motionSampleReversalAnchors(result)
		removed := false
		for index := 1; index < len(anchors)-1; index++ {
			pointIndex := anchors[index]
			if _, protected := mandatory[result[pointIndex].TimeMillis]; protected {
				continue
			}
			left := result[anchors[index-1]]
			current := result[pointIndex]
			right := result[anchors[index+1]]
			prominence := math.Min(
				math.Abs(current.PositionPercent-left.PositionPercent),
				math.Abs(current.PositionPercent-right.PositionPercent),
			)
			flankMillis := min(
				current.TimeMillis-left.TimeMillis,
				right.TimeMillis-current.TimeMillis,
			)
			if prominence > MinimumPatternReversalProminence ||
				flankMillis > maximumPatternChatterFlankMillis {
				continue
			}
			result = append(result[:pointIndex], result[pointIndex+1:]...)
			removed = true
			break
		}
		if !removed {
			break
		}
	}
	return result
}

func motionSampleReversalAnchors(samples []MotionSample) []int {
	anchors := []int{0}
	previousDirection := 0
	for index := 1; index < len(samples); index++ {
		direction := curveDirection(samples[index].PositionPercent - samples[index-1].PositionPercent)
		if direction == 0 {
			continue
		}
		if previousDirection != 0 && direction != previousDirection {
			anchors = append(anchors, index-1)
		}
		previousDirection = direction
	}
	last := len(samples) - 1
	if anchors[len(anchors)-1] != last {
		anchors = append(anchors, last)
	}
	return anchors
}

func simplifyMotionSamples(samples []MotionSample, tolerance float64, mandatory map[int64]struct{}) []MotionSample {
	if len(samples) <= 2 {
		return append([]MotionSample(nil), samples...)
	}
	anchors := []int{0}
	for index := 1; index < len(samples)-1; index++ {
		if _, ok := mandatory[samples[index].TimeMillis]; ok {
			anchors = append(anchors, index)
		}
	}
	anchors = append(anchors, len(samples)-1)

	keep := make([]bool, len(samples))
	for index := 1; index < len(anchors); index++ {
		keep[anchors[index-1]] = true
		keep[anchors[index]] = true
		markMotionSamples(samples, anchors[index-1], anchors[index], tolerance, keep)
	}
	result := make([]MotionSample, 0, len(samples))
	for index, sample := range samples {
		if keep[index] {
			result = append(result, sample)
		}
	}
	return result
}

func markMotionSamples(samples []MotionSample, start, end int, tolerance float64, keep []bool) {
	if end-start <= 1 {
		return
	}
	maximumError := 0.0
	maximumIndex := -1
	for index := start + 1; index < end; index++ {
		errorValue := motionSampleError(samples[start], samples[end], samples[index])
		if errorValue > maximumError {
			maximumError = errorValue
			maximumIndex = index
		}
	}
	if maximumIndex < 0 || maximumError <= tolerance {
		return
	}
	keep[maximumIndex] = true
	markMotionSamples(samples, start, maximumIndex, tolerance, keep)
	markMotionSamples(samples, maximumIndex, end, tolerance, keep)
}

func motionSampleError(left, right, sample MotionSample) float64 {
	duration := right.TimeMillis - left.TimeMillis
	if duration <= 0 {
		return math.Abs(sample.PositionPercent - right.PositionPercent)
	}
	fraction := float64(sample.TimeMillis-left.TimeMillis) / float64(duration)
	expected := left.PositionPercent + (right.PositionPercent-left.PositionPercent)*fraction
	return math.Abs(sample.PositionPercent - expected)
}

func simplifyQuantizedMotionSamples(
	samples []MotionSample,
	resolution float64,
	tolerance float64,
	mandatory map[int64]struct{},
	preserveTimingShape bool,
) []MotionSample {
	if len(samples) <= 2 || resolution <= 0 {
		return append([]MotionSample(nil), samples...)
	}
	anchors := []int{0}
	for index := 1; index < len(samples)-1; index++ {
		if _, ok := mandatory[samples[index].TimeMillis]; ok {
			anchors = append(anchors, index)
		}
	}
	anchors = append(anchors, len(samples)-1)

	keep := make([]bool, len(samples))
	for index := 1; index < len(anchors); index++ {
		keep[anchors[index-1]] = true
		keep[anchors[index]] = true
		markQuantizedMotionSamples(
			samples, anchors[index-1], anchors[index], resolution, tolerance,
			preserveTimingShape, keep,
		)
	}
	result := make([]MotionSample, 0, len(samples))
	for index, sample := range samples {
		if keep[index] {
			result = append(result, sample)
		}
	}
	return result
}

func markQuantizedMotionSamples(
	samples []MotionSample,
	start int,
	end int,
	resolution float64,
	tolerance float64,
	preserveTimingShape bool,
	keep []bool,
) {
	if end-start <= 1 {
		return
	}
	left := quantizedMotionPosition(samples[start].PositionPercent, resolution)
	right := quantizedMotionPosition(samples[end].PositionPercent, resolution)
	duration := samples[end].TimeMillis - samples[start].TimeMillis
	maximumScore := 0.0
	maximumIndex := -1
	timingTolerance := math.Max(
		float64(wireTimingApproximationFloorMillis),
		float64(duration)*wireTimingApproximationFraction,
	)
	for index := start + 1; index < end; index++ {
		fraction := float64(samples[index].TimeMillis-samples[start].TimeMillis) / float64(duration)
		expected := left + (right-left)*fraction
		positionScore := math.Abs(samples[index].PositionPercent-expected) / tolerance
		timingScore := 0.0
		if preserveTimingShape && right != left {
			positionFraction := clampFloat(
				(samples[index].PositionPercent-left)/(right-left),
				0, 1,
			)
			expectedTime := float64(samples[start].TimeMillis) + positionFraction*float64(duration)
			timingScore = math.Abs(float64(samples[index].TimeMillis)-expectedTime) / timingTolerance
		}
		score := math.Max(positionScore, timingScore)
		if score > maximumScore {
			maximumScore = score
			maximumIndex = index
		}
	}
	if maximumIndex < 0 || maximumScore <= 1 {
		return
	}
	keep[maximumIndex] = true
	markQuantizedMotionSamples(samples, start, maximumIndex, resolution, tolerance, preserveTimingShape, keep)
	markQuantizedMotionSamples(samples, maximumIndex, end, resolution, tolerance, preserveTimingShape, keep)
}

// removeRedundantQuantizedSamples removes stationary wire edges introduced by
// owner rounding. A non-mandatory point that rounds to the same position as
// its successor cannot convey curvature; retaining it only asks firmware to
// hold before moving again. Authored knots and the fitted window tail remain
// protected so intentional holds, exact reversals, and buffer coverage survive.
func removeRedundantQuantizedSamples(
	samples []MotionSample,
	resolution float64,
	mandatory map[int64]struct{},
) []MotionSample {
	if len(samples) <= 1 || resolution <= 0 {
		return samples
	}
	result := make([]MotionSample, 0, len(samples))
	for index, sample := range samples {
		if len(result) == 0 ||
			quantizedMotionPosition(result[len(result)-1].PositionPercent, resolution) !=
				quantizedMotionPosition(sample.PositionPercent, resolution) {
			result = append(result, sample)
			continue
		}
		previous := result[len(result)-1]
		_, previousMandatory := mandatory[previous.TimeMillis]
		_, currentMandatory := mandatory[sample.TimeMillis]
		currentMandatory = currentMandatory || index == len(samples)-1
		switch {
		case previousMandatory && currentMandatory:
			result = append(result, sample)
		case currentMandatory:
			result[len(result)-1] = sample
		case previousMandatory:
			// The authored position already represents this wire unit.
		default:
			// The later timestamp more accurately describes when a monotonic
			// approach finally leaves this quantized position.
			result[len(result)-1] = sample
		}
	}
	return result
}

// removeLeadingQuantizedDuplicates compares a new append with the immutable
// previous wire tail. Mandatory transition boundaries remain explicit.
func removeLeadingQuantizedDuplicates(
	samples []MotionSample,
	previous MotionSample,
	resolution float64,
	mandatory map[int64]struct{},
) []MotionSample {
	previousPosition := quantizedMotionPosition(previous.PositionPercent, resolution)
	firstDifferent := 0
	for firstDifferent < len(samples) &&
		quantizedMotionPosition(samples[firstDifferent].PositionPercent, resolution) == previousPosition {
		if _, protected := mandatory[samples[firstDifferent].TimeMillis]; protected {
			break
		}
		firstDifferent++
	}
	if firstDifferent == 0 {
		return samples
	}
	if firstDifferent == len(samples) {
		return samples[len(samples)-1:]
	}
	return samples[firstDifferent:]
}

func quantizedMotionPosition(position float64, resolution float64) float64 {
	return math.Max(0, math.Min(100, math.Round(position/resolution)*resolution))
}

func uniqueMillis(values []int64) []int64 {
	result := values[:0]
	for _, value := range values {
		if len(result) == 0 || result[len(result)-1] != value {
			result = append(result, value)
		}
	}
	return result
}

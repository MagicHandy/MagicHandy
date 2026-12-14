package motion

import "math"

// A supported immediate owner can require slightly more time between turns
// than the shared runtime floor. Scale the generated loop clock once, before
// fitting an edit. Preserve relative durations, geometry and the requested
// speed. Imported timing and unsupported slower owners retain the sampler's
// normal rejection of unrepresentable reversals.
func (p *MotionPlan) fitStrokeInterval(floor int64) {
	if floor <= runtimeMinimumReversalGapMillis || floor > topSpeedMinimumLegMillis ||
		(!layeredStrokePlan(*p) && !gestureStrokePlan(*p)) {
		return
	}
	gap := reversalGap(p.curve.authoredKnots, p.curve.duration, true)
	if gap <= 0 {
		return
	}
	period := (p.curve.duration*floor + gap - 1) / gap
	if period <= p.PeriodMillis {
		return
	}
	p.PeriodMillis = period
	p.Perceptual = summarizeMotionPlan(p.Target, p.curve, p.focus, period, p.timingModel)
	p.Perceptual.Pace.Limited = true
	p.Perceptual.Pace.Limiters = []string{paceLimiterReversalSpacing}
}

// A legal splice can still bring the first turn too close to the last
// accepted command. In that case continue the old leg to the earliest legal
// time and fit from its actual state. Never remove a turn or change a point
// already sent to the device.
func (e *Engine) fitStrokeTransition(previous MotionPlan, history *planTransition, next *MotionPlan, start int64) *planTransition {
	candidate := *next
	join := joinStrokePlans(previous, history, &candidate, start)
	if join == nil {
		return nil
	}
	if e.minimumPointIntervalMillis > 0 && e.lastSample != nil {
		earliest := e.lastSample.TimeMillis + e.minimumPointIntervalMillis
		if join.endMillis < earliest && len(candidate.knotTimesBetween(join.endMillis, earliest)) > 0 {
			if later := joinStrokePlans(previous, history, next, earliest); later != nil {
				later.startMillis = start
				return later
			}
		}
	}
	*next = candidate
	return join
}

// joinStrokePlans also handles an edit that arrives during an earlier join.
// Crossfading from that unfinished join can oppose two oscillators and
// surge. If the earlier join has not begun, nothing of it or of its target
// was sent, so join directly from the motion still playing. Otherwise let it
// finish and join from its target. The handoff itself never moves.
func joinStrokePlans(previous MotionPlan, history *planTransition, next *MotionPlan, start int64) *planTransition {
	join := func(from MotionPlan, path *planTransition, at int64) *planTransition {
		candidate := *next
		bridge := layeredTurnTransition(from, path, &candidate, at)
		if bridge != nil {
			*next = candidate
		}
		return bridge
	}
	if bridge := join(previous, history, start); bridge != nil {
		return bridge
	}
	active := history
	if active == nil || start >= active.endMillis {
		return nil
	}
	if active.stroke != nil && start < active.strokeStartMillis {
		// The queued join may itself wait for an earlier one.
		candidate := *next
		if bridge := joinStrokePlans(active.previousPlan, active.previousTransition, &candidate, start); bridge != nil {
			*next = candidate
			return bridge
		}
	}
	later := join(previous, history, active.endMillis)
	if later != nil {
		later.startMillis = start
	}
	return later
}

// A fractional turn can round to the previous append's final millisecond.
// On an asymmetric curve the next millisecond can be fractionally closer
// to the extremum. That first optional probe is the same turn, not another
// reversal to send one millisecond later. Never coalesce a new knot, an
// edited path, media, or a change between independently authored plans.
func (e *Engine) reprobesRoundedTurn(samples []MotionSample, mandatory map[int64]struct{}) bool {
	if len(samples) < 3 || e.plan.Target.Flow == nil || samples[0].PlanID != e.plan.ID ||
		(e.transition != nil && samples[0].TimeMillis < e.transition.endMillis) {
		return false
	}
	tail, first, second := samples[0], samples[1], samples[2]
	if _, pinned := mandatory[first.TimeMillis]; pinned || first.TimeMillis != tail.TimeMillis+1 {
		return false
	}
	delta := first.PositionPercent - tail.PositionPercent
	if math.Abs(delta) > wireApproximationTolerance || delta*(second.PositionPercent-first.PositionPercent) >= 0 {
		return false
	}
	for _, at := range e.plan.knotTimesBetween(tail.TimeMillis-1, first.TimeMillis) {
		if at == tail.TimeMillis {
			return true
		}
	}
	return false
}

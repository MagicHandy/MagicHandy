package motion

import (
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

// StrokePace is the estimated mean pace of repeated equal strokes.
type StrokePace struct {
	LengthPercent    int
	EffectivePercent float64
}

// StrokePaces estimates the travel a score's setting and direction rates
// deliver at several stroke lengths on the selected device. Short strokes meet
// the turn envelope first, and sooner beside a directional accent. A planner
// that sees where this begins can vary length freely everywhere else. The
// ordinary compiler supplies the figures; nothing is played or changed.
func StrokePaces(spec FlowSpec, settings config.MotionSettings, lengths ...int) []StrokePace {
	probe := DefaultFlowSpec()
	probe.SpeedPercent, probe.DirectionalPace = spec.SpeedPercent, spec.DirectionalPace
	probe.PaceVariationPercent, probe.LoopCycles, probe.MinPercent = 0, 4, 0
	paces := make([]StrokePace, 0, len(lengths))
	for _, length := range lengths {
		probe.MaxPercent, probe.RangeFloorPercent, probe.RangeCeilingPercent = length, length, length
		target, err := FlowTarget(probe, settings)
		if err != nil {
			return nil
		}
		plan := NewMotionPlan("stroke-pace", target, settings, 0, 0, time.Time{})
		if plan.compilationError() != nil {
			return nil
		}
		paces = append(paces, StrokePace{LengthPercent: length, EffectivePercent: plan.Perceptual.Pace.EffectivePercent})
	}
	return paces
}

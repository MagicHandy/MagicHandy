package chat

import (
	"encoding/json"
	"fmt"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func compiledMotionFacts(context MotionContext, capabilities Capabilities) string {
	if context.CommandedSummary == nil || context.Outputs.SoloVibrator() {
		return ""
	}
	s := context.CommandedSummary
	if !capabilities.AdvancedMotion {
		if capabilities.IntermediateMotion && context.Running && context.Layered != nil {
			cue := compiledPaceCue(s.Pace)
			// An intervening plan may have moved the speed since the user's
			// last turn. The running score is the base for relative edits.
			if context.Autopilot && !context.Paused && context.SpeedPercent > 0 {
				cue += fmt.Sprintf("\nThe active speed setting is %d%%. Calculate any change from this live setting, even when Autopilot has moved it since the last message.", context.SpeedPercent)
				if capabilities.MotionMode == MotionModeLayered {
					cue += " Full strokes between two marks use range plus geometry full_band. Omit stroke_width. A width of 100 only fits 0..100."
				}
			}
			if capabilities.MotionMode == MotionModeLayered && context.Layered.Gesture == nil && context.Layered.Phrase == nil {
				cue += fmt.Sprintf("\nLatest range for edits: {\"range\":{\"min_percent\":%d,\"max_percent\":%d}}. Use change_by for a relative shift. Include just the endpoints that move. For an absolute range copy any unchanged endpoint exactly.", context.Layered.MinPercent, context.Layered.MaxPercent)
			}
			return cue
		}
		return ""
	}
	facts, _ := json.Marshal(map[string]any{"min_percent": s.PositionMinPercent, "max_percent": s.PositionMaxPercent, "mean_stroke_percent": s.MeanStrokePercent, "turn_coverage": s.Turns})
	text := "\nCompiled current reach: " + string(facts) + ". These are actual plan bounds over its whole loop, not merely permission bounds, current position, or measured hardware travel. Do not claim an endpoint was newly reached if it already was; treat reported physical shortfall as unresolved feedback."
	if s.Pace.RequestedPercent > 0 {
		pace, _ := json.Marshal(s.Pace)
		text += "\nCompiled current pace: " + string(pace) + ". Commanded estimates, not device telemetry. A maximum base setting can still contain slower group rates or pace envelopes; check those before claiming no further increase is possible. Preserve deliberately requested contrast."
	}
	return text
}

// Compare the setting and the fitted travel rate on the same scale.
// An effective pace is feedback, never an input to a relative edit.
func compiledPaceCue(p motion.PaceSummary) string {
	if p.RequestedPercent <= 0 || p.EffectivePercent <= 0 || p.EffectivePercent > float64(p.RequestedPercent)-1 {
		return ""
	}
	return fmt.Sprintf("\nSpeed setting %d%%. Estimated mean travel is equivalent to %.1f%% after rhythm and turn limits. Apply deltas to the setting. Keep requested reach and contrast. A higher setting alone may have little effect.", p.RequestedPercent, p.EffectivePercent)
}

// Project only model-facing controls. Explicit paired widths avoid an omitted
// ceiling (engine zero sentinel) being mistaken for the requested narrow width.
func layeredScoreContext(score motion.FlowSpec, advanced bool) map[string]any {
	ceiling := score.RangeCeilingPercent
	if ceiling == 0 {
		ceiling = score.MaxPercent - score.MinPercent
	}
	context := map[string]any{
		"controls":     map[string]any{"min_percent": score.MinPercent, "max_percent": score.MaxPercent, "speed_percent": score.SpeedPercent, "anchor_percent": score.AnchorPercent, "memory_cycles": score.MemoryCycles, "pace_variation_percent": score.PaceVariationPercent, "variation_mode": score.VariationMode},
		"stroke_width": LayeredStrokeWidth{MinPercent: score.RangeFloorPercent, MaxPercent: ceiling},
		"layers":       score.Layers,
	}
	if score.Phrase != nil {
		context["phrase"] = score.Phrase
	}
	if score.DirectionalPace != nil {
		context["directional_pace"] = score.DirectionalPace
	}
	if score.TurnSoftnessPercent != 0 || score.CadenceHoldPercent != 0 {
		context["authored_turn_shape_read_only"] = map[string]int{"turn_softness_percent": score.TurnSoftnessPercent, "cadence_hold_percent": score.CadenceHoldPercent}
	}
	if advanced {
		context["stroke_width"] = map[string]int{"shortest_percent": score.RangeFloorPercent, "widest_percent": ceiling}
	}
	return context
}

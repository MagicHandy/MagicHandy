package chat

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const hostedSinglePaceGuide = `For a change to the speed setting alone choose composition speed_only with speed_percent {op:set or adjust,value:number}. Preserve seed, travel, layers and variation. Apply numeric changes to the live setting within saved limits. Use action none with empty edits for an impossible setting-only increase or decrease. To change directional rates without redesigning the pattern, use composition directional_speed with speed_percent {op:set,value:overall setting} and directional_pace {up_rate_percent,down_rate_percent}, both absolute rates. For other edits use the full compositions.`

const hostedTravelGuide = `"Faster" asks for a noticeable increase in average travel from the compiled current pace. Keep the same reach, counts and character. When there is little or no room on the setting, prefer directional_speed to raise a slower directional rate if free. Keep the faster leg and raise or retain the setting. Leave shape and layers alone. If the slowdown is in group rates or a pace wave instead, ease it where permitted. Keep some contrast. Respect explicit timing, exact setting changes and holds. If nothing permitted can help, explain the limit without claiming a change.`

const hostedMaximumPaceGuide = "The current overall speed is already at its saved maximum."

func hostedInteractivePaceGuide(state MotionContext) string {
	guide := hostedSinglePaceGuide
	if state.CommandedSummary != nil && state.CommandedSummary.Pace.EffectivePercent > 0 {
		guide += " " + hostedTravelGuide
		guide += activeDirectionalRates(state)
	}
	if state.Layered == nil || state.SpeedMaxPercent <= 0 || state.Layered.SpeedPercent < state.SpeedMaxPercent {
		return guide
	}
	example := `{"action":"none","edits":{},"reply":"Already at the maximum speed."`
	if state.Autopilot {
		example += `,"stay_unchanged":` + strconv.FormatBool(state.StandingHold)
	}
	return guide + " " + hostedMaximumPaceGuide + " For a further increase of the setting alone, or if no permitted timing edit can make it faster, return " + example + "}."
}

// Give the model the two independent units on a live directional score.
// A few points of room on the setting can hide substantial rate headroom.
func activeDirectionalRates(state MotionContext) string {
	score := state.Layered
	if score == nil || state.SpeedMaxPercent < score.SpeedPercent || score.DirectionalPace == nil {
		return ""
	}
	rates := score.DirectionalPace
	if min(rates.UpRatePercent, rates.DownRatePercent) >= 100 {
		return ""
	}
	return fmt.Sprintf(" Room on the setting: %d points. Current absolute rates: up %d, down %d. When a repeated request for faster travel would barely move the setting, raise a free slower leg toward 100 in the same directional_speed edit.",
		state.SpeedMaxPercent-score.SpeedPercent, rates.UpRatePercent, rates.DownRatePercent)
}

// Translate only code-owned examples added by the live lifecycle contract.
// Persona text, history and requests never pass through this function.
func hostedLayeredContract(contract string) string {
	if contract == layeredContract {
		return hostedLayeredBaseContract
	}
	lines := strings.Split(contract, "\n")
	for i, line := range lines {
		lines[i] = hostedLayeredExample(line)
	}
	return strings.Join(lines, "\n")
}

func hostedLayeredExample(line string) string {
	start := strings.Index(line, `{"`)
	if start < 0 {
		return line
	}
	var root map[string]json.RawMessage
	if json.Unmarshal([]byte(line[start:]), &root) != nil || root["edits"] == nil {
		return line
	}
	var edits map[string]json.RawMessage
	if json.Unmarshal(root["edits"], &edits) != nil {
		return line
	}
	controls := map[string]json.RawMessage{}
	for _, group := range []string{"controls", "change_by"} {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(edits[group], &fields)
		for name, value := range fields {
			op := "set"
			if group == "change_by" {
				op = "adjust"
			}
			if _, _, err := layeredControlOperation(value); err != nil {
				value, _ = json.Marshal(map[string]any{"op": op, "value": value})
			}
			controls[name] = value
		}
	}
	if len(controls) > 0 {
		edits["controls"], _ = json.Marshal(controls)
		delete(edits, "change_by")
	}
	convertHostedLayerExample(edits)
	if raw := edits["stroke_width"]; raw != nil {
		var width map[string]json.RawMessage
		if json.Unmarshal(raw, &width) == nil {
			for old, name := range map[string]string{"min_percent": "shortest_percent", "max_percent": "widest_percent"} {
				if value, present := width[old]; present {
					width[name] = value
					delete(width, old)
				}
			}
			edits["stroke_width"], _ = json.Marshal(width)
		}
	}
	if len(edits) == 0 {
		return line
	}
	composition := "manual"
	if edits["geometry"] != nil {
		composition = "geometry"
	}
	if string(edits["geometry"]) == `"full_slider"` || string(edits["composition"]) == `"full_slider"` {
		composition = "full_slider"
		delete(edits, "geometry")
	}
	if string(edits["geometry"]) == `"full_band"` || string(edits["composition"]) == `"full_band"` {
		composition = "full_band"
		delete(edits, "geometry")
	}
	edits["composition"], _ = json.Marshal(composition)
	root["edits"], _ = json.Marshal(edits)
	encoded, _ := json.Marshal(root)
	return line[:start] + string(encoded)
}

func convertHostedLayerExample(edits map[string]json.RawMessage) {
	var layers []map[string]json.RawMessage
	var removed []string
	if json.Unmarshal(edits["layers"], &layers) != nil {
		layers = nil
	}
	_ = json.Unmarshal(edits["remove_layers"], &removed)
	if layers == nil && removed == nil {
		return
	}
	axes := map[string]map[string]json.RawMessage{}
	for _, layer := range layers {
		var axis string
		if json.Unmarshal(layer["axis"], &axis) != nil {
			return
		}
		delete(layer, "axis")
		convertHostedPeriodExample(layer)
		value, _ := json.Marshal(layer)
		axes[axis] = map[string]json.RawMessage{"op": json.RawMessage(`"edit"`), "value": value}
	}
	for _, axis := range removed {
		axes[axis] = map[string]json.RawMessage{"op": json.RawMessage(`"remove"`)}
	}
	edits["layers"], _ = json.Marshal(axes)
	delete(edits, "remove_layers")
}

func convertHostedPeriodExample(layer map[string]json.RawMessage) {
	for _, field := range []string{"period_cycles", "period_change_cycles"} {
		if value, present := layer[field]; present {
			op := "set"
			if field == "period_change_cycles" {
				op = "adjust"
			}
			if _, _, err := layeredControlOperation(value); err != nil {
				value, _ = json.Marshal(map[string]any{"op": op, "value": value})
			}
			layer["period_cycles"] = value
		}
	}
	delete(layer, "period_change_cycles")
}

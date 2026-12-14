package chat

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func vibrationControlAvailable(c Capabilities, state *MotionContext) bool {
	return c.Motion && (c.AdvancedMotion || c.VibrationControl) && state != nil && state.Outputs != nil && state.Outputs.Vibrator != nil && state.Outputs.Vibrator.Independent &&
		(c.MotionMode == MotionModeLayered || c.MotionMode == MotionModeCreativeV2)
}

const independentVibrationGuide = `INDEPENDENT VIBRATION: Top-level vibration is separate from the linear action/edits. Omit it (or null) to preserve vibration. For a constant level use only {"mode":"steady","level_percent":integer}. For other changes use {"mode":"follow|off|wave|pulse","min_percent":integer,"max_percent":integer,"period_seconds":number}. Percentages are of the user's Max, the strongest the user allows; you choose the strength within it, and 100 is that Max. Changes apply exactly as written. Starting linear movement requires vibration for the start, usually follow with max_percent as its strength. Never claim to change the user's Max. All vibrator motors are driven together; individual motor control is unavailable.
follow tracks the movement through the saved profile, from min_percent while moving up to max_percent at its strongest, with period_seconds:0; all zeros follow at level_percent_of_max. With follows=speed it rises toward max_percent mid-stroke and at faster pace and dips toward min_percent at each turnaround, so keep a wide range when vibration should follow the movement. off silences only vibration and requires all zeros. For steady use one level_percent only. wave is a smooth swell; pulse has rounded rises/falls and distinct plateaus. Both use 0<=min_percent<=max_percent<=100 and a full-cycle period_seconds of 0.5..30. Choose values for the request.
For wave and pulse only, optional fields shape a repeating group. period_seconds includes the whole group AND final rest. beats (1..6, default 1) divides its active time evenly. rest_percent (0..75, default 0) reserves that percentage of the group at min_percent after the last beat. Silence needs min_percent 0. Each beat needs at least 0.5 s. rise_percent (20..80, default 50) places the peak that far through each beat. A long rise and quick fall uses a high value. accent is even by default. With several beats, first emphasizes beat one over equal followers, build grows each peak, fade shrinks each peak. The strongest peak reaches max_percent. Use restart:true only on request to start over at the low point. Otherwise preserve flow. Omit unused options. During precise changes preserve unspecified pattern details. Do not add accents to an exact even rhythm. If requested timing is infeasible explain the limit.
recent_vibration lists applied groups oldest first. cycle_preview_levels estimates distinct motor levels in a full repeat, or over the coming strokes for follow, even before the first cycle finishes. One means effectively steady. The other estimates describe the played interval. Respect explicit limits. For variation, choose a rhythm distinguishable at steps_under_max. A tiny range or accent may round away.
For a vibrator-only request, use linear action:none and empty edits plus vibration. It can start vibration from idle without starting The Handy. During linear playback it changes only vibration, preserving the exact Handy score and phase. For both devices, supply both the ordinary linear action/edits and vibration. Unmentioned outputs stay unchanged. Do not change linear pace/geometry just to make the vibrator stronger or pulse. Stop only the vibrator with mode:off. When the live chat contract offers action:stop, it stops all outputs with empty edits and vibration:null; the app's Stop control is always available. Follow speed/depth is optional, not a constraint on independent patterns.
From idle, only steady/wave/pulse start independent vibration with action:none. follow needs a playing movement timeline: to resume its saved rhythm use action:start and empty edits, including when the vibrator is the only playback device. previous_envelope is the last stopped vibration pattern, not active output; reuse it when asked to continue unchanged. A positive level or follow object alone does not start an idle timeline.
While paused or chat-only, make no output edits. With no linear device, describe buzzing/levels/rhythm rather than physical strokes or travel. Explain limits honestly, without inventing independent motor control.`

func withVibrationSchema(schema json.RawMessage, caps Capabilities, state *MotionContext) json.RawMessage {
	if !vibrationControlAvailable(caps, state) {
		return schema
	}
	var root map[string]any
	if json.Unmarshal(schema, &root) != nil {
		return schema
	}
	value := vibrationChoiceSchema(state.Outputs.Vibrator, state.Paused)
	// The model chooses the starting level: a start cannot omit vibration.
	addTopLevelProperty(root, "vibration", value, startValue(value))
	encoded, _ := json.Marshal(root)
	return encoded
}

// Split by mode so strict providers cannot add phrase fields (including
// false restart or zero rest) to follow, off or steady. Keep the union
// flat: DomainOutput restores optional nulls using the mode discriminator.
func vibrationChoiceSchema(v *VibrationContext, paused bool) map[string]any {
	none := map[string]any{"type": "null"}
	if paused || !v.Ready {
		return none
	}
	envelope := []string{"mode", "min_percent", "max_percent", "period_seconds"}
	object := func(fields map[string]any, order []string, required []string) map[string]any {
		return map[string]any{"type": "object", "properties": orderedProperties(fields, order), "required": required, "additionalProperties": false}
	}
	zero := map[string]any{"type": "integer", "enum": []int{0}}
	mode := func(values ...string) map[string]any { return map[string]any{"type": "string", "enum": values} }
	off := object(map[string]any{"mode": mode("off"), "min_percent": zero, "max_percent": zero, "period_seconds": zero}, envelope, envelope)
	choices := []any{none, off}
	if v.Available() {
		level := map[string]any{"type": "integer", "minimum": 0, "maximum": 100}
		steady := object(map[string]any{"mode": mode("steady"), "level_percent": level}, []string{"mode", "level_percent"}, []string{"mode", "level_percent"})
		fixed := object(map[string]any{"mode": mode("follow"), "min_percent": level, "max_percent": level, "period_seconds": zero}, envelope, envelope)
		cyclic := object(map[string]any{
			"mode": mode("wave", "pulse"), "min_percent": level, "max_percent": level,
			"period_seconds": map[string]any{"type": "number", "minimum": .5, "maximum": 30},
			"beats":          map[string]any{"type": "integer", "minimum": 1, "maximum": 6},
			"rise_percent":   map[string]any{"type": "integer", "minimum": 20, "maximum": 80},
			"rest_percent":   map[string]any{"type": "integer", "minimum": 0, "maximum": 75},
			"accent":         mode("even", "first", "build", "fade"),
			"restart":        map[string]any{"type": "boolean"},
		}, append(slices.Clone(envelope), "beats", "rise_percent", "rest_percent", "accent", "restart"), envelope)
		choices = []any{none, fixed, cyclic, steady, off}
	}
	return map[string]any{"anyOf": choices}
}

// orderedProperties keeps mode first. Constrained local decoders follow
// property order, so a discriminator after numeric fields makes the branch
// depend on the first number written (see orderedTempoSchema).
func orderedProperties(fields map[string]any, order []string) json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, name := range order {
		if i > 0 {
			out.WriteByte(',')
		}
		key, _ := json.Marshal(name)
		value, _ := json.Marshal(fields[name])
		out.Write(key)
		out.WriteByte(':')
		out.Write(value)
	}
	out.WriteByte('}')
	return out.Bytes()
}

// vibrationMode decodes the discriminator, so JSON escapes compare equal.
func vibrationMode(fields map[string]json.RawMessage) string {
	var mode string
	_ = json.Unmarshal(fields["mode"], &mode)
	return mode
}

// startValue drops null from a nullable field for the start branch, so the
// model chooses the starting level (ADR 0061). A null-only field stays null.
func startValue(value map[string]any) any {
	choices, ok := value["anyOf"].([]any)
	if !ok || len(choices) < 2 {
		return value
	}
	if len(choices) == 2 {
		return choices[1]
	}
	return map[string]any{"anyOf": choices[1:]}
}

func takeVibration(raw string, caps Capabilities, state MotionContext) (string, *motion.VibrationSpec, error) {
	root, err := uniqueLayeredObject(json.RawMessage(raw))
	if err != nil {
		return raw, nil, err
	}
	value, exists := root["vibration"]
	if !exists {
		return raw, nil, nil
	}
	delete(root, "vibration")
	encoded, _ := json.Marshal(root)
	if string(value) == "null" {
		return string(encoded), nil, nil
	}
	// An explicit no-change is harmless even if the output disappeared or its
	// control was disabled. Non-null edits still require current authority.
	if !vibrationControlAvailable(caps, &state) {
		return raw, nil, errors.New("independent vibration control is unavailable for this request")
	}
	spec, err := parseVibrationSpec(value)
	if err != nil {
		return raw, nil, err
	}
	if state.Paused {
		return raw, nil, errors.New("playback is paused; the model cannot resume or change vibration")
	}
	if !state.Outputs.Vibrator.Ready || (spec.Mode != "off" && !state.Outputs.Vibrator.Available()) {
		return raw, nil, errors.New("the vibrator is not connected and selected, or the user's Stop paused it; only the user can resume it")
	}
	return string(encoded), spec, nil
}

func validateVibrationFields(fields map[string]json.RawMessage) error {
	for name, field := range fields {
		if string(field) == "null" {
			return errors.New("omit unused vibration fields")
		}
		switch name {
		case "mode", "min_percent", "max_percent", "period_seconds":
		case "beats", "rise_percent", "rest_percent", "accent", "restart":
			if mode := vibrationMode(fields); mode != "wave" && mode != "pulse" {
				return errors.New("only wave and pulse take vibration phrase fields")
			}
		default:
			return errors.New("unknown vibration field")
		}
	}
	for _, name := range []string{"mode", "min_percent", "max_percent", "period_seconds"} {
		if len(fields[name]) == 0 || string(fields[name]) == "null" {
			return errors.New("vibration fields cannot be omitted or null")
		}
	}
	return nil
}

func steadyVibration(fields map[string]json.RawMessage, raw json.RawMessage) (*motion.VibrationSpec, error) {
	var level *int
	if len(fields) != 2 || vibrationMode(fields) != "steady" || json.Unmarshal(raw, &level) != nil || level == nil {
		return nil, errors.New("steady vibration requires one integer level_percent")
	}
	spec := &motion.VibrationSpec{Mode: "steady", MinPercent: *level, MaxPercent: *level}
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	return spec, nil
}

func parseVibrationSpec(value json.RawMessage) (*motion.VibrationSpec, error) {
	fields, err := uniqueLayeredObject(value)
	if err != nil {
		return nil, err
	}
	// The strict schema has one steady level. Preserve the older explicit
	// equal endpoints on input, but never guess between conflicting levels.
	if raw, ok := fields["level_percent"]; ok {
		return steadyVibration(fields, raw)
	}
	if err := validateVibrationFields(fields); err != nil {
		return nil, err
	}
	var spec motion.VibrationSpec
	if err := json.Unmarshal(value, &spec); err != nil {
		return nil, err
	}
	if fields["beats"] != nil && spec.Beats == 0 || fields["rise_percent"] != nil && spec.RisePercent == 0 || fields["accent"] != nil && spec.Accent == "" {
		return nil, errors.New("omit unset vibration phrase fields")
	}
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	// Canonical defaults keep a model echo from replacing the playing phase.
	if spec.Beats == 1 {
		spec.Beats = 0
	}
	if spec.RisePercent == 50 {
		spec.RisePercent = 0
	}
	if spec.Accent == "even" {
		spec.Accent = ""
	}
	return &spec, nil
}

func vibrationLevelAvailable(c Capabilities, state *MotionContext) bool {
	// Simple Creative v2 is excluded by evaluation (ADR 0061), as in ModelFeatures.
	simpleCreative := simpleContinuous(c) && c.MotionMode == MotionModeCreativeV2
	return c.Motion && !c.AdvancedMotion && !simpleCreative && state != nil && state.Outputs != nil && state.Outputs.Vibrator != nil &&
		state.Outputs.Vibrator.LevelControl && state.Outputs.Vibrator.Ready &&
		(c.MotionMode == MotionModeLayered || c.MotionMode == MotionModeCreativeV2)
}

// withVibrationLevelSchema adds the Simple/Intermediate level beside the reply.
// It is nullable and required, like the Advanced envelope, so strict decoders
// accept it and a constrained model always decides it.
func withVibrationLevelSchema(schema json.RawMessage, caps Capabilities, state *MotionContext) json.RawMessage {
	if !vibrationLevelAvailable(caps, state) {
		return schema
	}
	var root map[string]any
	if json.Unmarshal(schema, &root) != nil {
		return schema
	}
	value := map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"type": "integer", "minimum": 0, "maximum": 100}}}
	if state.Paused || !state.Outputs.Vibrator.Available() {
		value = map[string]any{"type": "null"}
	}
	addTopLevelProperty(root, "vibration_level", value, startValue(value))
	encoded, _ := json.Marshal(root)
	return encoded
}

// addTopLevelProperty requires a field on the object and on each action
// branch; start may require a choice, while stop forbids output edits.
func addTopLevelProperty(node map[string]any, name string, value, start any) {
	if fields, ok := node["properties"].(map[string]any); ok {
		chosen := value
		if action, ok := fields["action"].(map[string]any); ok {
			switch action["const"] {
			case MotionActionStart:
				chosen = start
			case MotionActionStop:
				chosen = map[string]any{"type": "null"}
			}
		}
		fields[name] = chosen
		required, _ := node["required"].([]any)
		if !slices.Contains(required, any(name)) {
			node["required"] = append(required, name)
		}
	}
	if branches, ok := node["oneOf"].([]any); ok {
		for _, branch := range branches {
			if object, ok := branch.(map[string]any); ok {
				addTopLevelProperty(object, name, value, start)
			}
		}
	}
}

// takeVibrationLevel removes the level from a reply before the motion parser
// sees it. A level the backend cannot apply is dropped rather than failing the
// whole reply: it never moves anything, and the prompt states the limit.
func takeVibrationLevel(raw string, caps Capabilities, state MotionContext) (string, *int, error) {
	root, err := uniqueLayeredObject(json.RawMessage(raw))
	if err != nil {
		return raw, nil, err
	}
	value, exists := root["vibration_level"]
	if !exists {
		return raw, nil, nil
	}
	delete(root, "vibration_level")
	encoded, _ := json.Marshal(root)
	if string(value) == "null" || !vibrationLevelAvailable(caps, &state) {
		return string(encoded), nil, nil
	}
	var level int
	if err := json.Unmarshal(value, &level); err != nil || level < 0 || level > 100 {
		return raw, nil, errors.New("vibration_level must be an integer from 0 to 100, or null")
	}
	if state.Paused {
		return raw, nil, errors.New("playback is paused; the model cannot change the vibration level")
	}
	if level > 0 && !state.Outputs.Vibrator.Available() {
		return string(encoded), nil, nil
	}
	return string(encoded), &level, nil
}

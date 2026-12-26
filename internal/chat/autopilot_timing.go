package chat

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

// nextCheckField is an Advanced planner's reconsideration horizon in whole
// seconds. The backend still owns the deadline: it varies and bounds the value
// before scheduling it, and chat, pause and Stop keep their usual authority.
const nextCheckField = "next_check_seconds"

// returnField ends a brief change by itself (ADR 0082): what played before it
// comes back for the rest of the stretch, without a second decision. Zero keeps
// the change. Continuous scores only; the scheduler bounds and varies it.
const returnField = "return_after_seconds"

func nextCheckSchema(floor int) map[string]any {
	return map[string]any{"type": "integer",
		"minimum": autoTimingFloor(floor), "maximum": config.AutopilotAutoTimingMaxSeconds}
}

// A legacy or custom window may specify a higher floor.
func autoTimingFloor(floor int) int {
	return max(floor, config.AutopilotAutoTimingMinSeconds)
}

// withNextCheckSchema requires next_check_seconds at the root of an object
// response schema. Only auto-timing turns call it, so local schemas keep their
// exact bytes and field order.
func withNextCheckSchema(schema json.RawMessage, floor int) json.RawMessage {
	return withRequiredField(schema, nextCheckField, nextCheckSchema(floor))
}

func withRequiredField(schema json.RawMessage, field string, shape map[string]any) json.RawMessage {
	if len(schema) == 0 {
		return schema
	}
	var root map[string]any
	if json.Unmarshal(schema, &root) != nil {
		return schema
	}
	properties, _ := root["properties"].(map[string]any)
	if properties == nil {
		return schema
	}
	properties[field] = shape
	required, _ := root["required"].([]any)
	if !slices.Contains(required, any(field)) {
		root["required"] = append(required, field)
	}
	encoded, err := json.Marshal(root)
	if err != nil {
		return schema
	}
	return encoded
}

// withReturnSchema requires return_after_seconds beside next_check_seconds.
func withReturnSchema(schema json.RawMessage) json.RawMessage {
	return withRequiredField(schema, returnField, map[string]any{"type": "integer", "minimum": 0, "maximum": config.AutopilotReturnMaxSeconds})
}

// takeNextCheck removes next_check_seconds from a reply so the strict mode
// parsers read their ordinary contract. A missing or unusable value yields 0,
// and the scheduler then samples its usual window.
func takeNextCheck(raw string) (string, int) { return takeSeconds(raw, nextCheckField) }

// takeReturn removes return_after_seconds the same way; 0 keeps the change.
func takeReturn(raw string) (string, int) { return takeSeconds(raw, returnField) }

func takeSeconds(raw, field string) (string, int) {
	var root map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &root) != nil {
		return raw, 0
	}
	value, ok := root[field]
	if !ok {
		return raw, 0
	}
	delete(root, field)
	encoded, err := json.Marshal(root)
	if err != nil {
		return raw, 0
	}
	var seconds float64
	if json.Unmarshal(value, &seconds) != nil || math.IsNaN(seconds) || seconds < 1 {
		return string(encoded), 0
	}
	return string(encoded), int(math.Round(math.Min(seconds, 24*60*60)))
}

// offersBriefChanges reports whether this turn may end a change by itself: a
// continuous score on a stroker. The vibration-only and tempo contracts have
// no score to come back to.
func offersBriefChanges(context AutopilotContext) bool {
	return context.AutoTiming && context.SoloVibrator == nil && !context.TempoOnly &&
		(context.MotionMode == MotionModeLayered || context.MotionMode == MotionModeCreativeV2)
}

// The numbered window is a reference. A brief accent and a sustained hold
// can both fit the same preference. Keep speech on its own clock.
func writeAutoTiming(builder *strings.Builder, context AutopilotContext, continuous bool) {
	level := normalizedMotionChangeLevel(context.MotionChangeLevel)
	floor := autoTimingFloor(context.AutoTimingFloor)
	fmt.Fprintf(builder, `Timing is yours: also return "next_check_seconds", a whole number from %d to %d. Choose how long this motion plays before your next decision, including when you keep it.`,
		floor, config.AutopilotAutoTimingMaxSeconds)
	fmt.Fprintf(builder, " Their change preference is %d/8 (%s).", level, motionChangeBias(level))
	if minimum, maximum := context.MotionMinSeconds, context.MotionMaxSeconds; minimum > 0 && maximum >= minimum {
		fmt.Fprintf(builder, " An ordinary stretch lasts about %d-%d seconds. Treat that as a reference only.", minimum, maximum)
	}
	if floor < config.AutopilotMinimumIntervalSeconds {
		fmt.Fprintf(builder, " You can go as short as %d-%d seconds for a quick accent, transition or brief contrast at any level.", floor, config.AutopilotMinimumIntervalSeconds-1)
	}
	if offersBriefChanges(context) {
		fmt.Fprintf(builder, ` Also return "return_after_seconds". 0 keeps this change until your next decision. %d to %d plays it only that long, then what is playing now comes back by itself for the rest of next_check_seconds. That is quicker than deciding twice: a short accent, a burst, a teasing pause of pace, a dip that climbs back. Use it when the moment suits, not as a routine.`,
			config.AutopilotReturnMinSeconds, config.AutopilotReturnMaxSeconds)
	}
	builder.WriteString(" For frequent changes mix short accents with longer developments. For calm sessions favor longer stretches. Vary the duration enough to feel different, beyond nudging it a second either way. Give a motif time to land. A requested hold can last minutes and survives a check. Their latest direction takes priority over the scale. Check frequency alone never calls for higher speed.")
	if continuous {
		builder.WriteString(" When the person speaks, chat answers them and you decide again soon after, so a long stretch never leaves them unheard.")
	}
	builder.WriteString("\n")
	if len(context.RecentCheckSeconds) == 0 {
		return
	}
	values := make([]string, len(context.RecentCheckSeconds))
	for i, seconds := range context.RecentCheckSeconds {
		values[i] = fmt.Sprintf("%d", seconds)
		if i < len(context.RecentReturnSeconds) && context.RecentReturnSeconds[i] > 0 {
			values[i] += fmt.Sprintf(" (a change that returned after %d)", context.RecentReturnSeconds[i])
		}
	}
	fmt.Fprintf(builder, "Your recent next_check_seconds, oldest to newest: %s. These are observations, not targets: stretches that all run one length feel mechanical.\n",
		strings.Join(values, ", "))
}

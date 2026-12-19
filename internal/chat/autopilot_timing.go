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
	properties[nextCheckField] = nextCheckSchema(floor)
	required, _ := root["required"].([]any)
	if !slices.Contains(required, any(nextCheckField)) {
		root["required"] = append(required, nextCheckField)
	}
	encoded, err := json.Marshal(root)
	if err != nil {
		return schema
	}
	return encoded
}

// takeNextCheck removes next_check_seconds from a reply so the strict mode
// parsers read their ordinary contract. A missing or unusable value yields 0,
// and the scheduler then samples its usual window.
func takeNextCheck(raw string) (string, int) {
	var root map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &root) != nil {
		return raw, 0
	}
	value, ok := root[nextCheckField]
	if !ok {
		return raw, 0
	}
	delete(root, nextCheckField)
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
	}
	fmt.Fprintf(builder, "Your recent next_check_seconds, oldest to newest: %s. These are observations, not targets: stretches that all run one length feel mechanical.\n",
		strings.Join(values, ", "))
}

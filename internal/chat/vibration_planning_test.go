package chat

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLayeredWidthChoices(t *testing.T) {
	state := MotionContext{MotionMode: MotionModeLayered}
	_, limits := layeredContextScore(&state)
	for _, compact := range []bool{false, true} {
		// Local decoders get the width alternatives; strict providers get one
		// list (TestLayeredSchemaStaysStrictForHostedSimpleAndIntermediate).
		caps := Capabilities{Motion: true, MotionMode: MotionModeLayered, IntermediateMotion: true, LocalInference: true, compactAutopilotLayered: compact}
		var schema struct {
			Properties struct {
				Edits struct{ OneOf, AnyOf []json.RawMessage }
			}
		}
		if err := json.Unmarshal(continuousEditSchema(limits, caps, state), &schema); err != nil {
			t.Fatal(err)
		}
		choices := append(schema.Properties.Edits.OneOf, schema.Properties.Edits.AnyOf...)
		if len(choices) != 2 {
			t.Fatalf("compact=%v missing separate width alternatives", compact)
		}
		var full, custom bool
		for _, branch := range choices {
			text := string(branch)
			fixed := strings.Contains(text, `"full_band"`) && strings.Contains(text, `"full_slider"`)
			width := strings.Contains(text, `"stroke_width"`)
			if fixed == width || !strings.Contains(text, `"speed_percent"`) {
				t.Fatalf("bad width grammar compact=%v: %s", compact, text)
			}
			full = full || fixed
			custom = custom || width
		}
		if !full || !custom {
			t.Fatal("one width strategy disappeared")
		}
	}
}

func TestSoloVibrationPlanningProfiles(t *testing.T) {
	for _, tc := range []struct{ follow, end, want string }{
		{"speed", "", "absolute travel per time"}, {"depth", "base", "strongest at 0"}, {"depth", "tip", "strongest at 100"}, {"steady", "", "no rhythmic modulation"},
	} {
		msg := AutopilotMotionMessage(AutopilotContext{MotionMode: MotionModeLayered, SoloVibrator: &VibrationContext{Ready: true, Follow: tc.follow, DepthEnd: tc.end}})
		if !strings.Contains(msg, tc.want) || strings.Contains(msg, "one linear stroking slider") {
			t.Fatalf("wrong profile for %+v", tc)
		}
	}
}

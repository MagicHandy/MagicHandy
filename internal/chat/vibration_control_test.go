package chat

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

func TestOutputFactsLeaveLocalPromptsAndSchemasUnchanged(t *testing.T) {
	set, _ := BuiltinPromptSetByID(DefaultPromptSetID)
	for _, mode := range []MotionMode{MotionModeLayered, MotionModeCreativeV2, MotionModeDynamic, MotionModePattern, MotionModeOff} {
		for _, running := range []bool{false, true} {
			state := MotionContext{MotionMode: mode, Running: running, SpeedPercent: 40, SpeedMinPercent: 10, SpeedMaxPercent: 80}
			caps := Capabilities{Motion: mode != MotionModeOff, MotionMode: mode}
			before := ComposeInteractivePrompt(set, nil, nil, caps, &state, nil).Prompt
			schema := string(InteractiveResponseSchema(nil, caps, &state))
			state.Outputs = &OutputContext{Strokers: 1, Vibrator: &VibrationContext{Independent: true, Ready: true}}
			if after := ComposeInteractivePrompt(set, nil, nil, caps, &state, nil).Prompt; after != before {
				t.Fatalf("local %s prompt changed", mode)
			}
			if string(InteractiveResponseSchema(nil, caps, &state)) != schema {
				t.Fatalf("local %s schema changed", mode)
			}
		}
	}
}

func TestIndependentVibrationValidationAndIsolation(t *testing.T) {
	before := DefaultLayeredScore(40)
	state := MotionContext{MotionMode: MotionModeLayered, Running: true, Layered: &before, Outputs: &OutputContext{Strokers: 1, Vibrator: &VibrationContext{Independent: true, Ready: true}}}
	caps := Capabilities{Motion: true, MotionMode: MotionModeLayered, AdvancedMotion: true}
	svc := Service{Capabilities: &caps}
	raw := `{"action":"none","edits":{},"vibration":{"mode":"wave","min_percent":10,"max_percent":70,"period_seconds":4},"reply":"Independent swell."}`
	response, err := svc.parseLayeredResponse(raw, before, state, config.DefaultSettings().Motion, false)
	if err != nil || response.Motion == nil || response.Motion.Action != MotionActionNone || response.Motion.Layered != nil || response.Motion.Vibration == nil {
		t.Fatalf("isolated output: %+v %v", response, err)
	}
	for _, bad := range []string{
		strings.Replace(raw, `"max_percent":70`, `"max_percent":101`, 1),
		strings.Replace(raw, `"period_seconds":4`, `"period_seconds":0`, 1),
		strings.Replace(raw, `"min_percent":10`, `"min_percent":80`, 1),
		strings.Replace(raw, `"mode":"wave"`, `"mode":"off"`, 1),
		strings.Replace(raw, `"mode":"wave"`, `"mode":"wave","motor":1`, 1),
		strings.Replace(raw, `"min_percent":10`, `"min_percent":10,"min_percent":0`, 1),
	} {
		if _, err := svc.parseLayeredResponse(bad, before, state, config.DefaultSettings().Motion, false); err == nil {
			t.Fatalf("accepted malformed envelope: %s", bad)
		}
	}
	state.Outputs.Vibrator.Stopped = true
	if _, err := svc.parseLayeredResponse(raw, before, state, config.DefaultSettings().Motion, false); err == nil {
		t.Fatal("model armed a zero-intensity device")
	}
	state.Outputs.Vibrator.Stopped = false
	state.Paused = true
	if _, err := svc.parseLayeredResponse(raw, before, state, config.DefaultSettings().Motion, false); err == nil {
		t.Fatal("model changed a paused output")
	}
	caps.Motion = false
	if _, err := svc.parseLayeredResponse(raw, before, state, config.DefaultSettings().Motion, false); err == nil {
		t.Fatal("chat-only request gained output control")
	}
}

func TestGeometryRepairNamesConflictingStructuredFields(t *testing.T) {
	before := DefaultLayeredScore(40)
	_, _, _, err := ParseLayeredReply(`{"edits":{"geometry":"full_band","layers":[{"axis":"center","amount_percent":35}]},"reply":"Full strokes."}`, before, config.DefaultSettings().Motion)
	var conflict *LayeredGeometryConflict
	if !errors.As(err, &conflict) || conflict.Geometry != "full_band" || !strings.Contains(conflict.Expected, "no range/center") || !strings.Contains(conflict.Actual, "center amount_percent 35") {
		t.Fatalf("repair cannot locate conflict: %v", err)
	}
}

func TestUnavailableVibrationStrictSchemaUsesTypedOffOrNull(t *testing.T) {
	state := MotionContext{MotionMode: MotionModeLayered, Outputs: &OutputContext{Vibrator: &VibrationContext{Independent: true, Ready: true, Stopped: true}}}
	caps := Capabilities{Motion: true, AdvancedMotion: true, MotionMode: MotionModeLayered}
	raw, err := llm.OpenAISchema(InteractiveResponseSchema(nil, caps, &state))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	branches := schema["properties"].(map[string]any)["proposal"].(map[string]any)["anyOf"].([]any)
	for _, branch := range branches {
		value := branch.(map[string]any)["properties"].(map[string]any)["vibration"].(map[string]any)
		choices := value["anyOf"].([]any)
		object := choices[1].(map[string]any)
		if object["type"] != "object" || object["const"] != nil || object["additionalProperties"] != false {
			t.Fatalf("unsupported strict output: %s", raw)
		}
		mode := object["properties"].(map[string]any)["mode"].(map[string]any)["enum"].([]any)
		if len(mode) != 1 || mode[0] != "off" {
			t.Fatal("a stopped schema enabled output")
		}
	}
}

func TestVibrationSchemaMatchesAdmittedModes(t *testing.T) {
	v := &VibrationContext{Independent: true, Ready: true}
	choices := vibrationChoiceSchema(v, false)
	for index, field := range []any{choices, startValue(choices)} {
		schema, err := json.Marshal(map[string]any{"type": "object", "properties": map[string]any{"vibration": field}, "required": []string{"vibration"}})
		if err != nil {
			t.Fatal(err)
		}
		strict, err := llm.OpenAISchema(schema)
		if err != nil {
			t.Fatal(err)
		}
		var root map[string]any
		if err = json.Unmarshal(strict, &root); err != nil {
			t.Fatal(err)
		}
		branches := root["properties"].(map[string]any)["vibration"].(map[string]any)["anyOf"].([]any)
		seen := map[string]bool{}
		for _, branch := range branches {
			object := branch.(map[string]any)
			if object["type"] == "null" {
				seen["null"] = true
				continue
			}
			fields := object["properties"].(map[string]any)
			for _, mode := range fields["mode"].(map[string]any)["enum"].([]any) {
				name := mode.(string)
				if seen[name] {
					t.Fatalf("ambiguous %s branch", name)
				}
				seen[name] = true
				for _, key := range []string{"beats", "rise_percent", "rest_percent", "accent", "restart"} {
					if (fields[key] != nil) != (name == "wave" || name == "pulse") {
						t.Fatalf("wrong field %s for %s", key, name)
					}
				}
			}
		}
		for _, mode := range []string{"wave", "pulse", "off", "steady", "follow"} {
			if !seen[mode] {
				t.Fatalf("missing %s", mode)
			}
		}
		if seen["null"] != (index == 0) {
			t.Fatal("unexpected nullability")
		}
		raw, err := llm.DomainOutput(`{"vibration":{"mode":"wave","min_percent":20,"max_percent":60,"period_seconds":2,"beats":null,"accent":null,"restart":null,"rise_percent":null,"rest_percent":null}}`, schema)
		if err != nil || strings.Contains(raw, "null") {
			t.Fatalf("failed to restore omitted fields: %s %v", raw, err)
		}
	}
	if _, err := parseVibrationSpec([]byte(`{"mode":"follow","min_percent":10,"max_percent":60,"period_seconds":0,"restart":false}`)); err == nil {
		t.Fatal("invalid follow reached the engine")
	}
}

func TestSteadyVibrationHasOneAuthoritativeLevel(t *testing.T) {
	for _, input := range []string{
		`{"mode":"steady","level_percent":37}`,
		`{"mode":"steady","min_percent":37,"max_percent":37,"period_seconds":0}`,
	} {
		v, err := parseVibrationSpec([]byte(input))
		if err != nil || v.MinPercent != 37 || v.MaxPercent != 37 || v.PeriodSeconds != 0 {
			t.Fatalf("%v %v", v, err)
		}
	}
	for _, input := range []string{
		`{"mode":"steady","min_percent":15,"max_percent":70,"period_seconds":0}`,
		`{"mode":"steady","level_percent":37,"min_percent":12}`,
		`{"mode":"steady","level_percent":37,"level_percent":50}`,
		`{"mode":"steady","level_percent":null}`,
		`{"mode":"steady","level_percent":101}`,
		`{"mode":"wave","level_percent":50}`,
		`{"mode":"steady","level_percent":25.5}`,
	} {
		if _, err := parseVibrationSpec([]byte(input)); err == nil {
			t.Fatal("accepted ambiguous strength")
		}
	}
}

func TestVibrationBranchesNameTheModeFirst(t *testing.T) {
	caps := Capabilities{Motion: true, AdvancedMotion: true, MotionMode: MotionModeCreativeV2}
	for _, v := range []*VibrationContext{{Independent: true, Ready: true}, {Independent: true, Ready: true, Stopped: true}} {
		// The full response schema as a local decoder receives it.
		state := MotionContext{Outputs: &OutputContext{Strokers: 1, Vibrator: v}}
		encoded := withVibrationSchema(json.RawMessage(`{"type":"object","properties":{"reply":{"type":"string"}},"required":["reply"]}`), caps, &state)
		vibration := string(encoded[strings.Index(string(encoded), `"vibration"`):])
		branches := strings.Split(vibration, `"properties":{`)[1:]
		if len(branches) == 0 {
			t.Fatal("no object branches")
		}
		for _, branch := range branches {
			if !strings.HasPrefix(branch, `"mode":`) {
				t.Fatalf("mode is not the first property: %.60s", branch)
			}
		}
	}
	// An escaped discriminator decodes like a plain one.
	for _, raw := range []string{
		`{"mode":"steady","level_percent":40}`,
		`{"mode":"wave","min_percent":10,"max_percent":60,"period_seconds":2,"beats":2}`,
	} {
		if _, err := parseVibrationSpec([]byte(raw)); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

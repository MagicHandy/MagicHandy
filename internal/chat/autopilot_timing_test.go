package chat

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

func schemaFields(t *testing.T, raw json.RawMessage) (map[string]any, []string) {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("schema: %v", err)
	}
	properties, _ := root["properties"].(map[string]any)
	var required []string
	for _, value := range root["required"].([]any) {
		required = append(required, value.(string))
	}
	return properties, required
}

func TestNextCheckSchemaIsRequiredOnlyWhereAdded(t *testing.T) {
	base := CreativeV2ResponseSchema(config.DefaultSettings().Motion, false)
	timed := withNextCheckSchema(base, 0)
	properties, required := schemaFields(t, timed)
	field, _ := properties[nextCheckField].(map[string]any)
	if field["type"] != "integer" || field["minimum"] != float64(2) || field["maximum"] != float64(300) ||
		!slices.Contains(required, nextCheckField) {
		t.Fatalf("timed schema field = %v required = %v", field, required)
	}
	if strings.Contains(string(base), nextCheckField) {
		t.Fatal("the shared schema gained next_check_seconds")
	}
	if again := withNextCheckSchema(timed, 0); strings.Count(string(again), `"next_check_seconds"`) != 2 {
		t.Fatalf("a second pass duplicated the field: %s", again)
	}
}

func TestTakeNextCheckLeavesTheModeContract(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		seconds int
		kept    bool
	}{
		{`{"edits":[],"next_check_seconds":95,"reply":"Holding."}`, 95, false},
		{`{"edits":[],"next_check_seconds":44.6,"reply":"Holding."}`, 45, false},
		{`{"edits":[],"next_check_seconds":"soon","reply":"Holding."}`, 0, false},
		{`{"edits":[],"reply":"Holding."}`, 0, true},
		{`not json`, 0, true},
	} {
		stripped, seconds := takeNextCheck(tc.raw)
		if seconds != tc.seconds || strings.Contains(stripped, nextCheckField) || (stripped == tc.raw) != tc.kept {
			t.Fatalf("takeNextCheck(%s) = %s, %d", tc.raw, stripped, seconds)
		}
	}
}

func TestAutoTimingPatternContractReplacesTheCategory(t *testing.T) {
	capabilities := FullCapabilities()
	plain := autopilotPatternSchema(defaultPatternChoices(), capabilities, nil, AutopilotKindMotion)
	capabilities.AutoTiming = true
	timed := autopilotPatternSchema(defaultPatternChoices(), capabilities, nil, AutopilotKindMotion)
	properties, required := schemaFields(t, timed)
	if properties["next"] != nil || properties[nextCheckField] == nil ||
		!slices.Equal(required, []string{"intent", nextCheckField, "variability"}) {
		t.Fatalf("auto timing schema = %v required %v", properties, required)
	}
	if properties, required := schemaFields(t, plain); properties["next"] == nil || properties[nextCheckField] != nil ||
		!slices.Contains(required, "next") {
		t.Fatalf("plain schema changed: %v required %v", properties, required)
	}
	speech := autopilotPatternSchema(defaultPatternChoices(), capabilities, nil, AutopilotKindSpeech)
	if strings.Contains(string(speech), nextCheckField) {
		t.Fatal("speech gained next_check_seconds")
	}

	service := AutopilotService{Capabilities: capabilities, Patterns: defaultPatternChoices(),
		MotionContext: &MotionContext{Running: true, PatternID: "stroke", SpeedPercent: 30}}
	raw, seconds := takeNextCheck(`{"intent":"let this settle","motion":{"action":"none"},"next_check_seconds":140,"variability":"settled"}`)
	response, err := service.parse(raw, AutopilotKindMotion)
	if err != nil || seconds != 140 || response.Next != AutopilotTimingNormal {
		t.Fatalf("auto timing parse = %+v, %d, %v", response, seconds, err)
	}
	service.Capabilities.AutoTiming = false
	if _, err := service.parse(raw, AutopilotKindMotion); err == nil {
		t.Fatal("the category stopped being required without auto timing")
	}
}

func TestAutoTimingReachesThePatternPrompt(t *testing.T) {
	capabilities := FullCapabilities()
	capabilities.AutoTiming = true
	system := composeAutopilotSystem(PromptSet{}, nil, defaultPatternChoices(), capabilities, nil, nil, AutopilotKindMotion)
	if !strings.Contains(system, `"next_check_seconds":<whole number 2-300>`) || strings.Contains(system, `"next":"soon"|"normal"|"later"`) ||
		!strings.Contains(system, `"next_check_seconds":<seconds>`) {
		t.Fatal("pattern contract did not swap the category for next_check_seconds")
	}
	message := AutopilotMotionMessage(AutopilotContext{AutoTiming: true, MotionChangeLevel: 6, RecentCheckSeconds: []int{45, 40, 45},
		CurrentPatternID: "stroke", CurrentSpeed: 30, SpeedMinPercent: 10, SpeedMaxPercent: 80, MotionMinSeconds: 10, MotionMaxSeconds: 35})
	if !strings.Contains(message, `Timing is yours: also return "next_check_seconds"`) ||
		!strings.Contains(message, "10-35 seconds. Treat that as a reference only") ||
		!strings.Contains(message, "2-7 seconds") ||
		!strings.Contains(message, "oldest to newest: 45, 40, 45") || strings.Contains(message, "Set next to soon") ||
		strings.Contains(message, "never leaves them unheard") {
		t.Fatalf("pattern message = %s", message)
	}
}

func TestContinuousAutoTimingCarriesTheHorizon(t *testing.T) {
	score := FreshCreativeV2Score(30)
	provider := &layeredTestProvider{raw: `{"edits":[{"evolve":true}],"next_check_seconds":150,"reply":"Letting it build."}`}
	capabilities := Capabilities{Motion: true, MotionMode: MotionModeCreativeV2, AutoTiming: true}
	service := AutopilotService{Provider: provider, Capabilities: capabilities,
		MotionContext: &MotionContext{Running: true, MotionMode: MotionModeCreativeV2, Layered: &score}}
	message := AutopilotMotionMessage(AutopilotContext{AutoTiming: true, MotionMode: MotionModeCreativeV2,
		CurrentSpeed: 30, CurrentFlow: &score, MotionChangeLevel: 4, SpeedMinPercent: 10, SpeedMaxPercent: 80})
	if !strings.Contains(message, "never leaves them unheard") || strings.Contains(message, "Motion change preference:") {
		t.Fatalf("continuous message = %s", message)
	}
	response, err := service.Complete(t.Context(), AutopilotKindMotion, Request{Message: message})
	if err != nil || response.NextCheckSeconds != 150 || response.Motion == nil {
		t.Fatalf("response = %+v, %v", response, err)
	}
	if properties, required := schemaFields(t, provider.request.JSONSchema); properties[nextCheckField] == nil ||
		!slices.Contains(required, nextCheckField) {
		t.Fatalf("continuous schema lacks a required next_check_seconds: %s", provider.request.JSONSchema)
	}

	// Speech keeps its own cadence even when the motion route has auto timing.
	provider.raw = `{"edits":[],"reply":"Still with you."}`
	if _, err := service.Complete(t.Context(), AutopilotKindSpeech, Request{Message: AutopilotSpeechMessage(AutopilotContext{})}); err != nil {
		t.Fatalf("speech turn: %v", err)
	}
	if strings.Contains(string(provider.request.JSONSchema), nextCheckField) {
		t.Fatal("speech schema gained next_check_seconds")
	}

	// Without auto timing the continuous schema keeps its exact bytes.
	service.Capabilities.AutoTiming = false
	provider.raw = `{"edits":[{"evolve":true}],"reply":"Fresh."}`
	response, err = service.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Continue"})
	if err != nil || response.NextCheckSeconds != 0 || strings.Contains(string(provider.request.JSONSchema), nextCheckField) {
		t.Fatalf("plain continuous turn = %+v, %v", response, err)
	}
}

func TestAdvancedTimingReferencesInsteadOfEnforcingTheScale(t *testing.T) {
	for _, mode := range []MotionMode{MotionModeLayered, MotionModeCreativeV2, MotionModeDynamic, MotionModePattern} {
		ctx := AutopilotContext{MotionMode: mode, Hosted: true, AutoTiming: true, MotionMinSeconds: 90, MotionMaxSeconds: 240, MotionChangeLevel: 1}
		message := AutopilotMotionMessage(ctx)
		for _, want := range []string{"2 to 300", "1/8", "90-240", "2-7 seconds", "hold"} {
			if !strings.Contains(message, want) {
				t.Errorf("mode %q missing %q", mode, want)
			}
		}
		ctx.AutoTimingFloor = 45
		message = AutopilotMotionMessage(ctx)
		if strings.Contains(message, "2-7 seconds") || !strings.Contains(message, "45 to 300") {
			t.Errorf("%q ignored a higher custom floor", mode)
		}
	}
}

func TestRecentFittedPaceStaysWithAdvancedLayeredStrokers(t *testing.T) {
	ctx := AutopilotContext{MotionMode: MotionModeLayered, Hosted: true, RecentSpeeds: []SpeedStep{
		{SpeedPercent: 40, EffectivePercent: 29.8}, {SpeedPercent: 45}, {SpeedPercent: 45},
		{SpeedPercent: 48}, {SpeedPercent: 52}, {SpeedPercent: 60, EffectivePercent: 43.21}, {SpeedPercent: 62, EffectivePercent: 43.29, Interactive: true},
	}}
	const label = "setting/estimated mean pace"
	message := AutopilotMotionMessage(ctx)
	if !strings.Contains(message, "60/43.2, 62/43.3 (applied in chat)") ||
		!strings.Contains(message, "one-time adjustment") ||
		strings.Contains(message, "40/29.8") || strings.Contains(message, "45/0.0") {
		t.Fatalf("history missing, stale or invented: %s", message)
	}
	for _, alter := range []func(*AutopilotContext){
		func(c *AutopilotContext) { c.Hosted = false },
		func(c *AutopilotContext) { c.Technical = true },
		func(c *AutopilotContext) { c.MotionMode = MotionModeCreativeV2 },
		func(c *AutopilotContext) { c.SoloVibrator = &VibrationContext{} },
		func(c *AutopilotContext) { c.TempoOnly = true },
		func(c *AutopilotContext) { c.RecentSpeeds = c.RecentSpeeds[1:6] },
	} {
		other := ctx
		alter(&other)
		if strings.Contains(AutopilotMotionMessage(other), label) {
			t.Fatal("fitted travel leaked into another contract or lacked a comparison")
		}
	}
}

// A brief change ends by itself, so a two-second dip does not wait for a
// second answer from a model that needs several seconds.
func TestBriefChangeIsOfferedOnlyWhereAScoreCanComeBack(t *testing.T) {
	score := FreshCreativeV2Score(30)
	flow := DefaultLayeredScore(40)
	for _, mode := range []MotionMode{MotionModeCreativeV2, MotionModeLayered} {
		current, raw := &score, `{"edits":[{"evolve":true}],"next_check_seconds":14,"return_after_seconds":3,"reply":"A quick dip."}`
		if mode == MotionModeLayered {
			current, raw = &flow, `{"edits":{"composition":"manual","controls":{"speed_percent":{"op":"set","value":55}}},"next_check_seconds":14,"return_after_seconds":3,"reply":"A quick dip."}`
		}
		provider := &layeredTestProvider{raw: raw}
		capabilities := Capabilities{Motion: true, MotionMode: mode, AdvancedMotion: mode == MotionModeLayered, AutoTiming: true}
		service := AutopilotService{Provider: provider, Capabilities: capabilities, MotionContext: &MotionContext{Running: true, MotionMode: mode, Layered: current}}
		context := AutopilotContext{AutoTiming: true, MotionMode: mode, Hosted: capabilities.AdvancedMotion, CurrentSpeed: 30, CurrentFlow: current,
			SpeedMinPercent: 10, SpeedMaxPercent: 80, RecentCheckSeconds: []int{20, 12}, RecentReturnSeconds: []int{0, 4}}
		message := AutopilotMotionMessage(context)
		if !strings.Contains(message, `"return_after_seconds"`) || !strings.Contains(message, "a dip that climbs back") ||
			!strings.Contains(message, "20, 12 (a change that returned after 4)") {
			t.Fatalf("%s prompt does not offer a brief change: %s", mode, message)
		}
		response, err := service.Complete(t.Context(), AutopilotKindMotion, Request{Message: message})
		if err != nil || response.ReturnAfterSeconds != 3 || response.NextCheckSeconds != 14 || response.Motion == nil {
			t.Fatalf("%s response = %+v, %v", mode, response, err)
		}
		if properties, required := schemaFields(t, provider.request.JSONSchema); properties[returnField] == nil || !slices.Contains(required, returnField) {
			t.Fatalf("%s schema lacks return_after_seconds", mode)
		}

		// Left out, the change simply stays.
		provider.raw = strings.Replace(raw, `"return_after_seconds":3,`, "", 1)
		if response, err := service.Complete(t.Context(), AutopilotKindMotion, Request{Message: message}); err != nil || response.ReturnAfterSeconds != 0 {
			t.Fatalf("%s without a return = %+v, %v", mode, response, err)
		}
	}

	for name, context := range map[string]AutopilotContext{
		"pattern":        {AutoTiming: true, MotionMode: MotionModePattern},
		"sampled timing": {MotionMode: MotionModeLayered, Hosted: true},
		"vibration only": {AutoTiming: true, MotionMode: MotionModeLayered, Hosted: true, SoloVibrator: &VibrationContext{Ready: true}},
	} {
		if strings.Contains(AutopilotMotionMessage(context), returnField) {
			t.Fatalf("%s offers a brief change", name)
		}
	}
}

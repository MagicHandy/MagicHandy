package chat

import (
	"strings"
	"testing"
)

func TestCompactMotionAcrossOutputs(t *testing.T) {
	v := &VibrationContext{Ready: true, Follow: "depth", Motors: 2, LevelControl: true, LevelPercent: 40}
	stim := &EstimContext{Follows: "speed", Connected: true}
	for _, tc := range []struct {
		name, marker string
		out          *OutputContext
	}{
		{"Handy", "", nil},
		{"Autoblow", "", &OutputContext{Strokers: 1}},
		{"linked position devices", "", &OutputContext{Strokers: 2}},
		{"vibrator", "follows", &OutputContext{Vibrator: v}},
		{"Coyote", "E-STIM:", &OutputContext{Coyote: true, Estim: stim}},
		{"all linked", "PACE-ONLY STROKER:", &OutputContext{Strokers: 3, PaceOnly: 1, Tempo: &TempoContext{Ready: true}, Coyote: true, Estim: stim, Vibrator: v}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []MotionMode{MotionModeLayered, MotionModeCreativeV2} {
				apEmpty := "{}"
				if mode == MotionModeCreativeV2 {
					apEmpty = "[]"
				}
				p := &scriptedProvider{responses: []string{`{"edits":` + apEmpty + `,"reply":"Hold."}`, `{"action":"none","edits":[],"reply":"Still playing."}`}}
				s := compactPlanningFixture(mode, p)
				s.MotionContext.Outputs = tc.out
				result, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Plan the next stretch."})
				if err != nil || result.Motion != nil || len(p.requests) != 1 {
					t.Fatalf("hold %s: %+v err=%v", mode, result, err)
				}
				q := p.requests[0]
				if !q.CompactJSON || !strings.Contains(q.Messages[0].Content, tc.marker) || strings.Contains(string(q.JSONSchema), "vibration_level") {
					t.Fatalf("incorrect planner options for %s", mode)
				}
				if !strings.Contains(q.Messages[0].Content, `return "edits":`+apEmpty+" with a brief reply") {
					t.Fatalf("hold guide disagrees with %s schema", mode)
				}
				s.MotionContext.Autopilot = false
				live := Service{Provider: p, Capabilities: &s.Capabilities, MotionContext: s.MotionContext, Model: s.Model, ReasoningMode: "off", MaxTokens: s.MaxTokens, PromptBudget: s.PromptBudget}
				res, err := live.Complete(t.Context(), Request{Message: "Explain only."}, nil)
				if err != nil || res.Response.Motion != nil || len(p.requests) != 2 || !p.requests[1].CompactJSON {
					t.Fatalf("interactive options for %s: %v", mode, err)
				}
				if strings.Contains(p.requests[1].Messages[0].Content, continuousOpening) {
					t.Fatal("autonomous authority reached chat")
				}
			}
		})
	}
}

func TestCompactTempoAndPatternDecisions(t *testing.T) {
	p := &scriptedProvider{responses: []string{
		`{"intent":"invalid","tempo":null,"next":"unknown"}`,
		`{"intent":"hold","tempo":null,"air_steps":null,"next":"later"}`,
		`{"reply":"Continuing.","tempo":null,"air_steps":null,"stop":false}`,
		`{"intent":"pulse","motion":{"action":"target","pattern_id":"pulse","intensity":35},"next":"normal","variability":"normal"}`,
	}}
	s := compactPlanningFixture(MotionModeLayered, p)
	s.MotionContext = tempoTurnContext(true, false)
	s.ReasoningBudgetTokens = 100
	result, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Reconsider tempo.", HistoryMessagesDropped: 7})
	if err != nil || !result.Repaired || result.Motion != nil || len(p.requests) != 2 {
		t.Fatalf("tempo result=%+v err=%v", result, err)
	}
	checkAutonomousCorrection(t, p.requests[0], p.requests[1], "next")
	live := Service{Provider: p, Model: s.Model, Capabilities: &s.Capabilities, MotionContext: s.MotionContext, ReasoningMode: "off"}
	if _, err := live.Complete(t.Context(), Request{Message: "Keep the tempo."}, nil); err != nil || !p.requests[2].CompactJSON {
		t.Fatalf("interactive tempo: %v", err)
	}
	s.MotionContext = &MotionContext{Running: true, SpeedPercent: 30, PatternID: "stroke"}
	s.Capabilities.MotionMode, s.Capabilities.Patterns = MotionModePattern, true
	s.Patterns = defaultPatternChoices()
	if _, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Change pattern."}); err != nil || !p.requests[3].CompactJSON {
		t.Fatalf("catalog decision: %v", err)
	}
}

func TestCompactAutopilotPrefixRefreshesScoreAndAvailability(t *testing.T) {
	p := &scriptedProvider{responses: []string{`{"edits":{},"reply":"Same."}`, `{"edits":{},"reply":"Still."}`}}
	s := compactPlanningFixture(MotionModeLayered, p)
	for _, speed := range []int{30, 43} {
		s.MotionContext.Layered.SpeedPercent = speed
		if _, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Plan now."}); err != nil {
			t.Fatal(err)
		}
	}
	left, a, ok := strings.Cut(p.requests[0].Messages[0].Content, "Authoritative continuous motion state")
	right, b, found := strings.Cut(p.requests[1].Messages[0].Content, "Authoritative continuous motion state")
	if !ok || !found || left != right || !strings.Contains(left, continuousOpening) || !strings.Contains(a, `"speed_percent":30`) || !strings.Contains(b, `"speed_percent":43`) {
		t.Fatal("static policy or live state misplaced")
	}
	if !strings.Contains(left, `"connected_and_selected":true`) {
		t.Fatal("vibration status not present")
	}
}

func TestCompactMotionOnlyForEligibleModels(t *testing.T) {
	for _, c := range []Capabilities{{LocalInference: true}, {ManagedGemma12B: true}, {LocalInference: true, ManagedGemma12B: true, AdvancedMotion: true}, {LocalInference: true, ManagedGemma12B: true, SchemaUnenforced: true}} {
		if c.compactMotionJSON() {
			t.Fatal("model-specific formatting escaped its scope")
		}
	}
}

func TestCompactDepthAdviceRequiresActiveDepthFollower(t *testing.T) {
	for _, tc := range []struct {
		follow                     string
		independent, stopped, want bool
	}{
		{"depth", false, false, true},
		{"speed", false, false, false},
		{"steady", false, false, false},
		{"depth", true, false, false},
		{"depth", false, true, false},
	} {
		v := &VibrationContext{Ready: true, Follow: tc.follow, Independent: tc.independent, Stopped: tc.stopped}
		context := AutopilotContext{MotionMode: MotionModeLayered, ScoreInSystem: true, SoloVibrator: v}
		if strings.Contains(AutopilotMotionMessage(context), "groups of motor peaks") != tc.want {
			t.Fatalf("wrong depth guidance for %+v", tc)
		}
		context.MotionMode = MotionModeCreativeV2
		if strings.Contains(AutopilotMotionMessage(context), "groups of motor peaks") {
			t.Fatal("Layered depth guidance leaked into Creative v2")
		}
	}
}

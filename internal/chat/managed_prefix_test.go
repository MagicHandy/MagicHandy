package chat

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/llm"
)

func TestManagedMotionPrefix(t *testing.T) {
	for _, mode := range []MotionMode{MotionModeCreativeV2, MotionModeLayered} {
		caps := Capabilities{Motion: true, MotionMode: mode, LocalInference: true, IntermediateMotion: true, ManagedGemma12B: true}
		score := DefaultLayeredScore(30)
		if mode == MotionModeCreativeV2 {
			score = FreshCreativeV2Score(30)
		}
		state := MotionContext{Running: true, MotionMode: mode, Layered: &score}
		prompt, _ := BuiltinPromptSetByID(DefaultPromptSetID)
		build := func() string { return ComposeInteractivePrompt(prompt, nil, nil, caps, &state, nil).Prompt }
		a := build()
		schema := InteractiveResponseSchema(nil, caps, &state)
		state.Layered.SpeedPercent = 47
		b := build()
		anchor := "Authoritative continuous motion state"
		left, first, ok := strings.Cut(a, anchor)
		right, second, found := strings.Cut(b, anchor)
		if !ok || !found || left != right || first == second || !strings.Contains(second, `"speed_percent":47`) {
			t.Errorf("%s: live score was frozen or destabilized the prefix", mode)
		}
		for _, rule := range []string{positionChatGuide, labPlanningContextGuide, continuousActionGuide, localRequestedMotionGuide(caps, state)} {
			if !strings.Contains(left, rule) || strings.Count(a, rule) != 1 {
				t.Errorf("%s: missing or duplicate rule %.30s", mode, rule)
			}
		}
		if !strings.Contains(second, "FINAL OUTPUT RULE") {
			t.Error("final guard missing")
		}
		if mode == MotionModeLayered && !strings.Contains(left, `{"change_by":{"max_percent":-4,"min_percent":-4}}`) {
			t.Fatal("relative shift example lost schema order")
		}
		if mode == MotionModeCreativeV2 && (!strings.Contains(left, `[{"evolve":true}]`) || !strings.Contains(left, "own rebounds edit")) {
			t.Fatal("refresh or compound guidance missing")
		}
		caps.ManagedGemma12B = false
		state.Layered.SpeedPercent = 30
		if !bytes.Equal(schema, InteractiveResponseSchema(nil, caps, &state)) {
			t.Fatal("prefix optimization changed the schema")
		}
		if strings.Contains(build(), "own rebounds edit") || caps.forInteractiveDialect(prompt.ID, &state).reuseMotionPrefix {
			t.Fatal("changed another provider's contract")
		}
	}
}

func TestManagedPrefixSeparatesStartingFromRefreshing(t *testing.T) {
	caps := Capabilities{MotionMode: MotionModeCreativeV2, IntermediateMotion: true}
	start := cachedEditGuide(caps, MotionContext{})
	active := cachedEditGuide(caps, MotionContext{Running: true})
	if !strings.Contains(start, "unless the user specifies otherwise") || !strings.Contains(start, "moderate contrast_percent") ||
		strings.Contains(active, "moderate contrast_percent") || strings.Contains(start, "action update") {
		t.Fatal("start must respect explicit contrast without suggesting updates, and active edits must preserve unrelated timing")
	}
}

func TestManagedMotionPrefixExcludesOtherOutputs(t *testing.T) {
	caps := Capabilities{Motion: true, MotionMode: MotionModeLayered, LocalInference: true, IntermediateMotion: true, ManagedGemma12B: true}
	for _, excluded := range []MotionContext{{Running: true, Autopilot: true}, {Paused: true}, {ManualRestartAvailable: true}, {Outputs: &OutputContext{Vibrator: &VibrationContext{}, Strokers: 1}}, {Outputs: &OutputContext{Strokers: 1, PaceOnly: 1}}} {
		if caps.forInteractiveDialect(DefaultPromptSetID, &excluded).reuseMotionPrefix {
			t.Fatalf("changed a different output contract: %+v", excluded)
		}
	}
}

func TestManagedPrefixKeepsHistory(t *testing.T) {
	caps := Capabilities{Motion: true, MotionMode: MotionModeLayered, LocalInference: true, IntermediateMotion: true, ManagedGemma12B: true}
	score := DefaultLayeredScore(30)
	state := MotionContext{Running: true, MotionMode: caps.MotionMode, Layered: &score}
	history := []llm.Message{{Role: "user", Content: "Remember the previous marks."}, {Role: "assistant", Content: "I remember."}}
	send := func(window int) llm.ChatRequest {
		t.Helper()
		p := &scriptedProvider{responses: []string{`{"action":"none","edits":[],"reply":"Still playing."}`}}
		s := Service{Provider: p, MotionContext: &state, Capabilities: &caps, ReasoningMode: "off", MaxTokens: 512, PromptBudget: PromptBudgetSettings{ContextSize: window}}
		if _, err := s.Complete(t.Context(), Request{History: history, Message: "What is playing?"}, nil); err != nil {
			t.Fatal(err)
		}
		return p.requests[0]
	}
	wide := send(32768)
	if !wide.CompactJSON || len(wide.Messages) != 4 {
		t.Fatalf("wide request compact=%t messages=%d", wide.CompactJSON, len(wide.Messages))
	}
	_, b, _ := llm.BudgetChatRequest(wide, 32768)
	window := b.InputBytes + wide.MaxTokens + 2048 + len(wide.JSONSchema) - 1
	narrow := send(window)
	admitted, b, err := llm.BudgetChatRequest(narrow, window)
	if err != nil || narrow.CompactJSON || b.HistoryMessagesDropped != 0 || admitted.Messages[1] != history[0] {
		t.Fatalf("optional examples displaced history: %+v %v", b, err)
	}
}

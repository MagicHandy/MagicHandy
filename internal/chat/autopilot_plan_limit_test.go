package chat

import (
	"context"
	"testing"
)

// Every hosted autonomous motion draft is bounded, at each tier and for
// native tempo. Local inference and Autopilot speech keep no bound.
func TestHostedAutonomousPlansAreBoundedAtEveryTier(t *testing.T) {
	limit := func(caps Capabilities, state MotionContext, kind AutopilotKind, reply string) int {
		t.Helper()
		stub := &scriptedProvider{responses: []string{reply}}
		service := AutopilotService{Provider: stub, Model: "hosted-test", MotionContext: &state, Capabilities: caps}
		_, _ = service.Complete(context.Background(), kind, Request{Message: "continue"})
		if len(stub.requests) == 0 {
			t.Fatal("no provider request")
		}
		return stub.requests[0].StructuredOutputByteLimit
	}
	score := DefaultLayeredScore(30)
	layered := MotionContext{Running: true, MotionMode: MotionModeLayered, Layered: &score}
	tempo := MotionContext{Running: true, Outputs: &OutputContext{Strokers: 1, PaceOnly: 1, Tempo: &TempoContext{Leads: true, Ready: true}}}
	const edits, hold = `{"edits":[],"reply":"ok"}`, `{"intent":"hold","tempo":null,"air_steps":null,"next":"normal"}`
	for name, tc := range map[string]struct {
		caps  Capabilities
		state MotionContext
		kind  AutopilotKind
		reply string
		want  int
	}{
		"hosted Intermediate": {Capabilities{Motion: true, MotionMode: MotionModeLayered, IntermediateMotion: true}, layered, AutopilotKindMotion, edits, autonomousPlanByteLimit},
		"hosted Advanced":     {Capabilities{Motion: true, MotionMode: MotionModeLayered, AdvancedMotion: true}, layered, AutopilotKindMotion, edits, autonomousPlanByteLimit},
		"hosted native tempo": {Capabilities{Motion: true, MotionMode: MotionModeLayered, AdvancedMotion: true, PreserveConversationText: true}, tempo, AutopilotKindMotion, hold, autonomousPlanByteLimit},
		"local Intermediate":  {Capabilities{Motion: true, MotionMode: MotionModeLayered, IntermediateMotion: true, LocalInference: true}, layered, AutopilotKindMotion, edits, 0},
		"local native tempo":  {Capabilities{Motion: true, MotionMode: MotionModeLayered, AdvancedMotion: true, LocalInference: true}, tempo, AutopilotKindMotion, hold, 0},
	} {
		if got := limit(tc.caps, tc.state, tc.kind, tc.reply); got != tc.want {
			t.Errorf("%s: limit %d, want %d", name, got, tc.want)
		}
	}
}

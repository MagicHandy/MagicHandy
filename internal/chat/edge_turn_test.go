package chat

import (
	"encoding/json"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/llm"
)

func TestEdgeEntryIsAnExclusiveCurrentAction(t *testing.T) {
	s := Service{EdgeHold: &LiveEdgeContext{EntryOnly: true, State: "ordinary", NextFeedback: true}}
	const message = "Make the next hold 18 percent."
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{`{"edge_action":"moving_hold","reply":"Holding."}`, "moving_hold"},
		{`{"edge_action":"next_note","reply":"For next time.","future":"holding_pace","next_pace":18,"quote":"next hold 18 percent"}`, "keep"},
		{`{"reply":"I heard you.","explanation":{"edge_action":"hold_still"}}`, "ordinary"},
		{`{"edge_action":"moving_hold","reply":"Holding.","future":null}`, ""},
		{`{"edge_action":"next_note","future":"none","quote":"","next_pace":0,"reply":"Saved."}`, ""},
		{`{"edge_action":"next_note","future":"duration","quote":"next hold 18 percent","reply":"Saved."}`, ""},
		{`{"edge_action":"next_note","future":"holding_pace","next_pace":18,"quote":"other conversation","reply":"Saved."}`, ""},
		{`{"edge_action":"hold_still","reply":"Holding.","motion":{"action":"start"}}`, ""},
	} {
		result, err := s.readEdgeEntry(tc.raw, message, nil)
		switch tc.want {
		case "ordinary":
			if result != nil || err != nil {
				t.Fatal(tc.raw, result, err)
			}
		case "":
			if err == nil || result == nil || !result.Malformed || result.Edge != nil {
				t.Fatal(tc.raw, result, err)
			}
		default:
			if err != nil || result == nil || result.Edge == nil || result.Edge.Choice != tc.want {
				t.Fatal(tc.raw, result, err)
			}
		}
	}
}

func TestDynamicEdgeControlRequiresOneValidatedDecision(t *testing.T) {
	const tune = `{"choice":"tune","pace":32,"future":"none","next_pace":0,"quote":""}`
	for _, tc := range []struct {
		name, response string
		ok             bool
	}{
		{"tune", `{"edge":` + tune + `,"response":{"reply":"Holding at 32%."}}`, true},
		{"missing decision", `{"reply":"Holding at 32%."}`, false},
		{"incomplete decision", `{"edge":{"choice":"tune","pace":32},"response":{"reply":"Holding."}}`, false},
		{"two outputs", `{"edge":` + tune + `,"response":{"reply":"Holding.","motion":{"action":"stop"}}}`, false},
		{"out of range", `{"edge":{"choice":"tune","pace":88,"future":"none","next_pace":0,"quote":""},"response":{"reply":"Done."}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &scriptedProvider{responses: []string{tc.response}}
			caps := FullCapabilities()
			caps.MotionMode = MotionModeDynamic
			s := Service{Provider: provider, Capabilities: &caps, EdgeHold: &LiveEdgeContext{State: "moving", Pace: 25, Minimum: 10, Maximum: 70}}
			result, err := s.Complete(t.Context(), Request{Message: "Make the current hold 32 percent."}, nil)
			if len(provider.requests) != 1 || !json.Valid(provider.requests[0].JSONSchema) {
				t.Fatal("missing scoped decision grammar")
			}
			if (err == nil) != tc.ok || result.Repaired || (result.Edge != nil) != tc.ok {
				t.Fatal(result, err)
			}
		})
	}
}

func TestEdgeArchiveAnswerKeepsItsOwnTextOnlyContract(t *testing.T) {
	base := &scriptedProvider{responses: []string{`{"facts":[]}`}}
	p := &edgeTurnProvider{Provider: base, state: &LiveEdgeContext{State: "moving"}, decision: &EdgeInstruction{Choice: "keep", Future: "none"}}
	readback := llm.ChatRequest{HistoryStage: llm.HistoryAnswer, JSONSchema: json.RawMessage(`{"type":"object"}`)}
	if _, err := p.StreamChat(t.Context(), readback, nil); err != nil {
		t.Fatal(err)
	}
	if string(base.requests[0].JSONSchema) != string(readback.JSONSchema) || p.decision.Choice != "keep" {
		t.Fatal(base.requests)
	}
}

func TestAdvancedLibraryExactPacePreservesOtherAxes(t *testing.T) {
	caps := FullCapabilities()
	caps.AdvancedMotion = true
	state := &MotionContext{Running: true, SpeedPercent: 80, SpeedMinPercent: 1, SpeedMaxPercent: 100, Area: "full"}
	s := Service{Capabilities: &caps, MotionContext: state}
	const raw = `{"reply":"64%.","motion":{"action":"target","speed_percent":64,"area":"shaft"}}`
	result, err := s.parseAndValidateResponse(raw, caps, "Set the ordinary running pace to exactly 64 percent now.")
	if err != nil || result.Motion == nil || result.Motion.SpeedPercent == nil || *result.Motion.SpeedPercent != 64 || result.Motion.Area != "" {
		t.Fatal(result, err)
	}
	for _, words := range []string{"Set the pace to 64%?", "Set the pace to 39%.", `"Set the pace to 64%"`, "Next time set the pace to 64%."} {
		if matchesExplicitPatternPace(words, *result.Motion, caps, state) {
			t.Fatal(words)
		}
	}
	state.Paused = true
	if matchesExplicitPatternPace("Set the pace to 64%.", *result.Motion, caps, state) {
		t.Fatal("paused run")
	}
}

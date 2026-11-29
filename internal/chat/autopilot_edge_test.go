package chat

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/llm"
)

func TestAutopilotButtonIsExclusiveAndOrdinaryJSONSurvives(t *testing.T) {
	for _, tc := range []struct {
		name, raw, want string
		invalid         bool
	}{
		{"edge", `{"edge_action":"moving_hold"}`, EdgeNow, false},
		{"pause", `{"edge_action":"hold_still"}`, EdgePause, false},
		{"mixed", `{"edge_action":"hold_still","motion":{"action":"start"}}`, "", true},
		{"unknown", `{"edge_action":"resume"}`, "", true},
		{"ordinary", `{"intent":"keep current"}`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := &scriptedProvider{responses: []string{tc.raw}}
			p := NewAutopilotEdgeProvider(base, false)
			raw, err := p.StreamChat(t.Context(), llm.ChatRequest{Messages: []llm.Message{{Role: "system", Content: "ordinary planner"}}, JSONSchema: json.RawMessage(`{"type":"object","properties":{"intent":{"type":"string"}}}`)}, nil)
			if p.Selected != tc.want || len(base.requests) != 1 || !json.Valid(base.requests[0].JSONSchema) {
				t.Fatal(err, p.Selected)
			}
			if tc.invalid {
				var inert interface{ HoldMotion() bool }
				if !errors.As(err, &inert) || !inert.HoldMotion() {
					t.Fatal(err)
				}
				return
			}
			if tc.want == "" && (err != nil || raw != tc.raw) {
				t.Fatal(raw, err)
			}
		})
	}
}

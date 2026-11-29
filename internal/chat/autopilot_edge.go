package chat

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/llm"
)

// EdgeNow and EdgePause are the two reversible live button actions.
const (
	EdgeNow   = "moving_hold"
	EdgePause = "hold_still"
)

const autopilotEdgeSchema = `{"type":"object","additionalProperties":false,"required":["edge_action"],"properties":{"edge_action":{"type":"string","enum":["moving_hold","hold_still"]}}}`
const ordinaryAutopilotJSON = `{"type":"object","properties":{"response_json":{"type":"string","minLength":2}},"required":["response_json"],"additionalProperties":false}`

var errAutopilotButtonSelected = errors.New("autopilot selected a live hold control")

// An invalid button proposal must never turn into a random fallback movement.
type invalidAutopilotButton struct{}

func (invalidAutopilotButton) Error() string    { return "invalid autonomous Edge action" }
func (invalidAutopilotButton) HoldMotion() bool { return true }

// AutopilotEdgeProvider offers a reversible action as an exclusive alternative
// on the first motion proposal only. The caller validates current authority.
type AutopilotEdgeProvider struct {
	llm.Provider
	Selected   string
	asked      bool
	objectRoot bool
}

// NewAutopilotEdgeProvider enables the exclusive optional button for one motion decision.
func NewAutopilotEdgeProvider(p llm.Provider, objectRoot bool) *AutopilotEdgeProvider {
	return &AutopilotEdgeProvider{Provider: p, objectRoot: objectRoot}
}

// StreamChat preserves ordinary planning and exposes only a complete, exclusive button choice.
func (p *AutopilotEdgeProvider) StreamChat(ctx context.Context, r llm.ChatRequest, delta func(string) error) (string, error) {
	if p.Selected != "" {
		return "", errAutopilotButtonSelected
	}
	if p.asked || len(r.Messages) == 0 {
		return p.Provider.StreamChat(ctx, r, delta)
	}
	p.asked = true
	r.Messages = slices.Clone(r.Messages)
	r.Messages[0].Content += "\nThe person enabled autonomous Edge controls for this running movement. As an alternative to ordinary planning, you may press Edge now for a gentler MOVING hold, or Pause for complete stillness until the person explicitly resumes. Choose one only when warranted by the current context, a standing request or a clear opportunity for relief. A scheduler hold simply continues the present movement. Historical quotes alone do not direct a new action. Return only {\"edge_action\":\"moving_hold\"} or {\"edge_action\":\"hold_still\"} to press a button. Otherwise use the normal planning contract."
	dynamic := len(r.JSONSchema) == 0
	if dynamic {
		r.JSONSchema = json.RawMessage(ordinaryAutopilotJSON)
		r.Messages[0].Content += " For an ordinary plan, put the complete original JSON in response_json as a JSON string."
	}
	r.JSONSchema = withResponseChoices(r.JSONSchema, p.objectRoot, json.RawMessage(autopilotEdgeSchema))
	raw, err := p.Provider.StreamChat(ctx, r, nil)
	if err != nil {
		return raw, err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &fields) == nil {
		if selected, ok := fields["edge_action"]; ok {
			var action string
			if len(fields) != 1 || json.Unmarshal(selected, &action) != nil || action != EdgeNow && action != EdgePause {
				return "", invalidAutopilotButton{}
			}
			p.Selected = action
			return "", errAutopilotButtonSelected
		}
		if dynamic {
			var original string
			if len(fields) != 1 || json.Unmarshal(fields["response_json"], &original) != nil || !json.Valid([]byte(original)) {
				return "", errors.New("invalid ordinary autonomous plan")
			}
			raw = original
		}
	} else if strings.Contains(raw, `"edge_action"`) {
		return "", invalidAutopilotButton{}
	}
	if delta != nil {
		if err := delta(raw); err != nil {
			return "", err
		}
	}
	return raw, nil
}

package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// EdgeContext describes the mechanical state at a button press. Optional
// same-chat observations and remarks are supplied separately to EdgeService.
type EdgeContext struct {
	RecentAdjustments []motion.EdgePaceSample `json:"recent_button_adjustments_newest_first,omitempty"`
	TempoOnly         bool                    `json:"tempo_only,omitempty"`
	PreviousSpeed     int                     `json:"previous_speed_percent"`
	HoldingSpeed      int                     `json:"holding_speed_percent"`
	SpeedMin          int                     `json:"speed_min_percent"`
	SpeedMax          int                     `json:"resume_speed_max_percent"`
	RangeMin          int                     `json:"holding_range_min_percent"`
	RangeMax          int                     `json:"holding_range_max_percent"`
}

// EdgePlan is the bounded result of one holding-plan request.
type EdgePlan struct {
	HoldSeconds int    `json:"hold_seconds"`
	ResumeSpeed int    `json:"resume_speed_percent"`
	ResumeStyle string `json:"resume_style"`
}

// EdgeService uses a compact technical contract only after Edge is pressed.
type EdgeService struct {
	Provider              llm.Provider
	Model                 string
	ReasoningMode         string
	MaxTokens             int
	ReasoningBudgetTokens int
	Feedback              *EdgeFeedback
}

const edgePurpose = "The person pressed Edge to request a slow, gentle holding interval as a counterpoint to the current motion."

func (state *MotionContext) edgeInstructions() string {
	if state == nil || state.RecentEdge == nil {
		return ""
	}
	edge, _ := json.Marshal(state.RecentEdge)
	if state.RecentEdge.Active == "" {
		guide := "The selected planner uses mechanical state only. Do not promise it will use feedback."
		if state.EdgePlannerReadsFeedback {
			guide = "Feedback explicitly about the NEXT press applies only to that press."
		}
		return "Historical Edge record: " + string(edge) + ". The earlier plan may have ended early. Interpret fresh requests against the current live motion. " + guide
	}
	if !state.EdgePlannerReadsFeedback {
		return "The button has already acted. Its recorded settings are " + string(edge) + ". Use these facts for read-back. The selected planner uses mechanical state only. Acknowledge feedback without promising it will be applied to the next press. Change current motion only on an explicit request."
	}
	return "The button has already acted. Its recorded settings are " + string(edge) + ". When the user gives feedback for the NEXT press, use no current motion action and acknowledge in the future tense, for example: ‘I'll give you more time to settle next time.’ Never claim that feedback just changed playback. Follow a separate explicit request about current motion normally."
}

func edgeMessages(state EdgeContext, purpose string) []llm.Message {
	encoded, _ := json.Marshal(state)
	messages := []llm.Message{
		{Role: "system", Content: `You plan mechanical motion for an adult device. A gentle holding pattern is already running; do not issue device commands or dialogue. Choose how long to keep it and how Autopilot should return. Respect the explicit request for relief: allow time to settle and use a measured return, not a sudden escalation. The saved minimum remains a hard bound. Return JSON only: {"hold_seconds":integer 8..180,"resume_speed_percent":integer within speed_min_percent..resume_speed_max_percent,"resume_style":"previous" or "gentle"}. "previous" returns to the prior geometry at your chosen pace; "gentle" keeps the soft holding geometry at your chosen pace for the next stretch. Autopilot reconsiders after that stretch. Choose for this state; no fixed favourite duration or pace is required.`},
		{Role: "user", Content: purpose + "\nCurrent mechanical state: " + string(encoded)},
	}
	if state.TempoOnly {
		messages[0].Content = `A VacuGlide is already holding a low motor tempo after the person pressed Edge. It makes its own strokes; there is no position or geometry control. Plan how long to hold and how Autopilot should return, without dialogue or device commands. Return JSON only: {"hold_seconds":integer 8..180,"resume_speed_percent":integer within speed_min_percent..resume_speed_max_percent,"resume_style":"previous" or "gentle"}. "previous" restarts the exact saved tempo plan, including its own levels and variation; resume_speed_percent is unused for that choice. "gentle" uses your chosen resume_speed_percent as a steady tempo for the next stretch. Levels are relative to the user's saved motor range. Changes blend in through the engine. Allow time to settle and choose a measured return suited to the current state; no fixed favourite duration or tempo is required.`
	}
	return messages
}

// Complete makes one request; refusal or invalid output never triggers a retry.
func (s EdgeService) Complete(ctx context.Context, state EdgeContext) (EdgePlan, string, error) {
	return s.complete(ctx, state, edgePurpose)
}

func (s EdgeService) complete(ctx context.Context, state EdgeContext, purpose string) (EdgePlan, string, error) {
	properties := map[string]any{
		"hold_seconds":         map[string]any{"type": "integer", "minimum": 8, "maximum": 180},
		"resume_speed_percent": map[string]any{"type": "integer", "minimum": state.SpeedMin, "maximum": state.SpeedMax},
		"resume_style":         map[string]any{"type": "string", "enum": []string{"previous", "gentle"}},
	}
	required := []string{"hold_seconds", "resume_speed_percent", "resume_style"}
	messages := edgeMessages(state, purpose)
	if len(state.RecentAdjustments) > 0 {
		messages[0].Content += " Recent Gentler and Faster presses are directional feedback. Consider them alongside this new hold and any explicit request. Choose fresh timing and a return suited to this press."
	}
	feedback := s.Feedback
	if feedback != nil && len(feedback.Remarks) > 0 {
		previous, _ := json.Marshal(feedback.Observation)
		var quoted strings.Builder
		for _, line := range feedback.Remarks {
			encoded, _ := json.Marshal(line)
			quoted.WriteString("\n- ")
			quoted.Write(encoded)
		}
		messages[0].Content += " Use the latest applicable human request for the next Edge, including exact seconds and return pace within current bounds. A close call may warrant more settling time or a gentler return. The earlier plan was proposed, and may have ended early. Use your judgment for this press."
		if feedback.Observation.Kind != "" {
			messages[1].Content += "\nEarlier button record: " + string(previous)
		}
		messages[1].Content += "\nQuoted human remarks, oldest to newest:" + quoted.String()
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": properties})
	limit := s.MaxTokens
	if limit <= 0 {
		limit = 192
	}
	raw, err := s.Provider.StreamChat(ctx, llm.ChatRequest{Model: s.Model, Messages: messages, JSONSchema: schema,
		MaxTokens: limit, ReasoningMode: s.ReasoningMode, ReasoningBudgetTokens: s.ReasoningBudgetTokens, Temperature: 0.6}, nil)
	if err != nil {
		return EdgePlan{}, raw, err
	}
	var plan EdgePlan
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return EdgePlan{}, raw, fmt.Errorf("invalid holding plan: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return EdgePlan{}, raw, errors.New("holding plan must contain exactly one JSON object")
	}
	if plan.HoldSeconds < 8 || plan.HoldSeconds > 180 || plan.ResumeSpeed < state.SpeedMin || plan.ResumeSpeed > state.SpeedMax || (plan.ResumeStyle != "previous" && plan.ResumeStyle != "gentle") {
		return EdgePlan{}, raw, errors.New("holding plan exceeds the requested bounds")
	}
	return plan, raw, nil
}

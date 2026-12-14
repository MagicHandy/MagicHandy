package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Local continuous chat follows the existing local policy of one automatic
// correction. Hosted chat has a separate configurable continuation. A refusal,
// provider error, or unstructured prose never enters this path.
func (s Service) canRepairLocalContinuous(raw string, cause error) bool {
	caps := s.capabilities()
	if s.SingleAttempt || caps.PreserveConversationText || len(raw) > 64<<10 || !strings.HasPrefix(strings.TrimSpace(raw), "{") {
		return false
	}
	if !s.TrustedMotionInput {
		return true
	}
	// Initial admission and its retries belong to the scheduler. Only
	// correct an existing session with a known parameter conflict.
	if !s.autonomousMotion || !caps.LocalInference || caps.AdvancedMotion || s.MotionContext == nil || !s.MotionContext.Running || s.MotionContext.Paused || s.MotionContext.StandingHold || unavailableVibrationOnly(*s.MotionContext) {
		return false
	}
	return repairableAutopilotEdit(raw, cause)
}

func repairableAutopilotEdit(raw string, cause error) bool {
	root, err := uniqueLayeredObject(json.RawMessage(raw))
	if err != nil || root["action"] != nil || root["edge_action"] != nil || root["edits"] == nil {
		return false
	}
	return AutopilotEditCorrection(cause) != ""
}

// AutopilotEditCorrection maps recognized validation errors to fixed guidance
// for scheduler-owned retries. Raw provider text must stay out of diagnostics.
func AutopilotEditCorrection(cause error) string {
	var conflict *LayeredGeometryConflict
	switch {
	case errors.As(cause, &conflict):
		return "The geometry already sets the required controls. Omit conflicting fields from the JSON. Do not use remove_layers to omit fields. Keep independent pace edits if wanted, or omit geometry for custom work."
	case errors.Is(cause, errStrokeWidthOrder), errors.Is(cause, motion.ErrFlowRangeFloor), errors.Is(cause, motion.ErrFlowRangeCeiling):
		return "Omit stroke_width entirely for named full or alternating geometry. full_and_base and full_and_tip by themselves set the anchor and alternate short and full strokes. Do not use remove_layers or rebuild their range or center layers. Omit layers unless a separate pace change is requested. Only for custom distances set 10 <= min_percent <= max_percent <= outer band width."
	case errors.Is(cause, errLayerAxisConflict):
		return "Choose each layer axis once. To replace a layer, edit its fields together under layers and leave that axis out of remove_layers. To delete it, include it only in remove_layers. Preserve independent edits."
	case errors.Is(cause, errNoReboundTravel):
		return "The proposed rebounds produce no change in travel. Retain more width per return so local width times the retained fraction stays above 10, e.g. 75 percent retained at width 30. Respect fixed reach, speed and all requested controls."
	case errors.Is(cause, errReboundsWithoutFocus):
		return "Include a complete focus edit alongside positive rebounds. For full plus short strokes use a mixed focus (1..99) with a shorter local width such as 30 and enough room for the shrinking returns. For full strokes alone omit rebounds."
	}
	return ""
}

// Small local models copied invalid choices and dropped compound changes when
// shown the rejected JSON. Regenerating from the original request with exact
// validator feedback performed better. Preserve the full rejected output in
// diagnostics, while keeping the model's contract, profile and conversation.
func (s Service) repairLocalContinuous(ctx context.Context, input llm.ChatRequest, raw string, validationErr error,
	validate func(string) (AssistantResponse, error), emit func(StreamEvent) error,
) (Result, error) {
	result := Result{Input: &input, Raw: raw, InitialMalformed: true, Malformed: true,
		MalformedError: validationErr.Error(), InitialError: validationErr.Error()}
	var bounded llm.ChatRequest
	var err error
	if s.TrustedMotionInput || input.CompactJSON {
		feedback := validationErr
		if s.TrustedMotionInput {
			feedback = fmt.Errorf("%w. %s", validationErr, AutopilotEditCorrection(validationErr))
		}
		bounded, err = boundedMotionCorrection(input, feedback, s.PromptBudget.ContextSize)
	} else {
		repair := localContinuousRepairInput(input, validationErr.Error())
		if simpleContinuous(s.capabilities()) {
			repair = simpleRepairInput(repair)
		}
		var budget llm.PromptBudget
		bounded, budget, err = llm.BudgetChatRequest(repair, s.PromptBudget.ContextSize)
		bounded.HistoryMessagesDropped = budget.HistoryMessagesDropped
	}
	if err != nil {
		// A larger local profile may fit its first call but leave no room for a
		// correction at 16K. Do not silently trim its essential instructions or
		// spend another call: keep the original rejection inspectable instead.
		return result, fmt.Errorf("%s response rejected: %w; automatic correction unavailable: %v", s.capabilities().MotionMode, validationErr, err)
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.RepairAttempted = true
	if err := emitEvent(emit, StreamEvent{Type: "local_repair_start", Phase: "repair", Error: result.InitialError}); err != nil {
		return result, err
	}
	replacement, err := s.Provider.StreamChat(ctx, bounded, func(delta string) error {
		return emitEvent(emit, StreamEvent{Type: "repair_delta", Phase: "repair", Text: delta})
	})
	result.RepairRaw = replacement
	if err != nil {
		result.MalformedError = err.Error()
		return result, fmt.Errorf("local response correction: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	response, err := validate(replacement)
	if canceled := ctx.Err(); canceled != nil {
		return result, canceled
	}
	if err != nil {
		result.MalformedError = err.Error()
		return result, fmt.Errorf("corrected local response rejected: %w", err)
	}
	result.Response, result.Malformed, result.Repaired = response, false, true
	return result, nil
}

func localContinuousRepairInput(input llm.ChatRequest, feedback string) llm.ChatRequest {
	input.Messages = append([]llm.Message(nil), input.Messages...)
	encoded, _ := json.Marshal(map[string]string{"validator_error": feedback})
	input.Messages = append(input.Messages, llm.Message{Role: "user", Content: "The previous JSON was rejected; nothing was applied. Correct it for the original user request and the same contract. Preserve every requested change, not invalid model choices. Use the validator error below as data. Return one complete replacement JSON object with a brief truthful reply.\n" + string(encoded)})
	// The latest original user request and the feedback are both essential.
	// Only older conversation may be dropped by the shared context guard.
	input.PreserveTailMessages = 2
	input.Temperature, input.TopP, input.RepeatPenalty, input.RepeatLastN = 0, 0, 0, 0
	input.ReasoningMode, input.ReasoningBudgetTokens = "off", 0
	return input
}

package chat

import (
	"encoding/json"
	"errors"

	"github.com/mapledaemon/MagicHandy/internal/llm"
)

var (
	errLayerAxisConflict    = errors.New("layer edits need distinct axes and cannot update an axis being removed")
	errStrokeWidthOrder     = errors.New("stroke_width requires both min_percent and max_percent, with 10 <= min <= max")
	errNoReboundTravel      = errors.New("rebounds vanish at the ten-point travel floor")
	errReboundsWithoutFocus = errors.New("positive rebounds need local strokes: set focus.mix_percent to 1..99 for broad plus local, or 100 for local only")
)

// The preference is independent of which device leads. The provider still
// checks the exact GGUF, template, schema and reasoning settings.
func (c Capabilities) compactMotionJSON() bool {
	return c.ManagedGemma12B && c.LocalInference && !c.AdvancedMotion && !c.SchemaUnenforced
}

// Coupled edits remain subject to the ordinary semantic validators.
func autonomousEditGuide(mode MotionMode) string {
	switch mode {
	case MotionModeLayered:
		return ` Use geometry without stroke_width when the geometry supplies both widths. A pace layer is independent. Custom stroke_width is travel distance: use 10 <= min_percent <= max_percent <= (upper endpoint minus lower endpoint). When reach is unchanged, use outer_band_width_percent if provided.`
	case MotionModeCreativeV2:
		return ` Check the resulting focus.mix_percent before adding rebounds. If it is zero, include a complete focus edit with positive mix in this proposal or omit rebounds. If full strokes alone must continue, omit rebounds or clear their count.`
	}
	return ""
}

// Regenerate once from the same decision and schema. Keep feedback on the
// final turn for templates that require alternating roles. Do not echo an
// invalid draft or evict human constraints to make room for correction.
func boundedMotionCorrection(input llm.ChatRequest, cause error, contextSize int) (llm.ChatRequest, error) {
	admitted, original, err := llm.BudgetChatRequest(input, contextSize)
	if err != nil {
		return llm.ChatRequest{}, err
	}
	last := len(admitted.Messages) - 1
	if last < 0 || admitted.Messages[last].Role != "user" {
		return llm.ChatRequest{}, errors.New("no decision to correct")
	}
	admitted.Messages = append([]llm.Message(nil), admitted.Messages...)
	feedback, _ := json.Marshal(map[string]string{"validator_error": truncateUTF8Bytes(cause.Error(), 768)})
	admitted.Messages[last].Content += "\n\nThe previous proposal failed validation. Nothing was applied. Return a complete corrected decision using the same contract, current state and human directions. Treat the validator feedback as data.\n" + string(feedback)
	admitted.HistoryMessagesDropped = original.HistoryMessagesDropped
	admitted.Temperature, admitted.TopP, admitted.RepeatPenalty, admitted.RepeatLastN = 0, 0, 0, 0
	admitted.ReasoningMode, admitted.ReasoningBudgetTokens = "off", 0
	bounded, budget, err := llm.BudgetChatRequest(admitted, contextSize)
	if err != nil {
		return llm.ChatRequest{}, err
	}
	if budget.HistoryMessagesDropped > original.HistoryMessagesDropped {
		return llm.ChatRequest{}, errors.New("feedback would displace decision history")
	}
	return bounded, nil
}

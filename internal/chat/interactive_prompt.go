package chat

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

// ComposeInteractivePrompt includes the lifecycle contract used by live chat.
// Autonomous planning and experimental Lab prompts intentionally use their own
// authority; they must not acquire interactive start permission from this path.
func ComposeInteractivePrompt(set PromptSet, memories []string, patterns []PatternChoice, capabilities Capabilities, state *MotionContext, conversation *ConversationContext, budget ...PromptBudgetSettings) PromptComposition {
	capabilities = capabilities.forInteractiveDialect(set.ID, state)
	return composeInteractivePrompt(set, memories, patterns, capabilities, state, conversation, nil, budget...)
}

func composeInteractivePrompt(set PromptSet, memories []string, patterns []PatternChoice, caps Capabilities, state *MotionContext, conversation *ConversationContext, schema json.RawMessage, budget ...PromptBudgetSettings) PromptComposition {
	full := buildInteractivePrompt(set, memories, patterns, caps, state, conversation, budget...)
	if len(budget) == 0 || !caps.LocalInference || caps.MotionMode != MotionModeLayered || !caps.usesGroupedLayeredEdits() ||
		state == nil || !ordinaryPositionChat(*state) || !caps.Motion || promptLocaleForID(set.ID) != promptLocaleEnglish {
		return full
	}
	if schema == nil {
		schema = interactiveResponseSchema(patterns, caps, state)
	}
	options := budget[0]
	limit := llm.PromptInputByteLimit(options.ContextSize, options.MaxOutputTokens, options.ReasoningBudgetTokens, len(schema))
	// Reserve one complete user turn and the two message wrappers. The
	// transport applies the final admission check to the actual request.
	if full.Bytes+maxUserMessageBytes+128 <= limit {
		return full
	}
	caps.boundRequestTimeline = true
	caps.compactGroupedReference = caps.groupedSimpleLayered
	return buildInteractivePrompt(set, memories, patterns, caps, state, conversation, budget...)
}

func buildInteractivePrompt(set PromptSet, memories []string, patterns []PatternChoice, capabilities Capabilities, state *MotionContext, conversation *ConversationContext, budget ...PromptBudgetSettings) PromptComposition {
	composition := ComposePrompt(set, memories, patterns, capabilities, state, conversation, budget...)
	if !capabilities.Motion || (capabilities.MotionMode != MotionModeCreativeV2 && capabilities.MotionMode != MotionModeLayered) {
		return composition
	}
	current := MotionContext{MotionMode: capabilities.MotionMode}
	if state != nil {
		current = *state
	}
	sections := make([]PromptSection, 0, len(composition.Sections)+1)
	for _, section := range composition.Sections {
		if section.ID == "response_contract" {
			section.Text = interactiveContractText(section.Text, capabilities, current)
			section.Characters = utf8.RuneCountInString(section.Text)
			section.Bytes = len(section.Text)
		}
		if capabilities.reuseMotionPrefix && section.ID == "motion_context" {
			// Keep the examples and lifecycle rules in the reusable prefix.
			// The live score and final guard stay next to the conversation.
			sections = appendPromptSection(sections, "planning_reference", "Planning reference", labPlanningContextGuide+positionChatGuide)
			sections = appendLiveAction(sections, capabilities, current, true)
			sections = appendPromptSection(sections, "edit_guide", "Edit guidance", cachedEditGuide(capabilities, current))
		}
		if section.ID == "output_guard" && !capabilities.reuseMotionPrefix {
			sections = appendLiveAction(sections, capabilities, current, state != nil)
		}
		sections = append(sections, section)
	}
	if guide := simpleInteractiveGuideForLocale(capabilities, current, promptLocaleForID(set.ID)); guide != "" {
		sections = appendPromptSection(sections, "simple_edit_check", "Simple motion edits", guide)
	}
	texts := make([]string, 0, len(sections))
	for _, section := range sections {
		texts = append(texts, section.Text)
	}
	composition.Sections = sections
	composition.Prompt = strings.Join(texts, "\n\n")
	composition.Characters = utf8.RuneCountInString(composition.Prompt)
	composition.Bytes = len(composition.Prompt)
	return composition
}

func appendLiveAction(sections []PromptSection, capabilities Capabilities, current MotionContext, hasState bool) []PromptSection {
	sections = appendPromptSection(sections, "live_action", "Live chat action", liveActionGuide(capabilities, current))
	if !capabilities.AdvancedMotion && capabilities.MotionMode == MotionModeLayered && hasState && !current.Running && !current.Paused {
		sections = appendPromptSection(sections, "local_start_intent", "Stopped motion intent", localStoppedIntentGuide)
	}
	return sections
}

func interactiveContractText(contract string, caps Capabilities, state MotionContext) string {
	if caps.compactGroupedReference {
		// The compact contract already describes live grouped edits. Ordinary
		// chat adds the bounded-range example beside the user's request.
		return contract
	}
	contract = continuousInteractiveContract(contract, state)
	if caps.MotionMode == MotionModeLayered && caps.usesGroupedLayeredEdits() {
		return intermediateLayeredContract(contract)
	}
	if caps.MotionMode == MotionModeLayered && caps.AdvancedMotion {
		contract = hostedLayeredContract(contract)
		if caps.compactHostedPace {
			contract += "\n" + hostedInteractivePaceGuide(state)
		}
	}
	return contract
}

// Local stopped chat needs an explicit distinction between a performance
// request and an explanation. Keep it off active motion and autonomous prompts
// so their established small-model budget and timing are unchanged.
const localStoppedIntentGuide = `A request to perform a rhythm asks you to start it now, without another confirmation. An explanation, quoted command or future possibility asks for conversation, not a demonstration. "Give me a rolling rhythm" requests motion; "What would it feel like?" does not. Decide the action before writing the reply.`

// Experimental examples omit action. Replaying those beside a mandatory live
// action field encourages unconstrained models to copy an invalid envelope.
// Use state-valid examples without inferring authority from a returned edit.
func continuousInteractiveContract(contract string, state MotionContext) string {
	contract = continuousInteractiveExamples(contract, state)
	if state.Autopilot {
		// The constrained decoder emits required top-level fields in schema
		// order: action, edits, reply, stay_unchanged. Do not demonstrate a hold
		// field before reply. Preserve nested edit order and skip prose/templates.
		lines := strings.Split(contract, "\n")
		for i, line := range lines {
			start := strings.Index(line, `{"action":`)
			if start < 0 {
				continue
			}
			var fields map[string]json.RawMessage
			if json.Unmarshal([]byte(line[start:]), &fields) != nil || fields["reply"] == nil {
				continue
			}
			fields["stay_unchanged"] = json.RawMessage(`false`)
			// This code-owned example explicitly asks for a lasting hold.
			// It must not teach the opposite decision; no user text is matched.
			if (state.StandingHold && string(fields["action"]) == `"none"`) || string(fields["reply"]) == `"Keeping this exact score."` {
				fields["stay_unchanged"] = json.RawMessage(`true`)
			}
			encoded, _ := json.Marshal(fields)
			lines[i] = line[:start] + string(encoded)
		}
		contract = strings.Join(lines, "\n")
	}
	return contract
}

func continuousInteractiveExamples(contract string, state MotionContext) string {
	if state.Running && !state.Paused && !unavailableVibrationOnly(state) {
		// Keep the established motion examples for active local sessions. Only
		// fix their envelope; removing useful geometry examples harms smaller models.
		contract = strings.ReplaceAll(contract, `{"edits":[]`, `{"action":"none","edits":[]`)
		contract = strings.ReplaceAll(contract, `{"edits":{}`, `{"action":"none","edits":{}`)
		return strings.ReplaceAll(contract, `{"edits":`, `{"action":"update","edits":`)
	}
	_, limits := layeredContextScore(&state)
	speed := min(max(20, limits.SpeedMinPercent), limits.SpeedMaxPercent)
	if state.MotionMode == MotionModeLayered {
		contract = strings.ReplaceAll(contract, `Output {"edits":[...],"reply":"..."}.`, `Output {"action":"none|start|update","edits":[...],"reply":"..."}; choose one action permitted by the current state.`)
		if begin := strings.Index(contract, "\nExamples:"); begin >= 0 {
			if end := strings.Index(contract[begin:], "Independent refinements"); end >= 0 {
				contract = contract[:begin] + "\n\n" + contract[begin+end:]
			}
		}
		contract = strings.ReplaceAll(contract, `Output {"edits":{...},"reply":"..."}.`, `Output {"action":"none|start|update","edits":{...},"reply":"..."}; choose one action permitted by the current state.`)
	}
	if begin := strings.Index(contract, "These examples illustrate edit mechanics"); begin >= 0 {
		if end := strings.Index(contract[begin:], "Emit every requested group"); end >= 0 {
			contract = contract[:begin] + contract[begin+end:]
		}
	}
	contract = strings.ReplaceAll(contract, `Output {"edits":[...],"reply":"..."}.`, `Output {"action":"none|start|update","edits":[...],"reply":"..."}; choose one action permitted by the current state.`)
	contract = strings.ReplaceAll(contract, `Questions or ordinary conversation require edits:[].`, `Questions or ordinary conversation require action "none" and edits:[].`)
	empty := "{}"
	if state.MotionMode == MotionModeCreativeV2 {
		empty = "[]"
	}
	contract += "\n\nLive chat envelope examples (reply wording follows the selected voice):\n" +
		`A question or ordinary conversation: {"action":"none","edits":` + empty + `,"reply":"A brief answer."}`
	if unavailableVibrationOnly(state) {
		return contract + "\nThe only selected output is not ready or has zero user intensity. Only none with empty edits is permitted. Explain the backend state and the needed connection or intensity setting."
	}
	if state.Paused {
		return contract + "\nMotion is paused: only none with empty edits is permitted. The person must resume using the app."
	}
	if state.Running {
		edit := `{"speed_percent":25}`
		if state.MotionMode == MotionModeCreativeV2 {
			edit = "[" + edit + "]"
		} else {
			edit = `{"controls":` + edit + `}`
		}
		return contract + `
For a requested pace change to 25, only if 25 is inside saved limits: {"action":"update","edits":` + edit + `,"reply":"The requested pace is applied."}`
	}
	if state.MotionMode == MotionModeLayered {
		// Keep a state-valid geometry example when stopped. The generic empty
		// start example alone taught smaller models to keep the default band
		// even when the human explicitly supplied different endpoints.
		contract += fmt.Sprintf(`
For "Start full strokes from 0 to 100 at speed %d" (current band 5..95): {"action":"start","edits":{"controls":{"speed_percent":%d},"geometry":"full_slider"},"reply":"Starting full strokes between 0 and 100 at %d percent."}`, speed, speed, speed)
	} else {
		contract += fmt.Sprintf(`
For "Start full strokes from 0 to 100 at speed %d" (current band 5..95): {"action":"start","edits":[{"range":{"max_percent":100,"min_percent":0}},{"focus":{"mix_percent":0,"position_percent":50,"roam_percent":100,"width_percent":25}},{"speed_percent":%d}],"reply":"Starting full strokes between 0 and 100."}`, speed, speed)
	}
	return contract + `
For "Use the current motion again": {"action":"start","edits":` + empty + `,"reply":"Starting with the current settings."}
Apply requested edits with start. A fresh motion request can start after an earlier Stop; questions and explicitly future/settings-only requests use none.`
}

// InteractiveResponseSchema is shared by production and prompt inspection.
// A supplied prompt set selects the localized wire format. Callers without
// a prompt set use the default English contract.
func InteractiveResponseSchema(patterns []PatternChoice, capabilities Capabilities, state *MotionContext, promptID ...string) json.RawMessage {
	id := DefaultPromptSetID
	if len(promptID) > 0 {
		id = promptID[0]
	}
	return interactiveResponseSchema(patterns, capabilities.forInteractiveDialect(id, state), state)
}

func interactiveResponseSchema(patterns []PatternChoice, capabilities Capabilities, state *MotionContext) json.RawMessage {
	if !capabilities.Motion || (capabilities.MotionMode != MotionModeCreativeV2 && capabilities.MotionMode != MotionModeLayered) {
		return PatternResponseSchema(patterns, capabilities, state)
	}
	current := MotionContext{MotionMode: capabilities.MotionMode}
	if state != nil {
		current = *state
	}
	_, limits := layeredContextScore(&current)
	schema := continuousEditSchema(limits, capabilities, current)
	return withVibrationLevelSchema(withVibrationSchema(continuousActionSchema(schema, current, capabilities), capabilities, &current), capabilities, &current)
}

// Both interactive and autonomous requests use the same tier's edit grammar;
// their lifecycle and timing envelopes remain independently constrained.
func continuousEditSchema(limits config.MotionSettings, capabilities Capabilities, state MotionContext) json.RawMessage {
	var schema json.RawMessage
	if capabilities.MotionMode == MotionModeCreativeV2 {
		schema = CreativeV2ResponseSchema(limits, capabilities.MoodTracking)
	} else {
		schema = buildLayeredSchema(limits, capabilities)
	}
	schema = withRecallSchema(schema, capabilities.MotionMode, len(recallableScores(state)))
	if capabilities.MotionMode == MotionModeLayered && capabilities.usesGroupedLayeredEdits() {
		schema = groupedLayeredSchema(schema, capabilities.groupedSimpleLayered, capabilities.LocalInference)
	}
	return schema
}

func (c Capabilities) usesGroupedLayeredEdits() bool {
	return !c.AdvancedMotion && !c.compactAutopilotLayered && (c.IntermediateMotion || c.groupedSimpleLayered)
}

func (c Capabilities) canReuseMotionPrefix(promptID string, state *MotionContext) bool {
	return c.ManagedGemma12B && c.LocalInference && c.Motion && c.IntermediateMotion &&
		(c.MotionMode == MotionModeLayered || c.MotionMode == MotionModeCreativeV2) && promptLocaleForID(promptID) == promptLocaleEnglish &&
		state != nil && ordinaryPositionChat(*state) && len(state.EarlierScores) == 0 &&
		(state.Outputs == nil || (state.Outputs.Vibrator == nil && state.Outputs.PaceOnly == 0 && !state.Outputs.Coyote))
}

func (c Capabilities) forInteractiveDialect(promptID string, state *MotionContext) Capabilities {
	c.reuseMotionPrefix = c.canReuseMotionPrefix(promptID, state)
	c.groupedSimpleLayered = c.Motion && c.MotionMode == MotionModeLayered && c.LocalInference && c.SimpleMotion &&
		promptLocaleForID(promptID) == promptLocaleEnglish && (state == nil || ordinaryPositionChat(*state))
	c.compactHostedPace = c.Motion && c.MotionMode == MotionModeLayered && c.AdvancedMotion && c.PreserveConversationText && !c.LocalInference &&
		promptLocaleForID(promptID) == promptLocaleEnglish && canEditCurrentLayeredPace(state)
	return c
}

func canEditCurrentLayeredPace(state *MotionContext) bool {
	if state == nil || !state.Running || state.Paused || state.ManualRestartAvailable || !state.Layered.IsLayered() {
		return false
	}
	return state.Outputs == nil || (state.Outputs.Strokers > 0 && !paceOnlyOnly(state.Outputs))
}

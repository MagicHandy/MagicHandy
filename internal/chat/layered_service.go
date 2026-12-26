package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func layeredContextScore(state *MotionContext) (motion.FlowSpec, config.MotionSettings) {
	limits := config.DefaultSettings().Motion
	speed := 25
	if state != nil {
		if state.SpeedMinPercent > 0 {
			limits.SpeedMinPercent = state.SpeedMinPercent
		}
		if state.SpeedMaxPercent > 0 {
			limits.SpeedMaxPercent = state.SpeedMaxPercent
		}
		if state.SpeedPercent > 0 {
			speed = state.SpeedPercent
		}
		if state.Layered != nil && ((state.Layered.Gesture != nil) == (state.MotionMode == MotionModeCreativeV2)) {
			return *motion.CloneFlowSpec(state.Layered), limits
		}
	}
	if state != nil && state.MotionMode == MotionModeCreativeV2 {
		return FreshCreativeV2Score(max(limits.SpeedMinPercent, min(speed, limits.SpeedMaxPercent))), limits
	}
	return FreshLayeredScore(max(limits.SpeedMinPercent, min(speed, limits.SpeedMaxPercent))), limits
}

const positionChatGuide = "A stopped device starts only for a direct motion request; a paused device cannot be resumed by model edits. Ordinary conversation and questions require reply only."

func presentedContinuousScore(score motion.FlowSpec, mode MotionMode, capabilities Capabilities) any {
	var scoreContext any = layeredScoreContext(score, capabilities.AdvancedMotion)
	if mode == MotionModeCreativeV2 {
		scoreContext = creativeV2ScoreContext(score)
	} else if capabilities.usesGroupedLayeredEdits() {
		scoreContext = intermediateLayeredScoreContext(score)
	}
	if mode == MotionModeLayered && !capabilities.AdvancedMotion && !capabilities.DirectionalPace && score.DirectionalPace != nil {
		// A tier switch preserves playing motion. Describe inherited timing
		// honestly without advertising an edit unsupported by the selected tier.
		fields := scoreContext.(map[string]any)
		delete(fields, "directional_pace")
		fields["authored_directional_pace_read_only"] = score.DirectionalPace
	}
	return scoreContext
}

func layeredContextInstructions(state MotionContext, capabilities Capabilities) string {
	omitted := 0
	if capabilities.boundRequestTimeline {
		before := len(state.UserRequests)
		state = state.withBoundedRequestTimeline(1024)
		omitted = before - len(state.UserRequests)
	}
	score, limits := layeredContextScore(&state)
	scoreContext := presentedContinuousScore(score, state.MotionMode, capabilities)
	context := map[string]any{
		"current_score": scoreContext, "running": state.Running, "paused": state.Paused,
		"saved_limits":                      map[string]int{"speed_min_percent": limits.SpeedMinPercent, "speed_max_percent": limits.SpeedMaxPercent},
		"engine_envelope":                   state.Envelope,
		"recent_user_requests_oldest_first": timedUserRequests(state),
	}
	if capabilities.autopilotPrefix != "" && state.MotionMode == MotionModeLayered {
		// A coordinate is not a distance. Avoid making a small model
		// subtract the endpoints to decide whether a width fits.
		context["outer_band_width_percent"] = score.MaxPercent - score.MinPercent
	}
	if omitted > 0 {
		context["older_request_copies_omitted"] = omitted
	}
	if state.Autopilot {
		context["autopilot"] = "composing between chat turns"
		if state.StandingHold {
			context["autopilot"] = "holding the motion unchanged at the user's request"
		}
	}
	recall := ""
	if state.Running && state.PreviousFlowSpeedPercent > 0 {
		context["previous_distinct_overall_speed_percent"] = state.PreviousFlowSpeedPercent
	}
	if earlier := recallableScores(state); len(earlier) > 0 {
		context["earlier_scores"] = earlierScoresContext(earlier, state, capabilities.AdvancedMotion)
		recall = earlierScoresGuide + "\n"
	}
	encoded, _ := json.Marshal(context)
	snapshot := "Authoritative continuous motion state, refreshed for this turn:\n" + string(encoded)
	if capabilities.reuseMotionPrefix || capabilities.autopilotPrefix != "" {
		return snapshot
	}
	closing := positionChatGuide
	if sceneMotion(capabilities) {
		// A scene's reactions are motion feedback for hosted models (hostedSceneGuide).
		closing = "A stopped device starts only when the person asks for motion or invites you to begin, never for a reaction to earlier motion; a paused device cannot be resumed by model edits. Questions and talk that is not about the motion require reply only."
	}
	text := snapshot + "\n" + labPlanningContextGuide + recall + closing
	if capabilities.AdvancedMotion && state.MotionMode == MotionModeLayered {
		text += "\n" + hostedStrokeLengthGuide
	}
	return text
}

// parseContinuousReply applies a recalled earlier score, when the reply names
// one, as the base for its other edits. Changes are reported against the score
// that is playing, which is what the person will feel.
func parseContinuousReply(raw string, current motion.FlowSpec, state MotionContext, limits config.MotionSettings,
	parser func(string, motion.FlowSpec, config.MotionSettings) (AssistantResponse, motion.FlowSpec, []string, error),
) (AssistantResponse, motion.FlowSpec, []string, error) {
	parsed, base, recalled, err := applyRecall(raw, current, recallableScores(state), state.MotionMode, limits.SpeedMinPercent, limits.SpeedMaxPercent)
	if err != nil {
		return AssistantResponse{}, current, nil, err
	}
	response, next, changed, err := parser(parsed, base, limits)
	if err != nil && recalled {
		err = fmt.Errorf("edits applied to recalled score (anchor_percent %d, speed_percent %d): %w", base.AnchorPercent, base.SpeedPercent, err)
	}
	if err == nil && recalled {
		changed = labChangedControls(current, next)
		// Recall explicitly selects the entire saved character, including
		// any accent that happens to equal the active score.
		response.creativeAccents.recall = true
	}
	// The prompt shows an unset widest stroke as the band's width. A model that
	// copies it back has not narrowed anything: it is the same geometry, so it
	// must not retarget a running plan (seen on E4B vibration-only turns).
	if err == nil && base.RangeCeilingPercent == 0 && next.RangeCeilingPercent != 0 && next.RangeCeilingPercent == next.MaxPercent-next.MinPercent {
		next.RangeCeilingPercent = 0
		changed = labChangedControls(current, next)
	}
	return response, next, changed, err
}

type timedUserRequest struct {
	Said       string `json:"said"`
	SecondsAgo int    `json:"seconds_ago"`
}

// timedUserRequests shows each recent human line with how long ago it was said
// when that is known, so planning can tell a request made just now from one
// made minutes ago.
func timedUserRequests(state MotionContext) any {
	if len(state.UserRequests) == 0 || len(state.UserRequestSecondsAgo) != len(state.UserRequests) {
		return state.UserRequests
	}
	timed := make([]timedUserRequest, len(state.UserRequests))
	for i, text := range state.UserRequests {
		timed[i] = timedUserRequest{Said: text, SecondsAgo: state.UserRequestSecondsAgo[i]}
	}
	return timed
}

func (s Service) completeLayered(ctx context.Context, request Request, emit func(StreamEvent) error) (Result, error) {
	capabilities := s.capabilities()
	prompt := s.Prompt
	if strings.TrimSpace(prompt.ID) == "" {
		prompt, _ = BuiltinPromptSetByID(DefaultPromptSetID)
	}
	state := MotionContext{}
	if s.MotionContext != nil {
		state = *s.MotionContext
	}
	if s.TrustedMotionInput {
		// A person asks for an earlier score through chat. Planning turns re-read
		// an old "go back" and recalled again after chat had answered it.
		state.EarlierScores = nil
		state.PreviousFlowSpeedPercent = 0
	}
	state.MotionMode = capabilities.MotionMode
	if !s.TrustedMotionInput {
		// Bind the wire format to the actual playing target. The fallback score
		// below is a starting point for new edits, never proof of a playing flow.
		capabilities = capabilities.forInteractiveDialect(prompt.ID, &state)
	}
	current, limits := layeredContextScore(&state)
	// The prompt and parser must share the same freshly seeded starting score.
	state.Layered = &current
	autoTiming := s.TrustedMotionInput && capabilities.AutoTiming
	maxTokens := s.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 1536
	}
	if s.PromptBudget.MaxOutputTokens <= 0 {
		s.PromptBudget.MaxOutputTokens = maxTokens
	}
	system, schema := s.continuousPrompt(prompt, capabilities, state, limits, autoTiming)
	temperature := chatTemperature
	if s.TrustedMotionInput && s.AutonomousTemperature > 0 {
		temperature = min(s.AutonomousTemperature, 1.2)
	}
	messages := s.continuousMessages(system, capabilities, request)
	if !s.TrustedMotionInput {
		messages = withLocalManualResumeState(messages, capabilities, state)
	} else if s.localAutopilotPlan {
		messages = localPlanningMessages(messages, state)
	}
	if usesChatPlanNote(capabilities, s.TrustedMotionInput) {
		messages = withChatPlanMessages(messages, capabilities.MotionMode)
	}
	input := llm.ChatRequest{Messages: messages,
		HistoryMessagesDropped: request.HistoryMessagesDropped + composedHistoryDropped(request.History, messages),
		Model:                  s.Model, Temperature: temperature, TopP: chatTopP, RepeatPenalty: chatRepeatPenalty, RepeatLastN: chatRepeatLastN,
		MaxTokens: maxTokens, ReasoningMode: s.ReasoningMode,
		ReasoningBudgetTokens: s.ReasoningBudgetTokens, JSONSchema: schema}
	input = s.guideContinuousRequest(input, request, prompt, state, capabilities)
	if s.autonomousMotion && !capabilities.LocalInference {
		// A runaway structured draft emitted 38 KiB over 45 s. Only the
		// ChatGPT plan adapter uses this bound, before publishing text.
		input.StructuredOutputByteLimit = autonomousPlanByteLimit
	}
	raw, lookup, err := s.streamInitial(ctx, input, request, emit)
	if lookup != nil {
		return *lookup, err
	}
	result := Result{Raw: raw}
	if err != nil {
		return result, err
	}
	parse := func(value string) (AssistantResponse, error) {
		response, err := s.parseLayeredProposal(capabilities, value, current, state, limits, autoTiming)
		return s.finalizeLayeredResponse(response, state), err
	}
	response, err := parse(raw)
	if canceled := ctx.Err(); canceled != nil {
		return result, canceled
	}
	if err != nil {
		return s.rejectContinuous(ctx, input, raw, err, parse, emit)
	}
	result.Response = response
	return result, nil
}

func (s Service) rejectContinuous(ctx context.Context, input llm.ChatRequest, raw string, err error, parse func(string) (AssistantResponse, error), emit func(StreamEvent) error) (Result, error) {
	caps := s.capabilities()
	if caps.PreserveConversationText && !s.TrustedMotionInput && !s.SingleAttempt {
		return s.rejectHostedResponse(ctx, input, raw, err, parse, emit)
	}
	if s.canRepairLocalContinuous(raw, err) {
		return s.repairLocalContinuous(ctx, input, raw, err, parse, emit)
	}
	result := Result{Raw: raw, Malformed: true, InitialMalformed: true, MalformedError: err.Error()}
	_ = emitEvent(emit, StreamEvent{Type: "malformed", Phase: "initial", Error: err.Error()})
	return result, fmt.Errorf("%s response rejected: %w", caps.MotionMode, err)
}

func (s Service) guideContinuousRequest(input llm.ChatRequest, request Request, prompt PromptSet, state MotionContext, caps Capabilities) llm.ChatRequest {
	// Formatting does not require moving any live output facts.
	if !caps.reuseMotionPrefix {
		input.CompactJSON = caps.compactMotionJSON()
	}
	if caps.reuseMotionPrefix {
		// Optional examples may not evict dialogue. If they don't fit, use
		// the original composition and its budget-aware turn guide.
		_, budget, err := llm.BudgetChatRequest(input, s.PromptBudget.ContextSize)
		if err == nil && budget.HistoryMessagesDropped == input.HistoryMessagesDropped {
			input.CompactJSON = caps.compactMotionJSON()
			return input
		}
		caps.ManagedGemma12B, caps.reuseMotionPrefix = false, false
		system := composeInteractivePrompt(prompt, s.Memories, nil, caps, &state, s.ConversationContext, input.JSONSchema, s.PromptBudget).Prompt
		input.Messages = s.continuousMessages(system, caps, request)
	}
	return s.withLocalMotionGuide(input, state, caps, prompt.ID)
}

func (s Service) continuousMessages(system string, caps Capabilities, request Request) []llm.Message {
	if caps.PreserveConversationText {
		return verbatimMessages(system, request.History, request.Message, caps)
	}
	rows := PromptHistoryLimit
	if !s.TrustedMotionInput && caps.LocalInference && caps.HistoryMessages > 0 {
		rows = min(caps.HistoryMessages, 512)
	}
	return spokenMessages(system, request.History, request.Message, rows)
}

func (s Service) continuousPrompt(prompt PromptSet, capabilities Capabilities, state MotionContext, limits config.MotionSettings, autoTiming bool) (string, json.RawMessage) {
	var system string
	var schema json.RawMessage
	if !s.TrustedMotionInput {
		schema = interactiveResponseSchema(nil, capabilities, &state)
		system = composeInteractivePrompt(prompt, s.Memories, nil, capabilities, &state, s.ConversationContext, schema, s.PromptBudget).Prompt
	} else {
		schema = continuousEditSchema(limits, capabilities, state)
		if autoTiming {
			schema = withNextCheckSchema(schema, capabilities.AutoTimingFloor)
			if !state.Outputs.SoloVibrator() {
				schema = withReturnSchema(schema)
			}
		}
		schema = withVibrationSchema(schema, capabilities, &state)
		promptState := state
		if s.localAutopilotPlan && capabilities.SimpleMotion {
			// Move the bounded human timeline beside the decision; do not send
			// it twice or grow the small model's context allocation.
			promptState.UserRequests, promptState.UserRequestSecondsAgo = nil, nil
		}
		system = composeSystem(prompt, s.Memories, nil, capabilities, &promptState, s.ConversationContext, s.PromptBudget)
	}
	if !capabilities.Motion {
		schema = nil
	}
	if s.localAutopilotPlan {
		schema = withLocalPlanSchema(schema)
	}
	if usesChatPlanNote(capabilities, s.TrustedMotionInput) {
		schema = withChatPlanSchema(schema)
	}
	return system, schema
}

// Apply the same reply metadata gates after either generation attempt.
func (s Service) finalizeLayeredResponse(response AssistantResponse, state MotionContext) AssistantResponse {
	if !s.capabilities().MoodTracking {
		response.NewMood = nil
	}
	if s.TrustedMotionInput || !state.Autopilot {
		// A standing wish counts only where live chat was asked for it.
		response.StayUnchanged = nil
	}
	return response
}

// takePlanNotes removes the private planning note a contract asked for:
// local Autopilot's basis (ADR 0060) or the no-reasoning chat basis (ADR 0065).
func (s Service) takePlanNotes(raw string, capabilities Capabilities) (string, error) {
	var err error
	if s.localAutopilotPlan {
		if raw, err = takeLocalPlanNote(raw); err != nil {
			return raw, err
		}
	}
	if usesChatPlanNote(capabilities, s.TrustedMotionInput) {
		raw, _, err = takeChatPlanNote(raw)
	}
	return raw, err
}

func (s Service) parseLayeredProposal(capabilities Capabilities, raw string, current motion.FlowSpec, state MotionContext, limits config.MotionSettings, autoTiming bool) (AssistantResponse, error) {
	raw, err := s.takePlanNotes(raw, capabilities)
	if err != nil {
		return AssistantResponse{}, err
	}
	if capabilities.MotionMode == MotionModeLayered && capabilities.usesGroupedLayeredEdits() {
		raw, err = normalizeIntermediateLayeredReply(raw)
		if err != nil {
			return AssistantResponse{}, err
		}
	}
	if capabilities.MotionMode == MotionModeLayered && capabilities.AdvancedMotion {
		// Validate the original object before metadata/recall extraction can
		// re-encode it and conceal duplicate fields from an unconstrained model.
		raw, err = normalizeLayeredOperations(raw, capabilities.compactHostedPace)
		if err != nil {
			return AssistantResponse{}, err
		}
	}
	if capabilities.MotionMode == MotionModeLayered {
		if err := validateDirectionCapability(raw, capabilities); err != nil {
			return AssistantResponse{}, err
		}
	}
	raw, vibration, vibrationLevel, vibrationErr := s.takeVibrationFields(raw, capabilities, state)
	if vibrationErr != nil {
		return AssistantResponse{}, vibrationErr
	}
	nextCheck, returnAfter := 0, 0
	if autoTiming {
		raw, nextCheck = takeNextCheck(raw)
		raw, returnAfter = takeReturn(raw)
	}
	parser := ParseLayeredReply
	if capabilities.MotionMode == MotionModeCreativeV2 {
		parser = ParseCreativeV2Reply
	} else if capabilities.usesGroupedLayeredEdits() {
		parser = parseIntermediateLayeredReply
	}
	response, next, changed, err := parseContinuousReply(raw, current, state, limits, parser)
	if err == nil {
		err = s.checkAutonomousRebounds(capabilities, state, response.creativeAccents, next)
	}
	if err == nil {
		err = s.authorizeLayeredReply(&response, next, changed, state)
	}
	if err == nil {
		err = attachVibration(&response, vibration, vibrationLevel)
	}
	response.nextCheckSeconds, response.returnAfterSeconds = nextCheck, returnAfter
	return response, err
}

// autonomousPlanByteLimit bounds one hosted autonomous motion draft at every
// tier and for native tempo. Successful drafts have stayed under 4.1 KiB.
const autonomousPlanByteLimit = 8192

// Run this on the validated score before granting any part of the edit.
// Existing accents can remain dormant after reach changes or an exact recall.
func (s Service) checkAutonomousRebounds(c Capabilities, state MotionContext, selected selectedAccents, next motion.FlowSpec) error {
	if !s.autonomousMotion || !c.LocalInference || c.AdvancedMotion || !state.Running || state.Paused || !selected.rebounds {
		return nil
	}
	if next.Gesture != nil && next.Gesture.ReboundCount > 0 && !next.ReboundsAffectTravel() {
		return errNoReboundTravel
	}
	return nil
}

func (s AutopilotService) completeLayeredAutopilot(ctx context.Context, kind AutopilotKind, request Request, localPlan bool) (AutopilotResponse, error) {
	capabilities := s.Capabilities
	capabilities.AutoTiming = s.autoTiming(kind)
	service := Service{Provider: s.Provider, Prompt: s.Prompt, Model: s.Model, MaxTokens: s.MaxTokens,
		ReasoningMode: s.ReasoningMode, ReasoningBudgetTokens: s.ReasoningBudgetTokens, Memories: s.Memories,
		MotionContext: withoutLiveVibrationLevel(s.MotionContext), ConversationContext: s.ConversationContext, Capabilities: &capabilities, TrustedMotionInput: true,
		AutonomousTemperature: s.Temperature, PromptBudget: s.PromptBudget}
	service.SingleAttempt = s.SingleAttempt
	service.autonomousMotion = kind == AutopilotKindMotion
	service.localAutopilotPlan = service.autonomousMotion && localPlan
	if service.localAutopilotPlan {
		service.MaxTokens = localPlanningTokens(service.MaxTokens)
		service.PromptBudget.MaxOutputTokens = max(service.PromptBudget.MaxOutputTokens, service.MaxTokens)
	}
	if kind == AutopilotKindMotion {
		continuation := motionContinuation(capabilities, s.MotionContext)
		if capabilities.compactMotionJSON() && capabilities.IntermediateMotion && s.ReasoningMode == "off" && s.ReasoningBudgetTokens == 0 {
			// Keep reusable rules before the live facts. Never reuse the
			// already-serialized score, output availability or human timeline.
			capabilities.autopilotPrefix = labPlanningContextGuide + autopilotMotionAuthority + "\n\n" + continuation
		} else {
			request.Message = request.Message + "\n\n" + continuation
		}
	} else {
		request.Message = strings.TrimSpace(strings.TrimSuffix(request.Message, autopilotSpeechTimingInstruction)) +
			"\n\nUse this continuous mode's edits/reply contract. Omit timing fields; its scheduler retains normal bounded timing."
	}
	result, err := service.completeLayered(ctx, request, nil)
	if err != nil {
		return AutopilotResponse{}, err
	}
	command := result.Response.Motion
	// Saved limits were already enforced by the parser. What the human asked
	// for is honored by the model's judgment of recent requests, not by a
	// word-matched lock here.
	if kind == AutopilotKindMotion && command != nil && s.MotionContext != nil {
		relaxUnchosenAccents(s.MotionContext.Layered, command.Layered, result.Response.creativeAccents)
	}
	if command != nil && command.Layered != nil {
		command.Action = MotionActionUpdate
	}
	return AutopilotResponse{Repaired: result.Repaired, Reply: result.Response.Reply, Motion: command, Next: AutopilotTimingNormal, Variability: "settled",
		NextCheckSeconds: result.Response.nextCheckSeconds, ReturnAfterSeconds: result.Response.returnAfterSeconds}, nil
}

// takeVibrationFields removes the vibration fields before the motion parser
// sees the reply: the Advanced envelope, and the live-chat level that
// Autopilot does not receive.
func (s Service) takeVibrationFields(raw string, capabilities Capabilities, state MotionContext) (string, *motion.VibrationSpec, *int, error) {
	raw, vibration, err := takeVibration(raw, capabilities, state)
	if err != nil || s.TrustedMotionInput {
		return raw, vibration, nil, err
	}
	raw, level, err := takeVibrationLevel(raw, capabilities, state)
	return raw, vibration, level, err
}

// attachVibration adds vibration changes to a reply, as a vibration-only
// command when the reply changed no motion.
func attachVibration(response *AssistantResponse, vibration *motion.VibrationSpec, level *int) error {
	if vibration == nil && level == nil {
		return nil
	}
	if response.Motion != nil && response.Motion.Action == MotionActionStop {
		return fmt.Errorf("action stop cannot include vibration changes; omit vibration or use null")
	}
	if response.Motion == nil {
		response.Motion = &MotionCommand{Action: MotionActionNone}
	}
	if vibration != nil {
		response.Motion.Vibration = vibration
	}
	if level != nil {
		response.Motion.VibrationLevel = level
	}
	return nil
}

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

const maxAutopilotSayRunes = 150

func autopilotCosmeticFeedback(input modes.DecisionInput) string {
	return fmt.Sprintf(
		"The previous update compiled as continuity. Motion change rate is %d/8; the same felt phrase has persisted for %d seconds across %d reconsiderations, with %d consecutive holds. Choose none only for genuinely fitting continuity; otherwise reconsider the motion concept and encode a materially different destination in one step. Another nearby numerical variant of the same idea is still continuity.",
		input.MotionChangeLevel, input.SecondsAtCurrentPhrase,
		input.DecisionsAtCurrentPhrase, input.ConsecutiveHolds,
	)
}

// autopilotDecide runs the strict motion-only model contract. It never asks for
// or publishes a chat line.
func (s *Server) autopilotDecide(ctx context.Context, input modes.DecisionInput) (modes.Decision, error) {
	settings, _ := s.store.Snapshot()
	// Recheck at each decision boundary, including a prepared decision after
	// a manual level change. A muted output cannot justify a provider call.
	if s.soloVibratorBlock(settings.Device) != "" {
		return modes.Decision{Hold: true, Abstain: true}, nil
	}
	planning, err := settings.LLM.PlanningSettings()
	if err != nil {
		return modes.Decision{}, err
	}
	// Technical context in the continuous modes uses the same planner as the
	// conversation policy, shown motion state only (technicalMotionPlanning).
	// Decisions, and technical planning in the other modes, select or refine
	// prepared candidates instead.
	planner := settings.LLM.MotionPlanner
	nativeTempo := tempoLeads(settings.Device)
	if nativeTempo && planner.Provider == config.MotionPlannerDecisions {
		return modes.Decision{}, errors.New("the Decisions planner uses position patterns; choose a chat model for VacuGlide tempo")
	}
	if !nativeTempo && (planner.Provider == config.MotionPlannerDecisions || (planner.ContextPolicy == config.ContextTechnical && !continuousChatMode(settings.LLM.MotionGenerationMode))) && settings.LLM.MotionGenerationMode != config.LLMMotionModeOff {
		return s.cloudAutopilotDecide(ctx, input, settings)
	}
	decision, err := s.localAutopilotDecide(ctx, input)
	if err != nil {
		decision.Rejection = planningRejection(err)
	}
	if err != nil && planning.IsHosted() {
		err = cloudPlanningOutcome(err)
	}
	if planning.AdvancedMotion() {
		// An advanced planner's abstention must not trigger a library fallback.
		decision.Abstain = true
	}
	return decision, err
}

func (s *Server) localAutopilotDecide(ctx context.Context, input modes.DecisionInput) (modes.Decision, error) {
	if held, ok := s.requestedAutopilotHold(ctx); ok {
		return held, nil
	}
	response, err := s.autopilotModelTurn(ctx, input, chat.AutopilotKindMotion)
	if err != nil {
		return modes.Decision{}, err
	}
	decision, err := s.mapAutopilotResponse(response, input)
	if err != nil {
		return modes.Decision{}, err
	}
	settings, _ := s.store.Snapshot()
	admitted, cosmetic := curateAutopilotPerceptualChange(decision, input, settings.EffectiveMotion())
	if !cosmetic || input.MotionChangeLevel < 6 || response.Repaired {
		return withNextCheck(admitted, response), nil
	}
	retryInput := input
	retryInput.MotionFeedback = autopilotCosmeticFeedback(input)
	retryInput.CosmeticRetry = true
	retryResponse, retryErr := s.autopilotModelTurn(ctx, retryInput, chat.AutopilotKindMotion)
	if err := ctx.Err(); err != nil {
		return modes.Decision{}, err
	}
	if retryErr != nil {
		return withNextCheck(admitted, response), nil
	}
	retryDecision, retryErr := s.mapAutopilotResponse(retryResponse, retryInput)
	if retryErr != nil {
		return withNextCheck(admitted, response), nil
	}
	retryAdmitted, _ := curateAutopilotPerceptualChange(retryDecision, retryInput, settings.EffectiveMotion())
	return withNextCheck(retryAdmitted, retryResponse), nil
}

// withNextCheck carries an auto-timing planner's own horizon, and the end of a
// brief change, onto the decision that was finally admitted, including a
// cosmetic update turned into a hold.
func withNextCheck(decision modes.Decision, response chat.AutopilotResponse) modes.Decision {
	if response.NextCheckSeconds > 0 {
		decision.NextCheck = time.Duration(response.NextCheckSeconds) * time.Second
	}
	if response.ReturnAfterSeconds > 0 && !decision.Hold {
		decision.ReturnAfter = time.Duration(response.ReturnAfterSeconds) * time.Second
	}
	return decision
}

// autopilotDecideSpeech runs the independent spoken-check-in contract. Its
// motion capability is reduced by the saved speech authority before prompt
// composition and again by the strict parser.
func (s *Server) autopilotDecideSpeech(ctx context.Context, input modes.DecisionInput) (modes.Decision, error) {
	// Like a motion decision, a check-in makes no provider call while the only
	// output is muted or unavailable: its reply can carry motion authority.
	if current, _ := s.store.Snapshot(); s.soloVibratorBlock(current.Device) != "" {
		return modes.Decision{Hold: true, Abstain: true, Next: modes.TimingLater}, nil
	}
	response, err := s.autopilotModelTurn(ctx, input, chat.AutopilotKindSpeech)
	if err != nil {
		return modes.Decision{}, err
	}
	if response.Reply == "" && response.Next == chat.AutopilotTimingLater {
		return modes.Decision{Hold: true, Abstain: true, Next: modes.TimingLater}, nil
	}
	saved, _ := s.store.Snapshot()
	decision, err := s.mapAutopilotResponseForModel(response, input, saved.LLM.ConversationSettings())
	if err != nil {
		return modes.Decision{}, err
	}
	settings, _ := s.store.Snapshot()
	admitted, _ := curateAutopilotPerceptualChange(decision, input, settings.EffectiveMotion())
	admitted.SpeechSource = modes.SpeechSource{Provider: response.Provider, Model: response.Model}
	return admitted, nil
}

// curateAutopilotPerceptualChange turns cosmetic geometry updates into honest
// holds. It does not choose replacement geometry or require a change: the model
// may hold, but an update must compile to a felt shape difference. A simultaneous
// pace change remains valid while the ineffective geometry is stripped away.
func curateAutopilotPerceptualChange(
	decision modes.Decision,
	input modes.DecisionInput,
	settings config.MotionSettings,
) (modes.Decision, bool) {
	if decision.Hold || decision.Segment.Dynamic == nil || input.CurrentDynamic == nil ||
		input.CurrentPerceptual == nil {
		return decision, false
	}
	plan := motion.NewMotionPlan("autopilot-quality", motion.MotionTarget{
		Label: "Autopilot", Source: "autopilot",
		SpeedPercent: decision.Segment.SpeedPercent, Dynamic: decision.Segment.Dynamic,
	}, settings, 0, 0, time.Unix(0, 0))
	if plan.Perceptual.CommandedPeakVelocityPerSecond <= 0 ||
		plan.Perceptual.MateriallyDifferent(*input.CurrentPerceptual) {
		return decision, false
	}
	if decision.Segment.SpeedPercent != input.CurrentSpeed {
		current := motion.NormalizeDynamicDefinition(*input.CurrentDynamic)
		decision.Segment.Dynamic = &current
		return decision, true
	}
	return modes.Decision{
		Hold: true, Say: decision.Say, Next: decision.Next, Variability: decision.Variability,
	}, true
}

func (s *Server) autopilotModelTurn(
	ctx context.Context,
	input modes.DecisionInput,
	kind chat.AutopilotKind,
) (chat.AutopilotResponse, error) {
	settings, _ := s.store.Snapshot()
	settings, admission, err := s.autopilotRoleSettings(ctx, kind, settings)
	if err != nil {
		return chat.AutopilotResponse{}, err
	}
	technical := kind == chat.AutopilotKindMotion && settings.LLM.MotionPlanner.ContextPolicy == config.ContextTechnical
	promptContext, prompt, memories, err := s.autopilotPersonalization(ctx, settings.LLM, technical)
	if err != nil {
		return chat.AutopilotResponse{}, err
	}
	capabilities := promptContext.Capabilities
	if kind == chat.AutopilotKindSpeech {
		capabilities = autopilotSpeechCapabilities(capabilities, settings.Autopilot.SpeechMotionAuthority)
		if tempoLeads(settings.Device) && settings.Autopilot.SpeechMotionAuthority != config.AutopilotSpeechMotionFull {
			// Native tempo has no positional style-only edit. Speech needs
			// full motion authority to change a tempo or the air.
			capabilities.Motion = false
		}
	}
	capabilities.AutoTiming = autoMotionTiming(kind, settings)
	capabilities.AutoTimingFloor = settings.Autopilot.AutoTimingFloorSeconds()
	patternChoices, err := s.chatPatternChoicesFor(capabilities)
	if err != nil {
		return chat.AutopilotResponse{}, fmt.Errorf("resolve pattern catalog: %w", err)
	}
	if kind == chat.AutopilotKindMotion {
		patternChoices = withoutRecentPatterns(patternChoices, input.RecentPatternIDs)
	}
	provider, err := s.prepareLLMProvider(settings.LLM)
	if err != nil {
		return chat.AutopilotResponse{}, err
	}
	// A prepared decision applies when its stretch ends, so every age it reads
	// is measured there; the scheduler already projected its own facts.
	asOf := time.Now().Add(input.Lookahead)
	motionContext := s.contextualChatMotionAt(settings, promptContext.UserRequests, asOf)
	// During engine recovery the scheduler can still own a valid current
	// segment while the transport-facing snapshot is temporarily idle. Keep the
	// autonomous validator aligned with that semantic state: a hold can restart
	// an owned segment, but it cannot start a brand-new Autopilot run.
	motionContext = autopilotOwnedMotionContext(motionContext, input)
	temperature := autopilotTemperature(kind, input.MotionChangeLevel)
	if kind == chat.AutopilotKindMotion && input.CosmeticRetry && temperature < 0.98 {
		temperature = 0.98
	}
	service := chat.AutopilotService{
		Provider:                    s.observePlanningStream(provider, kind, settings.LLM.Provider, input.SegmentIndex),
		Prompt:                      prompt,
		Model:                       settings.LLM.Model,
		MaxTokens:                   max(settings.LLM.MaxOutputTokens, settings.LLM.ConnectionOutputFloor()),
		ReasoningMode:               settings.LLM.ReasoningMode,
		ReasoningBudgetTokens:       managedLlamaReasoningBudget(settings.LLM, s.managedLLM.Snapshot().Runtime.Current),
		PromptBudget:                chatPromptBudget(settings.LLM),
		Temperature:                 temperature,
		Memories:                    memories,
		Patterns:                    patternChoices,
		MotionContext:               &motionContext,
		ConversationContext:         promptContext.ConversationContext,
		Capabilities:                capabilities,
		SingleAttempt:               input.CosmeticRetry,
		DisableIntermediatePlanning: !settings.Autopilot.IntermediatePlanning,
	}
	modelContext := autopilotPromptContext(input, capabilities)
	modelContext.TempoOnly = tempoLeads(settings.Device)
	if motionContext.Outputs.SoloVibrator() {
		modelContext.SoloVibrator = motionContext.Outputs.Vibrator
	}
	if technical {
		modelContext.Technical, modelContext.LastSay = true, ""
	}
	if ages := motionContext.UserRequestSecondsAgo; len(ages) > 0 {
		modelContext.LastHumanSecondsAgo = &ages[len(ages)-1]
	}
	message := chat.AutopilotMotionMessage(modelContext)
	if kind == chat.AutopilotKindSpeech {
		message = chat.AutopilotSpeechMessage(modelContext, capabilities)
	}
	providerCtx, _, releaseLLM, err := s.acquireProviderRequest(ctx, llmRequestAutonomous, settings.LLM)
	if err != nil {
		return chat.AutopilotResponse{}, err
	}
	defer releaseLLM()
	history := autopilotHistory(kind, settings, promptContext, asOf, modelContext.TempoOnly)
	response, err := s.completeAutopilotProposal(providerCtx, service, kind, chat.Request{
		Message:                message,
		History:                history,
		HistoryMessagesDropped: promptContext.HistoryOmitted,
	})
	if err == nil && settings.LLM.AdvancedMotion() {
		err = s.validateCloudAdmission(providerCtx, admission)
	}
	response.Provider, response.Model = settings.LLM.Provider, settings.LLM.Model
	return response, err
}

// autopilotPersonalization resolves what one Autopilot turn may know about the
// person. Technical motion planning is shown motion state only: no
// conversation, persona, memories or reaction style, with the code-owned default
// behavior profile in the utility voice. Saved motion settings still apply.
func (s *Server) autopilotPersonalization(ctx context.Context, settings config.LLMSettings, technical bool) (interactiveChatPromptContext, chat.PromptSet, []string, error) {
	if technical {
		capabilities := chatCapabilities(settings, nil)
		capabilities.Voice, capabilities.Style = chat.VoiceUtility, chat.StyleNeutral
		prompt, _ := chat.BuiltinPromptSetByID(chat.DefaultPromptSetID)
		return interactiveChatPromptContext{Capabilities: capabilities}, prompt, nil, nil
	}
	sessionID, err := s.chatLog.ActiveSessionIDContext(ctx)
	if err != nil {
		return interactiveChatPromptContext{}, chat.PromptSet{}, nil, fmt.Errorf("resolve active chat: %w", err)
	}
	promptContext, err := s.loadInteractiveChatPromptContext(ctx, sessionID, settings)
	if err != nil {
		return interactiveChatPromptContext{}, chat.PromptSet{}, nil, fmt.Errorf("resolve conversation context: %w", err)
	}
	promptID := effectivePersonaPromptSet(settings.PromptSet, promptContext.Persona)
	prompt, memories, _, err := s.resolveInteractiveChatPersonalization(ctx, promptID)
	if err != nil {
		return interactiveChatPromptContext{}, chat.PromptSet{}, nil, fmt.Errorf("resolve personalization: %w", err)
	}
	return promptContext, prompt, memories, nil
}

func autopilotOwnedMotionContext(state chat.MotionContext, input modes.DecisionInput) chat.MotionContext {
	if input.CurrentSpeed > 0 && (input.CurrentDynamic != nil || input.CurrentFlow != nil || input.CurrentPatternID != "") {
		state.Running = true
		state.Paused = false
		state.SpeedPercent = input.CurrentSpeed
	}
	if input.CurrentFlow != nil {
		state.Layered = motion.CloneFlowSpec(input.CurrentFlow)
	}
	return state
}

func (s *Server) autopilotRoleSettings(ctx context.Context, kind chat.AutopilotKind, settings config.Settings) (config.Settings, cloudPlanAdmission, error) {
	source := settings
	var err error
	if kind == chat.AutopilotKindMotion {
		settings.LLM, err = settings.LLM.PlanningSettings()
	} else {
		settings.LLM = settings.LLM.ConversationSettings()
	}
	var admission cloudPlanAdmission
	if err == nil && settings.LLM.AdvancedMotion() {
		admission, err = s.captureCloudAdmission(ctx, source)
	}
	return settings, admission, err
}

// autopilotHistory is the conversation an Autopilot turn sees. Continuous
// planning marks when each human line was said, as of the moment the decision
// applies, so an old line is not read as a reaction to the pace chosen since.
func autopilotHistory(kind chat.AutopilotKind, settings config.Settings, promptContext interactiveChatPromptContext, asOf time.Time, tempoOnly bool) []llm.Message {
	if settings.LLM.AdvancedMotion() {
		return promptContext.History
	}
	if kind == chat.AutopilotKindMotion && (tempoOnly || continuousChatMode(settings.LLM.MotionGenerationMode)) {
		return chat.PlanningHistory(promptContext.History, promptContext.HistoryAt, asOf)
	}
	return promptContext.History
}

// autopilotTemperature turns Motion change rate into genuine sampling breadth
// as well as cadence. It is deliberately probabilistic: the model still authors
// the geometry, while a high rate is less likely to collapse onto its safest
// repeated numbers. Speech uses one independent moderate value so it can vary
// its language without inheriting the motion slider.
func autopilotTemperature(kind chat.AutopilotKind, level int) float64 {
	if kind != chat.AutopilotKindMotion {
		return 0.55
	}
	if level < 1 || level > 8 {
		level = 4
	}
	return 0.32 + float64(level-1)*0.07
}

// autopilotPromptContext is the single adapter from scheduler state to the
// bounded model-visible contract. Keeping it pure lets transport-free evals
// exercise the exact context the app sends rather than reconstructing it.
func autopilotPromptContext(input modes.DecisionInput, capabilities chat.Capabilities) chat.AutopilotContext {
	modelContext := chat.AutopilotContext{
		Hosted:            capabilities.AdvancedMotion,
		Intermediate:      capabilities.IntermediateMotion,
		Style:             input.Style,
		SegmentIndex:      input.SegmentIndex,
		RecentPatternIDs:  input.RecentPatternIDs,
		SpeedMinPercent:   input.SpeedMinPercent,
		SpeedMaxPercent:   input.SpeedMaxPercent,
		LastSay:           input.LastSay,
		CurrentPatternID:  string(input.CurrentPatternID),
		CurrentSpeed:      input.CurrentSpeed,
		CurrentArea:       chatAreaZone(input.CurrentAreaFocus),
		AreaFocusEnabled:  capabilities.AreaFocus,
		MotionMode:        capabilities.MotionMode,
		ScoreInSystem:     capabilities.ManagedGemma12B && capabilities.LocalInference && capabilities.IntermediateMotion,
		CurrentFlow:       motion.CloneFlowSpec(input.CurrentFlow),
		MotionMinSeconds:  input.MotionMinSeconds,
		MotionMaxSeconds:  input.MotionMaxSeconds,
		MotionChangeLevel: input.MotionChangeLevel,
		AutoTiming:        capabilities.AutoTiming,
		AutoTimingFloor:   capabilities.AutoTimingFloor,
		// The manager already applied the tracking and arc switches when it built
		// the input, so a disabled switch arrives as false here and the prompt
		// omits the section entirely.
		SessionTracking:          input.SessionTracking,
		SessionSeconds:           input.SessionSeconds,
		SecondsAtCurrentSpeed:    input.SecondsAtCurrentSpeed,
		SecondsAtCurrentPhrase:   input.SecondsAtCurrentPhrase,
		DecisionsAtCurrentPhrase: input.DecisionsAtCurrentPhrase,
		ConsecutiveHolds:         input.ConsecutiveHolds,
		SpeedTrend:               input.SpeedTrend,
		ArcEnabled:               input.ArcEnabled,
		ArcPercent:               input.ArcPercent,
		ArcMinutes:               input.ArcMinutes,
		MotionFeedback:           input.MotionFeedback,
	}
	if input.CurrentPerceptual != nil {
		modelContext.CommandedPace = input.CurrentPerceptual.Pace
		modelContext.CommandedPositionMin = int(math.Round(input.CurrentPerceptual.PositionMinPercent))
		modelContext.CommandedPositionMax = int(math.Round(input.CurrentPerceptual.PositionMaxPercent))
		modelContext.CommandedMeanTravel = int(math.Round(input.CurrentPerceptual.CommandedMeanTravelPerSecond))
		modelContext.CommandedPeakSpeed = int(math.Round(input.CurrentPerceptual.CommandedPeakVelocityPerSecond))
		modelContext.MeanStrokeLength = int(math.Round(input.CurrentPerceptual.MeanStrokePercent))
		modelContext.LocalStrokeCV = int(math.Round(input.CurrentPerceptual.MinimumLocalStrokeCV * 100))
		modelContext.LocalStrokeRange = int(math.Round(input.CurrentPerceptual.MinimumLocalStrokeRange))
	}
	for _, step := range input.RecentSpeeds {
		modelContext.RecentSpeeds = append(modelContext.RecentSpeeds, chat.SpeedStep{SpeedPercent: step.SpeedPercent, EffectivePercent: step.EffectivePercent, SecondsAgo: step.SecondsAgo, Interactive: step.Interactive})
	}
	modelContext.RecentCheckSeconds = append([]int(nil), input.RecentCheckSeconds...)
	modelContext.RecentReturnSeconds = append([]int(nil), input.RecentReturnSeconds...)
	if capabilities.AdvancedMotion && capabilities.MotionMode == chat.MotionModeLayered {
		if input.CurrentFlow.IsLayered() {
			modelContext.StrokePaces = motion.StrokePaces(*input.CurrentFlow, config.MotionSettings{
				SpeedMinPercent: input.SpeedMinPercent, SpeedMaxPercent: input.SpeedMaxPercent, HandyModel: input.HandyModel,
				StrokeMaxPercent: 100}, 15, 25, 40, 60, 100)
		}
		for _, score := range input.RecentScores {
			if score.Flow != nil {
				modelContext.RecentScores = append(modelContext.RecentScores, chat.EarlierScore{Flow: *motion.CloneFlowSpec(score.Flow),
					StartedSecondsAgo: score.StartedSecondsAgo, PlayedSeconds: score.PlayedSeconds})
			}
		}
	}
	for _, band := range input.RecentPositionBands {
		modelContext.RecentPositionBands = append(modelContext.RecentPositionBands, chat.PositionBand{
			Minimum: int(math.Round(band.MinimumPercent)),
			Maximum: int(math.Round(band.MaximumPercent)),
		})
	}
	if input.CurrentDynamic != nil {
		dynamic := motion.NormalizeDynamicDefinition(*input.CurrentDynamic)
		modelContext.CurrentCenter = dynamic.CenterPercent
		modelContext.CurrentSpan = dynamic.SpanPercent
		modelContext.CurrentSpanMin = dynamic.SpanMinPercent
		modelContext.CurrentSpanProfile = dynamic.SpanProfile
		modelContext.CurrentVariation = dynamic.VariationPercent
		modelContext.CurrentSegment = dynamic.SegmentSeconds
		modelContext.CurrentSectionCount = len(dynamic.Sections)
		for _, anchor := range dynamic.Anchors {
			modelContext.CurrentAnchors = append(modelContext.CurrentAnchors, anchor.Name)
		}
	}
	return modelContext
}

// prepareAutopilotDecisions reports whether Autopilot plans each motion
// decision as its stretch begins. Capable local models participate too; their
// speculative work stays on the existing autonomous lane and yields to chat.
func prepareAutopilotDecisions(settings config.Settings) bool {
	if settings.LLM.MotionGenerationMode == config.LLMMotionModeOff {
		return false
	}
	if settings.LLM.MotionPlanner.Provider == config.MotionPlannerDecisions {
		return true
	}
	planning, err := settings.LLM.PlanningSettings()
	return err == nil && planning.ModelFeatures().PrepareDecisions
}

// autoMotionTiming reports whether a motion turn chooses its own horizon: the
// planning route, already resolved into
// settings.LLM, has advanced capabilities. Simple/intermediate models keep the
// sampled window; enabling a larger context alone does not enable this feature.
func autoMotionTiming(kind chat.AutopilotKind, settings config.Settings) bool {
	return kind == chat.AutopilotKindMotion && settings.LLM.ModelFeatures().AutoTiming
}

func autopilotSpeechCapabilities(capabilities chat.Capabilities, authority string) chat.Capabilities {
	switch authority {
	case config.AutopilotSpeechMotionFull:
		return capabilities
	case config.AutopilotSpeechMotionStyle:
		capabilities.Patterns = false
		return capabilities
	default:
		capabilities.Motion = false
		capabilities.Patterns = false
		capabilities.AreaFocus = false
		return capabilities
	}
}

// mapAutopilotResponse converts validated semantic model output into a bounded
// modes decision. Stop/start requests and semantic no-ops become true holds.
func (s *Server) mapAutopilotResponse(
	response chat.AutopilotResponse,
	input modes.DecisionInput,
) (modes.Decision, error) {
	saved, _ := s.store.Snapshot()
	planning, err := saved.LLM.PlanningSettings()
	if err != nil {
		return modes.Decision{}, err
	}
	return s.mapAutopilotResponseForModel(response, input, planning)
}

func (s *Server) mapAutopilotResponseForModel(response chat.AutopilotResponse, input modes.DecisionInput, model config.LLMSettings) (modes.Decision, error) {
	if response.EdgeAction != "" {
		saved, _ := s.store.Snapshot()
		return mapAutopilotEdgeResponse(response, saved)
	}
	say := strings.TrimSpace(response.Reply)
	next := modes.TimingPreference(response.Next)
	variability := modes.VariabilityPreference(response.Variability)
	command := response.Motion
	var vibration *motion.VibrationSpec
	if command != nil {
		vibration = command.Vibration
	}
	if err := s.validateModelVibration(vibration, model); err != nil {
		if !errors.Is(err, errVibrationUnavailable) {
			return modes.Decision{}, err
		}
		// Keep the valid linear choice, but do not announce a vibration change
		// that lost authority while generation was in flight.
		vibration, say = nil, ""
		s.logger.Info("autopilot vibration unavailable; preserving linear decision")
	}
	if command != nil && (command.Tempo != nil || command.AirSteps != nil) {
		return s.mapAutopilotTempo(command, vibration, say, next, variability), nil
	}
	if command == nil || command.Action == chat.MotionActionNone ||
		command.Action == chat.MotionActionStop || command.Action == chat.MotionActionStart {
		return modes.Decision{Hold: true, Vibration: vibration, Say: say, Next: next, Variability: variability}, nil
	}
	settings, _ := s.store.Snapshot()
	if continuousChatMode(settings.LLM.MotionGenerationMode) {
		decision, err := mapContinuousAutopilotCommand(command, settings, say, next)
		decision.Vibration = vibration
		return decision, err
	}
	if settings.LLM.MotionGenerationMode == config.LLMMotionModeDynamic {
		return mapDynamicAutopilotCommand(command, input, say, next, variability), nil
	}

	return s.mapPatternAutopilotCommand(command, input, say, next, variability)
}

func mapDynamicAutopilotCommand(
	command *chat.MotionCommand,
	input modes.DecisionInput,
	say string,
	next modes.TimingPreference,
	variability modes.VariabilityPreference,
) modes.Decision {
	dynamic := dynamicDefinitionFromCommand(command, input.CurrentDynamic)
	if input.CurrentDynamic != nil && len(command.Sections) == 0 &&
		commandChangesSingleDynamicPhrase(command) &&
		!sameDynamicPhraseSemantics(dynamic, *input.CurrentDynamic) {
		dynamic = motion.FreshDynamicPhrase(dynamic, input.CurrentDynamic.PhraseSeed)
	}
	speed := input.CurrentSpeed
	if command.SpeedPercent != nil {
		speed = *command.SpeedPercent
	}
	if speed <= 0 {
		return modes.Decision{Hold: true, Say: say, Next: next, Variability: variability}
	}
	if input.CurrentDynamic != nil && speed == input.CurrentSpeed && len(command.Sections) == 0 &&
		sameDynamicPhraseSemantics(dynamic, *input.CurrentDynamic) {
		current := motion.NormalizeDynamicDefinition(*input.CurrentDynamic)
		if dynamic.SegmentSeconds == current.SegmentSeconds {
			return modes.Decision{Hold: true, Say: say, Next: next, Variability: variability}
		}
	}
	return modes.Decision{
		Segment: modes.Segment{SpeedPercent: speed, Dynamic: &dynamic, DurationMillis: int64(dynamic.SegmentSeconds) * 1000},
		Say:     say, Next: next, Variability: variability,
	}
}

func sameDynamicDefinition(left, right motion.DynamicDefinition) bool {
	left = motion.NormalizeDynamicDefinition(left)
	right = motion.NormalizeDynamicDefinition(right)
	return reflect.DeepEqual(left, right)
}

func sameDynamicPhraseSemantics(left, right motion.DynamicDefinition) bool {
	left = motion.NormalizeDynamicDefinition(left)
	right = motion.NormalizeDynamicDefinition(right)
	left.PhraseSeed = 0
	right.PhraseSeed = 0
	left.SegmentSeconds = 0
	right.SegmentSeconds = 0
	return reflect.DeepEqual(left, right)
}

// mapAutopilotResult keeps the old test/helper surface while all production
// calls use the dedicated contract above.
func (s *Server) mapAutopilotResult(result chat.Result, input modes.DecisionInput) (modes.Decision, error) {
	return s.mapAutopilotResponse(chat.AutopilotResponse{
		Reply:  result.Response.Reply,
		Motion: result.Response.Motion,
		Next:   chat.AutopilotTimingNormal,
	}, input)
}

func sameAreaFocus(left, right *motion.AreaFocus) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// autopilotAnnounce publishes through canonical Chat first, then optionally
// queues TTS. The returned request ID lets the scheduler start its next interval
// after actual browser playback.
func (s *Server) autopilotAnnounce(ctx context.Context, say string, source modes.SpeechSource) modes.Announcement {
	say = strings.TrimSpace(say)
	if say == "" || ctx.Err() != nil {
		return modes.Announcement{}
	}
	if runes := []rune(say); len(runes) > maxAutopilotSayRunes {
		say = string(runes[:maxAutopilotSayRunes])
	}
	stopSequence := s.stopSequence.Load()
	if s.autopilotAnnouncementInvalidated(ctx, stopSequence) {
		return modes.Announcement{}
	}
	sessionID, err := s.chatLog.ActiveSessionIDContext(ctx)
	if err != nil {
		s.logger.Warn("Autopilot chat session unavailable", "error", err)
		return modes.Announcement{}
	}
	settings, _ := s.store.Snapshot()
	activePersona, err := s.sessionPersonaContext(ctx, sessionID)
	if err != nil {
		s.logger.Warn("resolve Autopilot persona", "error", err)
		return modes.Announcement{}
	}
	promptID := effectivePersonaPromptSet(settings.LLM.PromptSet, activePersona)
	if _, found, resolveErr := s.personalization.prompts.ResolveContext(ctx, promptID); resolveErr != nil || !found {
		promptID = chat.DefaultPromptSetID
	}
	diagnostics := &chat.MessageDiagnostics{
		Source:    "autopilot",
		Provider:  source.Provider,
		Model:     source.Model,
		PromptSet: promptID,
	}
	if activePersona != nil {
		diagnostics.PersonaID = activePersona.ID
		diagnostics.PersonaName = activePersona.Name
	}
	if promptContext, promptErr := s.chatLog.ReadPromptContext(ctx, sessionID); promptErr != nil {
		s.logger.Warn("read Autopilot chat mood", "error", promptErr)
	} else {
		diagnostics.Mood = promptContext.CurrentMood
	}
	replySeq, err := s.chatLog.AppendPendingAssistantContext(ctx, sessionID, say, diagnostics)
	if err != nil {
		s.logger.Warn("stage Autopilot chat line", "error", err)
		return modes.Announcement{}
	}
	replyCommitted := false
	defer func() {
		if !replyCommitted {
			s.deletePendingChatReply(replySeq)
		}
	}()
	// Preparation and staging do not publish anything. Only the visible commit
	// and speech association need to exclude history readers.
	if err := s.chatSpeechMu.Lock(ctx); err != nil {
		return modes.Announcement{}
	}
	defer s.chatSpeechMu.Unlock()
	if s.autopilotAnnouncementInvalidated(ctx, stopSequence) {
		return modes.Announcement{}
	}
	if err := s.chatLog.CommitPendingContext(ctx, replySeq); err != nil {
		s.logger.Warn("commit Autopilot chat line", "error", err)
		return modes.Announcement{}
	}
	replyCommitted = true
	if s.autopilotAnnouncementInvalidated(ctx, stopSequence) {
		return modes.Announcement{}
	}

	announcement := modes.Announcement{Published: true}
	worker := s.voice.Worker(voice.RoleTTS)
	if autopilotSpeechBacklogged(worker.Status()) {
		return announcement
	}
	speech := s.enqueueSpeechAt(ctx, stopSequence, say)
	if speech == nil {
		return announcement
	}
	if s.autopilotAnnouncementInvalidated(ctx, stopSequence) {
		worker.Cancel(speech)
		return modes.Announcement{}
	}
	s.rememberAutopilotSpeech(replySeq, speech.ID)
	announcement.RequestID = speech.ID
	announcement.AwaitPlayback = true
	return announcement
}

func (s *Server) autopilotCanAnnounce() bool {
	settings, _ := s.store.Snapshot()
	if !settings.Voice.Enabled || !settings.Voice.SpeakReplies {
		return true
	}
	return !autopilotSpeechBacklogged(s.voice.Worker(voice.RoleTTS).Status())
}

func (s *Server) autopilotAnnouncementInvalidated(ctx context.Context, stopSequence uint64) bool {
	return ctx.Err() != nil || s.stopSequence.Load() != stopSequence
}

func autopilotSpeechBacklogged(status voice.WorkerStatus) bool {
	return status.QueueDepth > 0 || status.WorkerQueue > 0
}

// rememberAutopilotSpeech associates a canonical chat row with its ephemeral
// browser-playback request. The caller holds chatSpeechMu.
func (s *Server) rememberAutopilotSpeech(replySeq int64, requestID string) {
	if s.chatSpeechRequests == nil {
		s.chatSpeechRequests = make(map[int64]string)
	}
	s.chatSpeechRequests[replySeq] = requestID
	oldest := replySeq - chat.MessageLogCap
	for seq := range s.chatSpeechRequests {
		if seq <= oldest {
			delete(s.chatSpeechRequests, seq)
		}
	}
}

// minAutopilotPatternChoices is how many patterns must remain on the menu before
// recent ones are withheld. A small enabled library would otherwise be narrowed
// to nothing, and a forced choice is worse than a repeated one.
const minAutopilotPatternChoices = 4

// withoutRecentPatterns temporarily removes patterns just played from the
// autonomous motion allow-list. The model can still deliberately hold the live
// pattern or change only its pace by omitting pattern_id; interactive chat keeps
// the complete enabled catalog so an explicit user request is never withheld.
//
// Prompting alone did not move this. Across four wordings, including replacing
// the recency list's "not a ban on deliberate reuse" with an explicit nudge, a
// live 26B held one pattern for an entire twenty-decision session with that same
// id sitting in the recent list four times over. Shaping the choice set is what
// the deterministic planner already does through recencyPenalty. It remains
// model-owned at the action boundary: action none is always valid, while a
// requested pattern change must use the current bounded menu.
func withoutRecentPatterns(choices []chat.PatternChoice, recent []string) []chat.PatternChoice {
	if len(choices) <= minAutopilotPatternChoices || len(recent) == 0 {
		return choices
	}
	withheld := make(map[string]bool, len(recent))
	for _, id := range recent {
		withheld[strings.ToLower(strings.TrimSpace(id))] = true
	}
	kept := make([]chat.PatternChoice, 0, len(choices))
	for _, choice := range choices {
		if withheld[strings.ToLower(strings.TrimSpace(choice.ID))] {
			continue
		}
		kept = append(kept, choice)
	}
	// Never narrow past the floor: fall back to the full menu rather than hand
	// the model too few options to make a sensible choice.
	if len(kept) < minAutopilotPatternChoices {
		return choices
	}
	return kept
}

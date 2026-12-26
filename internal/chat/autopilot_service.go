package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

// AutopilotKind selects one of the two independent autonomous model contracts.
type AutopilotKind string

const (
	// AutopilotKindMotion selects the motion-only planning contract.
	AutopilotKindMotion AutopilotKind = "motion"
	// AutopilotKindSpeech selects the independent spoken-check-in contract.
	AutopilotKindSpeech AutopilotKind = "speech"
)

const autopilotMotionAuthority = `AUTOPILOT MOTION AUTHORITY:
The user's active Autopilot mode and saved controls are an ongoing request for autonomous motion choices inside those bounds. Do not treat the absence of a new chat message as a request to maintain motion or approach a destination through tiny steps. Recent conversation, explicit directions, and boundaries still win, and any individual hold may be appropriate.`

const autopilotSpeechDecisionContract = `Choose an "intent" first: briefly name what your next line contributes to this conversation, such as answering the person's topic, advancing an invited exchange, or explaining a change they want to hear about. Then write the matching "reply" and choose "next":"soon"|"normal"|"later". When another line would repeat an already covered point, choose {"intent":"quiet","reply":"","next":"later"}, with no motion. A new wording of the same reassurance is still the same point. Your intent is private planning context, never spoken to the person.`

const autopilotSpeechDecisionInstruction = "Name the contribution you want to make in intent before writing the reply. Follow an invitation to converse, answer a new topic, or explain a useful change; choose intent=quiet if the useful point has already been made. The timer and motion facts are context, not a request to recite status."

// AutopilotTiming is a semantic timing preference. Deterministic scheduler code
// maps it into the user's bounded cadence window; the model never emits seconds.
type AutopilotTiming string

const (
	// AutopilotTimingSoon asks the scheduler to sample from the early window.
	AutopilotTimingSoon AutopilotTiming = "soon"
	// AutopilotTimingNormal asks the scheduler to sample from the middle window.
	AutopilotTimingNormal AutopilotTiming = "normal"
	// AutopilotTimingLater asks the scheduler to sample from the late window.
	AutopilotTimingLater AutopilotTiming = "later"
)

// AutopilotResponse is a validated motion-plan or speech-check-in response.
type AutopilotResponse struct {
	// Repaired lets the scheduler count an automatic correction against
	// its one extra attempt, even if the correction is only cosmetic.
	Repaired   bool
	EdgeAction string
	EdgePlanID string
	// Provider and Model are filled by the caller from the resolved role, never
	// from model JSON. They follow a check-in through deferred publication.
	Provider string
	Model    string
	Reply    string
	// Intent is a short planning handle for motion-only turns. Asking the model
	// to name a concept before numbers reduces copy-the-current-target behavior;
	// it is diagnostic context, not executable motion.
	Intent string
	Motion *MotionCommand
	Next   AutopilotTiming
	// Variability is how much the target should wander before the next boundary.
	// Motion turns require the model to choose it explicitly so a scheduler hold
	// cannot acquire backend-invented movement after the model answered.
	Variability string
	// NextCheckSeconds is an auto-timing planner's own horizon; zero means the
	// scheduler samples its window. The scheduler varies and bounds it.
	NextCheckSeconds int
	// ReturnAfterSeconds ends a brief change by itself; zero keeps it.
	ReturnAfterSeconds int
}

// AutopilotService runs the dedicated autonomous contracts through the same
// provider, personalization, history and semantic motion validation used by
// interactive chat. Hosted output is held on failure; local output may repair.
type AutopilotService struct {
	// SingleAttempt is set when the scheduler already requested a retry.
	SingleAttempt         bool
	Provider              llm.Provider
	Prompt                PromptSet
	Model                 string
	MaxTokens             int
	ReasoningMode         string
	ReasoningBudgetTokens int
	PromptBudget          PromptBudgetSettings
	// Temperature lets the motion-change preference widen or narrow model
	// exploration without turning qualitative geometry into fixed presets.
	// Zero preserves the ordinary chat-tuned default.
	Temperature         float64
	Memories            []string
	Patterns            []PatternChoice
	MotionContext       *MotionContext
	ConversationContext *ConversationContext
	Capabilities        Capabilities
	// Off only for an explicit saved Intermediate preference. Default behavior
	// preserves the tested note; Simple and Advanced ignore this switch.
	DisableIntermediatePlanning bool
}

// Complete runs one autonomous decision, with one repair for local output.
func (s AutopilotService) Complete(ctx context.Context, kind AutopilotKind, request Request) (AutopilotResponse, error) {
	localPlan := localDecisionNotes(s.Capabilities, s.DisableIntermediatePlanning)
	// The grouped local dialect improved interactive edits, but degraded
	// autonomous Layered composition. Keep its proven compact grammar there;
	// the explicitly selected context/output allocation remains available.
	s.Capabilities.compactAutopilotLayered = s.Capabilities.MotionMode == MotionModeLayered && !tempoLeadsContext(s.MotionContext)
	if s.Provider == nil {
		return AutopilotResponse{}, errors.New("LLM provider is required")
	}
	if kind != AutopilotKindMotion && kind != AutopilotKindSpeech {
		return AutopilotResponse{}, fmt.Errorf("unknown Autopilot request kind %q", kind)
	}
	// This is app-generated planning context, not a typed chat message. The
	// provider budgets the complete request (including schema/output reserves).
	// Applying the 4 KiB interactive limit here silently disabled rich plans.
	message := strings.TrimSpace(request.Message)
	if message == "" {
		return AutopilotResponse{}, errors.New("autopilot context is required")
	}
	request.Message = message
	if err := ctx.Err(); err != nil {
		return AutopilotResponse{}, err
	}
	if response, routed, err := s.completeRoutedAutopilot(ctx, kind, request, localPlan); routed {
		return response, err
	}
	return s.completePatternAutopilot(ctx, kind, request, message)
}

func (s AutopilotService) completePatternAutopilot(ctx context.Context, kind AutopilotKind, request Request, message string) (AutopilotResponse, error) {
	if kind == AutopilotKindSpeech {
		message += "\n" + autopilotSpeechDecisionInstruction
	}
	prompt := s.Prompt
	if strings.TrimSpace(prompt.ID) == "" {
		prompt, _ = BuiltinPromptSetByID(DefaultPromptSetID)
	}
	system := composeAutopilotSystem(
		prompt,
		s.Memories,
		s.Patterns,
		s.Capabilities,
		s.MotionContext,
		s.ConversationContext,
		kind,
		s.PromptBudget,
	)
	messages := capabilityMessages(system, request.History, message, s.Capabilities)
	temperature := s.Temperature
	if temperature <= 0 {
		temperature = 0.45
	}
	if temperature > 1.2 {
		temperature = 1.2
	}
	raw, err := s.Provider.StreamChat(ctx, llm.ChatRequest{
		CompactJSON:            s.Capabilities.compactMotionJSON(),
		Messages:               messages,
		HistoryMessagesDropped: request.HistoryMessagesDropped + composedHistoryDropped(request.History, messages),
		Model:                  s.Model,
		Temperature:            temperature,
		TopP:                   chatTopP,
		RepeatPenalty:          chatRepeatPenalty,
		RepeatLastN:            chatRepeatLastN,
		MaxTokens:              s.MaxTokens,
		ReasoningMode:          s.ReasoningMode,
		ReasoningBudgetTokens:  s.ReasoningBudgetTokens,
		JSONSchema:             autopilotPatternSchema(s.Patterns, s.Capabilities, s.MotionContext, kind),
	}, nil)
	truncated := errors.Is(err, llm.ErrOutputTruncated)
	if err != nil && !truncated {
		return AutopilotResponse{}, err
	}
	nextCheck := 0
	if s.autoTiming(kind) {
		raw, nextCheck = takeNextCheck(raw)
	}
	response, parseErr := s.parse(raw, kind)
	if parseErr == nil {
		response.NextCheckSeconds = nextCheck
		return response, ctx.Err()
	}
	if s.SingleAttempt {
		return AutopilotResponse{}, parseErr
	}
	if s.Capabilities.PreserveConversationText {
		return AutopilotResponse{}, &llm.CloudError{Kind: "incomplete"}
	}
	var patternErr unknownPatternError
	if errors.As(parseErr, &patternErr) {
		// The model selected outside the turn-specific autonomous catalog. A live
		// 26B repeated the same unavailable ID during repair, doubling decision
		// latency without recovering. Let the existing planner fallback choose a
		// bounded target immediately; interactive chat retains its repair path.
		return AutopilotResponse{}, parseErr
	}
	if truncated {
		parseErr = fmt.Errorf("autopilot response was truncated before valid JSON: %w", parseErr)
	}
	if err := ctx.Err(); err != nil {
		return AutopilotResponse{}, err
	}
	return s.repairPatternResponse(ctx, kind, prompt.ID, messages, raw, parseErr)
}

// completeRoutedAutopilot sends a turn to its own contract: tempo when only a
// VacuGlide plays (ADR 0071), or the continuous Layered and Creative v2 ones.
func (s AutopilotService) completeRoutedAutopilot(ctx context.Context, kind AutopilotKind, request Request, localPlan bool) (AutopilotResponse, bool, error) {
	if tempoLeadsContext(s.MotionContext) && (s.Capabilities.Motion || kind == AutopilotKindSpeech) {
		response, err := s.completeTempoAutopilot(ctx, request, kind)
		return response, true, err
	}
	if !s.Capabilities.Motion {
		return AutopilotResponse{}, false, nil
	}
	if s.Capabilities.MotionMode == MotionModeLayered || s.Capabilities.MotionMode == MotionModeCreativeV2 {
		response, err := s.completeLayeredAutopilot(ctx, kind, request, localPlan)
		return response, true, err
	}
	return AutopilotResponse{}, false, nil
}

func (s AutopilotService) repairPatternResponse(ctx context.Context, kind AutopilotKind, promptID string, messages []llm.Message, raw string, parseErr error) (AutopilotResponse, error) {
	repairContext := truncateUTF8Bytes(strings.TrimSpace(raw), 4096)
	if repairContext == "" {
		repairContext = emptyRepairContext
	}
	repairMessages := append([]llm.Message(nil), messages...)
	repairMessages = append(repairMessages, llm.Message{Role: "assistant", Content: repairContext})
	repairMessages = append(repairMessages, llm.Message{
		Role:    "user",
		Content: autopilotRepairPrompt(promptID, kind, parseErr),
	})
	repairedRaw, repairErr := s.Provider.StreamChat(ctx, llm.ChatRequest{
		CompactJSON:          s.Capabilities.compactMotionJSON(),
		Messages:             repairMessages,
		PreserveTailMessages: 3,
		Model:                s.Model,
		Temperature:          0,
		MaxTokens:            s.MaxTokens,
		ReasoningMode:        "off",
		JSONSchema:           autopilotPatternSchema(s.Patterns, s.Capabilities, s.MotionContext, kind),
	}, nil)
	if repairErr != nil && !errors.Is(repairErr, llm.ErrOutputTruncated) {
		return AutopilotResponse{}, fmt.Errorf("repair Autopilot response: %w", repairErr)
	}
	nextCheck := 0
	if s.autoTiming(kind) {
		repairedRaw, nextCheck = takeNextCheck(repairedRaw)
	}
	repaired, repairParseErr := s.parse(repairedRaw, kind)
	if repairParseErr != nil {
		return AutopilotResponse{}, fmt.Errorf("autopilot response stayed malformed after repair: %w", repairParseErr)
	}
	repaired.Repaired = true
	repaired.NextCheckSeconds = nextCheck
	return repaired, ctx.Err()
}

// autoTiming reports whether this turn asks for next_check_seconds. Speech
// keeps its own cadence.
func (s AutopilotService) autoTiming(kind AutopilotKind) bool {
	return kind == AutopilotKindMotion && s.Capabilities.AutoTiming
}

func (s AutopilotService) parse(raw string, kind AutopilotKind) (AutopilotResponse, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return AutopilotResponse{}, errors.New("autopilot response is empty")
	}
	response, err := decodeAutopilotResponse(raw, kind)
	if err != nil {
		return AutopilotResponse{}, err
	}
	if s.autoTiming(kind) && response.Next == "" {
		// next_check_seconds replaces the category in this contract. The
		// category remains the scheduler's fallback when no horizon arrives.
		response.Next = AutopilotTimingNormal
	}
	if !validAutopilotTiming(response.Next) {
		return AutopilotResponse{}, fmt.Errorf("unknown Autopilot timing %q", response.Next)
	}
	// Reuse the interactive semantic validator with an inert non-empty reply.
	// Capability enforcement happens before validation, so a speech authority
	// that did not advertise motion cannot smuggle it through malformed output.
	validated := AssistantResponse{Reply: "autopilot", Motion: response.Motion}
	enforceCapabilities(&validated, s.Capabilities)
	var currentSpeed *int
	if s.MotionContext != nil && s.MotionContext.Running && s.MotionContext.SpeedPercent >= 1 &&
		s.MotionContext.SpeedPercent <= 100 {
		speed := s.MotionContext.SpeedPercent
		currentSpeed = &speed
	}
	preserveCurrentPatternSpeed(&validated, currentSpeed)
	patternsEnabled := s.Capabilities.Motion && s.Capabilities.Patterns
	dynamicEnabled := s.Capabilities.Motion && s.Capabilities.MotionMode == MotionModeDynamic
	// Give repair the complete effective-envelope invariant on its first failure.
	// Running updates often preserve their outer span, which the field-local
	// range validator cannot see; reporting only "20-100" led small local models
	// to repair an inner floor into a still-invalid value above a narrow span.
	if dynamicEnabled {
		if err := validateDynamicSpanEnvelopeState(validated.Motion, s.MotionContext); err != nil {
			return AutopilotResponse{}, err
		}
	}
	if err := validateAssistantResponse(&validated, s.Patterns, patternsEnabled, dynamicEnabled); err != nil {
		return AutopilotResponse{}, err
	}
	if err := validateAutopilotMotionChoice(kind, s.MotionContext, validated.Motion, dynamicEnabled); err != nil {
		return AutopilotResponse{}, err
	}
	response.Motion = validated.Motion
	if err := normalizeAutopilotSpeechVariability(&response, kind); err != nil {
		return AutopilotResponse{}, err
	}
	return response, nil
}

func validateAutopilotMotionChoice(
	kind AutopilotKind,
	context *MotionContext,
	command *MotionCommand,
	dynamicEnabled bool,
) error {
	if command != nil {
		switch command.Action {
		case MotionActionNone, MotionActionTarget, MotionActionUpdate:
		default:
			return errors.New("autopilot motion action must be target, update, or none")
		}
	}
	if kind != AutopilotKindMotion || context == nil || context.Running || context.Paused {
		return nil
	}
	if command != nil && command.Action != MotionActionNone {
		return nil
	}
	if dynamicEnabled {
		return errors.New("autopilot cannot hold before its first motion target; provide a Dynamic update with speed and geometry")
	}
	return errors.New("autopilot cannot hold before its first motion target; provide an enabled pattern target")
}

func decodeAutopilotResponse(raw string, kind AutopilotKind) (AutopilotResponse, error) {
	switch kind {
	case AutopilotKindMotion:
		var wire struct {
			Intent      string          `json:"intent,omitempty"`
			Motion      *MotionCommand  `json:"motion,omitempty"`
			Next        AutopilotTiming `json:"next"`
			Variability string          `json:"variability,omitempty"`
		}
		if err := decodeAutopilotJSON(raw, &wire); err != nil {
			return AutopilotResponse{}, err
		}
		response := AutopilotResponse{
			Intent: strings.TrimSpace(wire.Intent), Motion: wire.Motion, Next: wire.Next,
			Variability: strings.TrimSpace(wire.Variability),
		}
		if response.Intent == "" {
			return AutopilotResponse{}, errors.New("autopilot motion intent is required")
		}
		if !validAutopilotVariability(response.Variability) {
			return AutopilotResponse{}, fmt.Errorf("unknown Autopilot variability %q", response.Variability)
		}
		return response, nil
	case AutopilotKindSpeech:
		return decodeAutopilotSpeech(raw)
	default:
		return AutopilotResponse{}, fmt.Errorf("unknown Autopilot kind %q", kind)
	}
}

func decodeAutopilotSpeech(raw string) (AutopilotResponse, error) {
	var wire struct {
		Intent      string          `json:"intent,omitempty"`
		Reply       *string         `json:"reply"`
		Motion      *MotionCommand  `json:"motion,omitempty"`
		Next        AutopilotTiming `json:"next"`
		Variability string          `json:"variability,omitempty"`
	}
	if err := decodeAutopilotJSON(raw, &wire); err != nil {
		return AutopilotResponse{}, err
	}
	if wire.Reply == nil {
		return AutopilotResponse{}, errors.New("autopilot speech reply is required")
	}
	response := AutopilotResponse{Reply: strings.TrimSpace(*wire.Reply), Motion: wire.Motion, Next: wire.Next, Variability: strings.TrimSpace(wire.Variability)}
	if response.Reply == "" {
		// The explicit empty reply is the model's choice to stay quiet. Intent is
		// free-form planning text, not language the backend classifies or matches.
		if strings.TrimSpace(wire.Intent) == "" || *wire.Reply != "" || response.Motion != nil || response.Next != AutopilotTimingLater {
			return AutopilotResponse{}, errors.New("a quiet check-in requires empty reply, later timing and no motion")
		}
	}
	return response, nil
}

func normalizeAutopilotSpeechVariability(response *AutopilotResponse, kind AutopilotKind) error {
	if kind != AutopilotKindSpeech {
		return nil
	}
	if response.Motion != nil && (response.Motion.Action == MotionActionTarget || response.Motion.Action == MotionActionUpdate) {
		if !validAutopilotVariability(response.Variability) {
			return fmt.Errorf("autopilot speech target requires settled, normal, or restless variability, got %q", response.Variability)
		}
		return nil
	}
	// Variability has no meaning without admitted target motion. Clear it after
	// capability enforcement so an unadvertised motion object stays inert instead
	// of leaking a scheduler preference.
	response.Variability = ""
	return nil
}

func decodeAutopilotJSON(raw string, destination any) error {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("autopilot response must be strict JSON: %w", err)
	}
	var extra struct{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("autopilot response must contain exactly one JSON object")
	}
	return nil
}

func validAutopilotTiming(timing AutopilotTiming) bool {
	return timing == AutopilotTimingSoon || timing == AutopilotTimingNormal || timing == AutopilotTimingLater
}

func validAutopilotVariability(variability string) bool {
	return variability == "settled" || variability == "normal" || variability == "restless"
}

func composeAutopilotSystem(
	set PromptSet,
	memories []string,
	patterns []PatternChoice,
	capabilities Capabilities,
	motionContext *MotionContext,
	conversationContext *ConversationContext,
	kind AutopilotKind,
	budget ...PromptBudgetSettings,
) string {
	composition := composePrompt(set, memories, patterns, capabilities, motionContext, conversationContext, budget...)
	sections := make([]string, 0, len(composition.Sections))
	for _, section := range composition.Sections {
		switch section.ID {
		case "behavior":
			sections = append(sections, section.Text)
			if kind == AutopilotKindMotion {
				sections = append(sections, autopilotMotionAuthority)
			}
		case "response_contract":
			sections = append(sections, autopilotContract(kind, capabilities))
		case "pattern_catalog":
			sections = append(sections, autopilotCatalog(patterns, kind, capabilities.AutoTiming))
		case "output_guard":
			sections = append(sections, autopilotOutputGuard(kind, capabilities))
		case "motion_context":
			// AutopilotMotionMessage and AutopilotSpeechMessage carry the
			// authoritative state for their dedicated contracts. Interactive
			// start/target instructions contradict Autopilot's update-only
			// authority and must not enter this prompt.
			continue
		case "voice_check", "reply_length":
			if kind == AutopilotKindSpeech {
				sections = append(sections, "The following style guidance applies only if you choose to speak; it does not require a reply.\n"+section.Text)
			}
		case "voice_identity", "reaction_style", "language_reminder":
			if kind == AutopilotKindSpeech {
				sections = append(sections, section.Text)
			}
		default:
			sections = append(sections, section.Text)
		}
	}
	return strings.Join(sections, "\n\n")
}

func autopilotContract(kind AutopilotKind, capabilities Capabilities) string {
	var builder strings.Builder
	builder.WriteString("Return exactly one JSON object and no markdown, code fences, prose outside JSON, or extra keys.\n")
	if kind == AutopilotKindSpeech {
		builder.WriteString(autopilotSpeechDecisionContract)
	} else if capabilities.AutoTiming {
		fmt.Fprintf(&builder, `The object requires "intent":"<one brief motion concept>", "next_check_seconds":<whole number %d-%d>, and "variability":"settled"|"normal"|"restless". Choose the intent before encoding motion fields. Do not include a "reply" field.`,
			autoTimingFloor(capabilities.AutoTimingFloor), config.AutopilotAutoTimingMaxSeconds)
	} else {
		builder.WriteString(`The object requires "intent":"<one brief motion concept>", "next":"soon"|"normal"|"later", and "variability":"settled"|"normal"|"restless". Choose the intent before encoding motion fields. Do not include a "reply" field.`)
	}
	if capabilities.AutoTiming && kind == AutopilotKindMotion {
		builder.WriteString("\nnext_check_seconds is how long this stretch plays before motion is reconsidered. The scheduler applies it within those bounds and varies it slightly.\n")
	} else if capabilities.MotionMode == MotionModeDynamic && kind == AutopilotKindMotion {
		builder.WriteString("\nThe timing value is a relative fallback preference. segment_seconds is allowed only inside dynamic motion and stays inside the supplied user bounds.\n")
	} else {
		builder.WriteString("\nThe timing value is a relative preference only. Never emit seconds, a duration, or a deadline.\n")
	}
	builder.WriteByte('\n')
	if !capabilities.Motion {
		builder.WriteString(`Motion control is unavailable for this turn. Do not include a "motion" field.`)
		return builder.String()
	}
	if capabilities.MotionMode == MotionModeDynamic {
		builder.WriteString(`The optional "motion" value may be {"action":"none"} or use action "update" to provide or change Dynamic motion. Never use "start", "target", or "stop".`)
	} else {
		builder.WriteString(`The optional "motion" value may be {"action":"none"} or use action "target" to change active motion. Never use "start", "update", or "stop".`)
	}
	if kind == AutopilotKindSpeech {
		builder.WriteString(` A target motion requires "variability":"settled"|"normal"|"restless"; omit variability when motion is omitted or uses "none".`)
	}
	builder.WriteString("\nOmitted target fields preserve the live target. Never invent device commands, pattern IDs, URLs, or transport details.")
	if capabilities.MotionMode == MotionModeDynamic {
		builder.WriteString(` Dynamic updates may contain speed_percent; center_percent with span_percent or 2-6 named anchors; span_min_percent with span_profile "breathe", "wander", "contrast", or "steady"; variation_percent; segment_seconds; or 2-4 sections. A variable span profile requires span_min_percent of at least 20 and strictly below the effective widest span; widen span_percent in the same update if needed. Each section uses center/span or anchors plus optional span envelope, variation_percent, and cycles. Sections replace single-phrase geometry. Use anchors or center/span, never both.`)
		return builder.String()
	}
	if capabilities.Patterns {
		builder.WriteString(` Pattern selects shape and speed_percent selects pace. A pattern_id may omit speed_percent to preserve the live pace; include both only when changing both.`)
	} else {
		builder.WriteString(` Pattern selection is unavailable. Do not include "pattern_id"; use "speed_percent" for pace changes.`)
	}
	if capabilities.AreaFocus {
		builder.WriteString(` "area" may be "tip", "shaft", "base", or "full".`)
	} else {
		builder.WriteString(` Area focus is unavailable. Do not include "area".`)
	}
	return builder.String()
}

func autopilotOutputGuard(kind AutopilotKind, capabilities Capabilities) string {
	if kind == AutopilotKindSpeech {
		if capabilities.Motion {
			return `FINAL OUTPUT: return only {"intent":"<what this line adds>","reply":"<one short in-character line>","next":"soon|normal|later"} plus optional allowed target "motion" with matching "variability", or {"intent":"quiet","reply":"","next":"later"} with no motion.`
		}
		return `FINAL OUTPUT: return only {"intent":"<what this line adds>","reply":"<one short in-character line>","next":"soon|normal|later"}, or {"intent":"quiet","reply":"","next":"later"} when there is nothing useful to add. No motion.`
	}
	if capabilities.AutoTiming {
		return `FINAL OUTPUT: return only {"intent":"<brief motion concept>","next_check_seconds":<seconds>,"variability":"settled|normal|restless"} plus optional allowed "motion". No reply text.`
	}
	return `FINAL OUTPUT: return only {"intent":"<brief motion concept>","next":"soon|normal|later","variability":"settled|normal|restless"} plus optional allowed "motion". No reply text.`
}

func autopilotRepairPrompt(promptID string, kind AutopilotKind, parseError error) string {
	preserveSpeech := ""
	if kind == AutopilotKindSpeech {
		preserveSpeech = "\n" + repairLanguageInstruction(promptID) + " Preserve the selected voice and persona. If only JSON structure or timing is invalid, keep the valid reply text unchanged. If correcting motion requires different wording, change only what is needed to make the reply truthful."
	}
	return fmt.Sprintf(`Repair your previous MagicHandy Autopilot %s response.

Return exactly one JSON object matching the Autopilot contract in the system prompt. Do not add markdown, comments, code fences, or extra keys.%s

Validation error:
%s

Prompt set:
%s`, kind, preserveSpeech, strings.TrimSpace(parseError.Error()), promptID)
}

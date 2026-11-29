package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/chatapp"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/persona"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

type chatStreamRequest struct {
	SessionID string `json:"session_id,omitempty"`
	Message   string `json:"message"`
	// History remains accepted for client compatibility. The handler ignores
	// it and rebuilds model history from the selected canonical session.
	History []llm.Message `json:"history,omitempty"`
	// MotionOwner is set by a chat beside an open video when something other
	// than the chat drives the device: "script" or "off". The turn is then
	// chat-only and the model is told who drives (ADR 0032).
	MotionOwner string `json:"motion_owner,omitempty"`
}

// chatTurnSettings applies a request's motion owner to this turn's copy of the
// settings: while a video's script or the viewer's Off choice owns the device,
// the turn is chat-only.
func chatTurnSettings(settings config.Settings, owner string) (config.Settings, chat.MotionHolder) {
	holder, _ := chatMotionHolder(owner)
	if holder != chat.MotionHolderSettings {
		settings.LLM.MotionGenerationMode = config.LLMMotionModeOff
	}
	return settings, holder
}

// admitChatTurn checks that this tab may start a turn now: it holds control,
// the session resolves, and the request carries the current Stop sequence.
func (s *Server) admitChatTurn(w http.ResponseWriter, r *http.Request, requested string) (string, uint64, bool) {
	if !s.requireController(w, r) {
		return "", 0, false
	}
	sessionID, err := s.chatWorkspace.ResolveActive(r.Context(), requested)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return "", 0, false
	}
	if strings.TrimSpace(r.Header.Get(stopSequenceHeader)) == "" {
		writeError(w, http.StatusConflict, errors.New("chat requires the current Emergency Stop sequence"))
		return "", 0, false
	}
	stopSequence, err := s.requestStopSequence(r)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return "", 0, false
	}
	return sessionID, stopSequence, true
}

// chatMotionHolder maps a request's motion owner onto the prompt layer.
func chatMotionHolder(owner string) (chat.MotionHolder, bool) {
	switch owner {
	case "":
		return chat.MotionHolderSettings, true
	case "script":
		return chat.MotionHolderVideoScript, true
	case "off":
		return chat.MotionHolderVideoOff, true
	default:
		return chat.MotionHolderSettings, false
	}
}

type chatMotionDispatch struct {
	Applied bool                     `json:"applied"`
	Action  string                   `json:"action,omitempty"`
	Engine  motion.ActiveMotionState `json:"engine,omitempty"`
	Error   string                   `json:"error,omitempty"`
}

type interactiveChatPromptContext struct {
	UserRequests        []chat.RecentUserRequest
	Capabilities        chat.Capabilities
	History             []llm.Message
	HistoryOmitted      int
	ConversationContext *chat.ConversationContext
	CurrentMood         chat.Mood
	Lore                persona.LoreSelection
	// Persona is the active session's persona, or nil for the global axis values.
	// It is carried so the status event and per-message provenance can report who
	// the reply came from without resolving it a second time.
	Persona *persona.Persona
	// HistoryAt says when each History message was logged, in the same order;
	// a zero time is unknown.
	HistoryAt []time.Time
}

type sseEmitter func(string, any) error

func (s *Server) handleChatStream(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeChatStreamRequest(w, r)
	if !ok {
		return
	}
	settings, _ := s.store.Snapshot()
	sourceSettings := settings
	localDefaults := settings.LLM.LocalSettings()
	settings.LLM = settings.LLM.ConversationSettings()
	// Stop is a global safety action. It must not depend on chat storage, the
	// selected tab, controller ownership, or an available model.
	if isChatStopMessage(body.Message) && !s.usesReversibleChatPause(settings, body) {
		s.handleChatStopFastPath(w, r, body.SessionID, body.Message, settings.LLM)
		return
	}
	settings, motionHolder := chatTurnSettings(settings, body.MotionOwner)
	sessionID, stopSequence, ok := s.admitChatTurn(w, r, body.SessionID)
	if !ok {
		return
	}
	chatCtx, finishChat, err := s.chatWorkspace.BeginTurn(r.Context(), sessionID)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	defer finishChat()
	chatCtx = s.withManualVibrationResume(chatCtx, settings, stopSequence)
	s.chatRepair.clear()
	if settings.LLM.AdvancedMotion() {
		chatCtx = s.guardHostedChat(chatCtx)
	}
	chatCtx, activityID, started, ordinaryRepair := s.admitInteractiveEdgeChat(chatCtx, settings, motionHolder, sessionID)
	defer s.modes.NotifyChatActivityComplete(activityID)
	chatCtx = s.withOptionalChatRepair(chatCtx, settings.LLM.AdvancedMotion() && ordinaryRepair, sessionID, stopSequence, sourceSettings)

	promptContext, err := s.loadInteractiveChatPromptContext(chatCtx, sessionID, settings.LLM, body.Message)
	if err != nil {
		s.writeChatStorageError(w, err)
		return
	}
	service, ok := s.prepareInteractiveChatService(chatCtx, w, r, settings, sessionID, motionHolder, promptContext)
	if !ok {
		return
	}
	capabilities := *service.Capabilities
	reviewBefore := s.beforeChatReview(settings.LLM, capabilities)
	emit, userSeq, ok := s.beginInteractiveChatStream(w, r, settings.LLM, service.Prompt.ID, sessionID, body.Message, promptContext)
	if !ok {
		return
	}
	preparation := time.Since(started)
	diagnostics := interactiveDiagnostics(settings.LLM, service.Prompt.ID, promptContext.Persona)
	request := chat.Request{
		Message:                body.Message,
		History:                promptContext.History,
		HistoryMessagesDropped: promptContext.HistoryOmitted,
		ReadUserHistory:        s.chatLog.UserHistoryBefore(sessionID, userSeq),
	}
	bindChatRepair(chatCtx, userSeq, service, settings.LLM, promptContext)
	result, ok, completionErr := s.completeInteractiveChat(chatCtx, settings.LLM, service, request, emit, started, preparation, &diagnostics)
	if !ok {
		return
	}
	if ordinaryRepair && !result.RepairAttempted && shouldRetryDeclinedChat(settings.LLM, completionErr) && !s.chatCanceled(chatCtx, stopSequence) {
		result, ok, completionErr = s.retryDeclinedChat(chatCtx, stopSequence, localDefaults, settings, service, request, promptContext, sessionID, emit, started, &diagnostics)
		if !ok {
			return
		}
	}
	result.UserSeq = userSeq
	applyPersonaStartingArea(&result, capabilities, promptContext.Persona)
	completed := s.emitChatCompletionResult(chatCtx, stopSequence, emit, result, completionErr, sessionID,
		diagnostics,
		promptContext.CurrentMood, started)
	s.reviewCompletedChat(chatCtx, completed, reviewBefore, stopSequence, activityID, body.Message)
}

func (s *Server) beginInteractiveChatStream(
	w http.ResponseWriter,
	r *http.Request,
	settings config.LLMSettings,
	promptID string,
	sessionID string,
	message string,
	promptContext interactiveChatPromptContext,
) (sseEmitter, int64, bool) {
	emit := s.clientChatEmitter(w, r)
	// Persist before starting SSE so canonical history failure cannot produce
	// an untracked model turn. The seq rides the status event for client sync.
	userSeq, err := s.chatLog.AppendTo(sessionID, chat.MessageRoleUser, message, clientIDFromRequest(r), nil)
	if err != nil {
		s.writeChatStorageError(w, err)
		return nil, 0, false
	}
	setSSEHeaders(w)
	if err := emitChatStarted(emit, settings, promptID, sessionID, userSeq, promptContext.CurrentMood, promptContext.Persona); err != nil {
		return nil, 0, false
	}
	return emit, userSeq, true
}

func (s *Server) interruptChatSpeech(settings config.VoiceSettings) {
	if !settings.SpeakReplies || settings.ChatSpeechPolicy != config.ChatSpeechInterrupt || s.voice == nil {
		return
	}
	canceled := s.voice.CancelPending(voice.RoleTTS)
	if len(canceled) > 0 {
		s.logger.Debug("chat interrupted pending speech", "request_count", len(canceled))
	}
}

func (s *Server) beginChatActivity(settings config.VoiceSettings) (uint64, time.Time) {
	activity, started, _ := s.beginEdgeChatActivity(settings, "")
	return activity, started
}

func (s *Server) completeInteractiveChat(
	ctx context.Context,
	settings config.LLMSettings,
	service chat.Service,
	request chat.Request,
	emit sseEmitter,
	started time.Time,
	preparation time.Duration,
	diagnostics *chat.MessageDiagnostics,
) (chat.Result, bool, error) {
	waitStopSequence := s.stopSequence.Load()
	providerCtx, schedulerWait, releaseLLM, err := s.acquireProviderRequest(ctx, llmRequestInteractive, settings)
	if err != nil {
		message := s.chatInterruptionMessage(ctx, waitStopSequence, err)
		if message == "" {
			message = err.Error()
		}
		_ = emit("error", map[string]string{"message": message})
		_ = emit("done", map[string]any{"ok": false})
		return chat.Result{}, false, err
	}
	defer releaseLLM()
	timedProvider := newTimedLLMProvider(service.Provider)
	service.Provider = timedProvider
	result, completionErr := service.Complete(providerCtx, request, func(event chat.StreamEvent) error {
		if event.Type == "repair_start" {
			if err := s.activateChatRepair(ctx); err != nil {
				return err
			}
		}
		return emitChatStreamEvent(emit, event)
	})
	if providerCtx.Err() != nil {
		completionErr = context.Cause(providerCtx)
	}
	releaseLLM()
	timedProvider.applyDiagnostics(diagnostics, started, preparation, schedulerWait)
	if (completionErr != nil || result.Malformed || result.RepairAttempted) && result.Input == nil {
		result.Input = timedProvider.initialRequest
	}
	return result, true, completionErr
}

// interactiveDiagnostics is the bounded, non-secret provenance stored on the
// assistant row. Recording the persona name beside its id is what keeps a
// transcript readable after the persona is renamed or deleted, and it is what a
// mid-conversation persona divider is derived from.
func interactiveDiagnostics(settings config.LLMSettings, promptID string, active *persona.Persona) chat.MessageDiagnostics {
	diagnostics := chat.MessageDiagnostics{
		Source:    "interactive",
		Provider:  settings.Provider,
		Model:     settings.Model,
		PromptSet: promptID,
	}
	if active != nil {
		diagnostics.PersonaID = active.ID
		diagnostics.PersonaName = active.Name
	}
	return diagnostics
}

func decodeChatStreamRequest(w http.ResponseWriter, r *http.Request) (chatStreamRequest, bool) {
	var body chatStreamRequest
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return chatStreamRequest{}, false
	}
	message, err := chat.ValidateUserMessage(body.Message)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return chatStreamRequest{}, false
	}
	if _, ok := chatMotionHolder(body.MotionOwner); !ok {
		writeError(w, http.StatusBadRequest, errors.New(`motion_owner must be "script", "off" or empty`))
		return chatStreamRequest{}, false
	}
	body.Message = message
	return body, true
}

func (s *Server) resolveInteractiveChatPersonalization(ctx context.Context, promptID string) (chat.PromptSet, []string, string, error) {
	prompt, ok, err := s.personalization.prompts.ResolveContext(ctx, promptID)
	if err != nil {
		return chat.PromptSet{}, nil, "prompt set", err
	}
	if !ok {
		// A deleted or unknown selection falls back to the bundled default so
		// chat keeps working; the status event reports what actually ran.
		prompt, _ = chat.BuiltinPromptSetByID(chat.DefaultPromptSetID)
	}
	memories, err := s.personalization.memory.PromptTextsContext(ctx)
	if err != nil {
		return chat.PromptSet{}, nil, "memory", err
	}
	return prompt, memories, "", nil
}

func (s *Server) loadInteractiveChatPromptContext(ctx context.Context, sessionID string, settings config.LLMSettings, currentMessage ...string) (interactiveChatPromptContext, error) {
	active, err := s.sessionPersonaContext(ctx, sessionID)
	if err != nil {
		return interactiveChatPromptContext{}, err
	}
	capabilities := chatCapabilities(settings, active)
	var loggedHistory []chat.LogMessage
	var historyOmitted int
	if capabilities.HistoryMessages > 0 {
		loggedHistory, historyOmitted, err = s.chatLog.RecentPromptHistoryContext(ctx, sessionID, capabilities.HistoryMessages, capabilities.HistoryBytes)
	} else {
		loggedHistory, historyOmitted, err = s.chatLog.RecentCompactPromptHistoryContext(ctx, sessionID)
	}
	if err != nil {
		return interactiveChatPromptContext{}, err
	}
	result := interactiveChatPromptContext{
		Capabilities:   capabilities,
		History:        make([]llm.Message, 0, len(loggedHistory)),
		HistoryOmitted: historyOmitted,
		Persona:        active,
	}
	if result.Capabilities.MotionMode == chat.MotionModeLayered || result.Capabilities.MotionMode == chat.MotionModeCreativeV2 {
		result.UserRequests, err = s.chatLog.RecentUserRequestTimelineContext(ctx, sessionID)
		if err != nil {
			return interactiveChatPromptContext{}, err
		}
	}
	for _, message := range loggedHistory {
		result.History = append(result.History, llm.Message{Role: message.Role, Content: message.Content})
		at, _ := time.Parse(time.RFC3339Nano, message.CreatedAt)
		result.HistoryAt = append(result.HistoryAt, at)
	}
	if result.Capabilities.Voice == chat.VoiceUtility {
		return result, nil
	}
	persisted, err := s.chatLog.ReadPromptContext(ctx, sessionID)
	if err != nil {
		return interactiveChatPromptContext{}, err
	}
	result.Capabilities.MoodTracking = true
	result.CurrentMood = persisted.CurrentMood
	description, personaName := settings.PersonaDescription, ""
	if active != nil {
		// A persona's own description replaces the global one rather than joining
		// it: two partner descriptions in one prompt is a contradiction, not extra
		// context. An empty persona description falls back to the global value so
		// selecting a persona never silently discards what the user wrote.
		if active.Description != "" {
			description = active.Description
		}
		personaName = active.Name
		recentText := make([]string, 0, len(loggedHistory)+1)
		for _, message := range loggedHistory {
			recentText = append(recentText, message.Content)
		}
		if len(currentMessage) > 0 && strings.TrimSpace(currentMessage[0]) != "" {
			recentText = append(recentText, currentMessage[0])
		}
		result.Lore, err = s.personas.SelectLore(ctx, active.ID, recentText)
		if err != nil {
			return interactiveChatPromptContext{}, fmt.Errorf("resolve persona lore: %w", err)
		}
	}
	result.ConversationContext = &chat.ConversationContext{
		PersonaDescription:     description,
		PersonaName:            personaName,
		PersonaLore:            result.Lore.Texts,
		UserAnatomy:            settings.UserAnatomy,
		CustomAnatomy:          settings.CustomAnatomy,
		CurrentMood:            persisted.CurrentMood,
		RecentAssistantReplies: persisted.RecentAssistantReplies,
	}
	return result, nil
}

func effectivePersonaPromptSet(globalPromptID string, active *persona.Persona) string {
	if active != nil && strings.TrimSpace(active.PromptSetID) != "" {
		return active.PromptSetID
	}
	return globalPromptID
}

func applyPersonaStartingArea(result *chat.Result, capabilities chat.Capabilities, active *persona.Persona) {
	if result == nil || result.Response.Motion == nil || active == nil || !capabilities.AreaFocus {
		return
	}
	command := result.Response.Motion
	if command.Action != chat.MotionActionStart || command.Area != "" ||
		active.DefaultFocusArea == "" || active.DefaultFocusArea == chat.AreaZoneFull {
		return
	}
	command.Area = active.DefaultFocusArea
}

// sessionPersona resolves the persona bound to one conversation. No binding and
// an explicitly deleted row resolve to nil; datastore failures are returned so
// a selected conservative persona cannot silently become the global language
// profile for one turn.
func (s *Server) sessionPersona(sessionID string) (*persona.Persona, error) {
	return s.sessionPersonaContext(context.Background(), sessionID)
}

func (s *Server) sessionPersonaContext(ctx context.Context, sessionID string) (*persona.Persona, error) {
	if s.personas == nil || s.chatLog == nil {
		return nil, errors.New("persona store is unavailable")
	}
	personaID, err := s.chatLog.SessionPersonaContext(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("read chat session persona: %w", err)
	}
	if personaID == "" {
		return nil, nil
	}
	item, err := s.personas.Get(ctx, personaID)
	if errors.Is(err, persona.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("resolve chat session persona: %w", err)
	}
	return &item, nil
}

func emitChatStarted(emit sseEmitter, settings config.LLMSettings, promptID, sessionID string, userSeq int64, currentMood chat.Mood, active *persona.Persona) error {
	payload := map[string]any{
		"state":        "streaming",
		"provider":     settings.Provider,
		"model":        settings.Model,
		"prompt_set":   promptID,
		"session_id":   sessionID,
		"user_seq":     userSeq,
		"current_mood": currentMood,
	}
	if active != nil {
		payload["persona_id"] = active.ID
		payload["persona_name"] = active.Name
	}
	return emit("status", payload)
}

func emitChatStreamEvent(emit sseEmitter, event chat.StreamEvent) error {
	switch event.Type {
	case "repair_start", "local_repair_start":
		return emit("status", map[string]any{"state": "repairing_response"})
	case "delta", "repair_delta":
		return emit(event.Type, map[string]any{
			"phase": event.Phase,
			"text":  event.Text,
		})
	case "malformed":
		return emit("malformed", map[string]any{
			"repaired":    false,
			"recoverable": true,
			"phase":       event.Phase,
			"error":       event.Error,
		})
	default:
		return nil
	}
}

func managedLlamaReasoningBudget(settings config.LLMSettings, runtimeCurrent bool) int {
	if settings.Provider != config.LLMProviderLlamaCPP ||
		settings.LlamaCPPMode != config.LlamaCPPModeManaged ||
		settings.ReasoningMode != config.LLMReasoningAuto || !runtimeCurrent || settings.MaxOutputTokens < 2 {
		return 0
	}
	return settings.MaxOutputTokens / 2
}

func (s *Server) emitChatCompletionResult(ctx context.Context, stopSequence uint64, emit sseEmitter, result chat.Result, err error, sessionID string, diagnostics chat.MessageDiagnostics, currentMood chat.Mood, started time.Time) (completed bool) {
	result, err = s.retainChatFailure(ctx, stopSequence, sessionID, result, err, diagnostics)
	if s.emitChatCompletionError(ctx, stopSequence, emit, result, err, diagnostics) {
		return
	}
	if s.chatCanceled(ctx, stopSequence) {
		s.emitChatCancellationAt(ctx, stopSequence, emit, false)
		return
	}
	if result.Malformed {
		_ = emit("malformed", map[string]any{
			"repaired":    false,
			"recoverable": false,
			"error":       result.MalformedError,
		})
		_ = emit("done", map[string]any{"ok": false, "malformed": true})
		return
	}
	if result.Repaired {
		_ = emit("malformed", map[string]any{
			"repaired":    true,
			"recoverable": false,
			"error":       result.MalformedError,
		})
	}

	// Lockstep delivery ordering (ADR 0003): stage the reply before emitting it.
	// The Stop epoch check linearizes acceptance before the database commit; Stop
	// itself never waits on SQLite. Other clients cannot observe a staged row.
	replySeq, currentMood, diagnostics, appendErr := s.persistPendingChatCompletion(sessionID, result, diagnostics, currentMood, started)
	if appendErr != nil {
		s.logger.Warn("chat log append failed", "role", chat.MessageRoleAssistant, "error", appendErr)
		_ = emit("error", map[string]string{"message": "Chat history is unavailable; the reply was not applied."})
		_ = emit("done", map[string]any{"ok": false})
		return
	}
	replyCommitted := false
	defer func() {
		if !replyCommitted {
			s.deletePendingChatReply(replySeq)
		}
	}()
	if s.chatCanceled(ctx, stopSequence) {
		s.emitChatCancellationAt(ctx, stopSequence, emit, false)
		return
	}

	if err := emit("message", map[string]any{
		"reply":             result.Response.Reply,
		"repaired":          result.Repaired,
		"semantic_fallback": result.SemanticFallback,
		"initial_malformed": result.InitialMalformed,
		"motion":            result.Response.Motion,
		"new_mood":          result.Response.NewMood,
		"current_mood":      currentMood,
		"diagnostics":       diagnostics,
		"seq":               replySeq,
	}); err != nil {
		return
	}

	committed, speech, commitErr := s.commitPendingChatReply(ctx, stopSequence, replySeq, result.Response.Reply)
	if commitErr != nil {
		s.logger.Warn("chat log commit failed", "role", chat.MessageRoleAssistant, "error", commitErr)
		_ = emit("error", map[string]string{"message": "Chat history is unavailable; the reply was not applied."})
		_ = emit("done", map[string]any{"ok": false})
		return
	}
	if !committed {
		s.emitChatCancellationAt(ctx, stopSequence, emit, false)
		return
	}
	replyCommitted = true
	dispatch, motionErr := s.dispatchCompletedChat(ctx, sessionID, result, stopSequence)
	if s.chatCanceled(ctx, stopSequence) {
		if speech != nil {
			s.voice.Worker(voice.RoleTTS).Cancel(speech)
		}
		// The reply is already committed to canonical history, so reporting a
		// whole-turn cancellation here would contradict what a reload shows.
		// Only the motion and speech that followed it were canceled.
		s.emitChatCancellationAt(ctx, stopSequence, emit, true)
		return
	}
	if speech != nil {
		_ = emit("speech", map[string]any{"request_id": speech.ID})
	}
	if motionErr != nil {
		dispatch.Error = s.safeMotionErrorMessage(motionErr)
		s.logger.Warn("chat motion dispatch failed", "action", dispatch.Action, "error", dispatch.Error)
	}
	if dispatch.Applied || dispatch.Error != "" {
		if err := emit("motion", dispatch); err != nil {
			return
		}
	}

	_ = emit("done", map[string]any{
		"ok":                motionErr == nil,
		"repaired":          result.Repaired,
		"semantic_fallback": result.SemanticFallback,
	})
	return motionErr == nil
}

func emitChatCancellation(emit sseEmitter) {
	_ = emit("error", map[string]string{"message": "Chat canceled by Emergency Stop."})
	_ = emit("done", map[string]any{"ok": false})
}

// emitChatPostReplyCancellation reports a Stop that arrived after the reply was
// committed. The reply itself stands in canonical history; only the motion and
// speech it requested were canceled.
func emitChatPostReplyCancellation(emit sseEmitter) {
	_ = emit("error", map[string]string{
		"message":        "Emergency Stop canceled this reply's motion and speech.",
		"reply_retained": "true",
	})
	_ = emit("done", map[string]any{"ok": false})
}

func (s *Server) persistPendingChatCompletion(sessionID string, result chat.Result, diagnostics chat.MessageDiagnostics, currentMood chat.Mood, started time.Time) (int64, chat.Mood, chat.MessageDiagnostics, error) {
	diagnostics.RequestMillis = time.Since(started).Milliseconds()
	diagnostics.Repaired = result.Repaired
	diagnostics.SemanticFallback = result.SemanticFallback
	diagnostics.InitialMalformed = result.InitialMalformed
	if result.Response.Motion != nil {
		diagnostics.MotionAction = result.Response.Motion.Action
	}
	if d := result.Edge; d != nil && d.Choice != "ordinary" {
		diagnostics.MotionAction = d.Choice
	}
	if result.Response.NewMood != nil {
		currentMood = *result.Response.NewMood
		diagnostics.MoodChanged = true
	}
	diagnostics.Mood = currentMood
	seq, err := s.chatLog.AppendPendingAssistantTo(sessionID, result.Response.Reply, &diagnostics)
	return seq, currentMood, diagnostics, err
}

func (s *Server) commitPendingChatReply(ctx context.Context, stopSequence uint64, seq int64, reply string) (bool, *voice.PendingRequest, error) {
	if s.chatCanceled(ctx, stopSequence) {
		return false, nil, nil
	}
	if err := s.chatLog.CommitPending(seq); err != nil {
		return false, nil, err
	}
	s.markChatRepairPublished(ctx)
	return true, s.enqueueSpeechAt(ctx, stopSequence, reply), nil
}

func (s *Server) chatCanceled(ctx context.Context, stopSequence uint64) bool {
	return ctx.Err() != nil || s.stopSequence.Load() != stopSequence || s.hostedChatRetired(ctx) || s.chatRepairRetired(ctx)
}

func (s *Server) dispatchChatMotion(ctx context.Context, command *chat.MotionCommand) (chatMotionDispatch, error) {
	return s.dispatchChatMotionAt(ctx, command, nil)
}

func (s *Server) dispatchChatMotionAt(ctx context.Context, command *chat.MotionCommand, stopSequence *uint64) (chatMotionDispatch, error) {
	if command != nil && (command.Vibration != nil || command.VibrationLevel != nil || command.Tempo != nil || command.AirSteps != nil ||
		(command.Action != "" && command.Action != chat.MotionActionNone && command.Action != chat.MotionActionStop)) {
		release, err := s.beginDeferredMotion(ctx)
		if err != nil {
			return chatMotionDispatch{Action: command.Action}, err
		}
		defer release()
	}
	if stopSequence != nil && s.stopSequence.Load() != *stopSequence {
		action := ""
		if command != nil {
			action = command.Action
		}
		return chatMotionDispatch{Action: action}, errors.New("chat motion canceled by Emergency Stop")
	}
	if s.chatRepairRetired(ctx) {
		return chatMotionDispatch{}, errChatRepairStale
	}
	defer s.markChatRepairDispatched(ctx)
	return s.dispatchManualChatMotion(ctx, command, stopSequence)
}

// dispatchChatMotionLocked applies one validated command. stopSequence, when
// supplied, is the epoch the turn was admitted under: start rechecks it after
// engine admission so a Stop that lands during admission cannot be overtaken
// by the motion it was meant to prevent.
func (s *Server) dispatchChatMotionLocked(ctx context.Context, command *chat.MotionCommand, stopSequence *uint64) (chatMotionDispatch, error) {
	if result, handled, err := s.dispatchChatScalars(ctx, command, stopSequence); handled {
		return result, err
	}
	if command == nil || command.Action == "" || command.Action == chat.MotionActionNone {
		return chatMotionDispatch{Action: chat.MotionActionNone}, nil
	}
	if err := s.validateChatMotionMode(command); err != nil {
		return chatMotionDispatch{Action: command.Action}, err
	}

	switch command.Action {
	case chat.MotionActionStart:
		return s.dispatchChatMotionStart(ctx, command, stopSequence)
	case chat.MotionActionTarget, chat.MotionActionUpdate:
		return s.dispatchChatMotionUpdate(ctx, command)
	case chat.MotionActionStop:
		// A chat stop is a user stop: modes end and keepalive stands down.
		finishModeStop := func() {}
		if s.modes != nil {
			s.modes.NotifyChatStop()
			finishModeStop = s.modes.BeginUserStop()
		}
		defer finishModeStop()
		// Keep no-engine transport Stop and engine Stop serialized against new
		// engine admission. The global Stop epoch was already advanced by the
		// deterministic fast path before this lock can wait.
		releaseOwner := s.motion.life.Hold()
		defer releaseOwner()
		engine := s.currentMotionEngine()
		if engine == nil {
			_, err := s.stopSelectedTransport(ctx, "chat_stop_no_engine")
			return chatMotionDispatch{Applied: true, Action: command.Action}, err
		}
		state, err := engine.Stop(ctx, "chat_stop")
		return chatMotionDispatch{Applied: true, Action: command.Action, Engine: state}, err
	default:
		return chatMotionDispatch{Action: command.Action}, fmt.Errorf("unsupported motion action %q", command.Action)
	}
}

// dispatchChatScalars applies the channels beside positions: the VacuGlide's
// tempo and air (ADR 0071), a vibration level, or a vibration-only envelope.
// handled is false when the rest of the command is ordinary linear motion.
func (s *Server) dispatchChatScalars(ctx context.Context, command *chat.MotionCommand, stopSequence *uint64) (chatMotionDispatch, bool, error) {
	switch {
	case command == nil:
		return chatMotionDispatch{}, false, nil
	case (command.Tempo != nil || command.AirSteps != nil) && command.Action != chat.MotionActionStop:
		result, err := s.dispatchChatTempo(ctx, command, stopSequence)
		return result, true, err
	case command.VibrationLevel != nil:
		result, err := s.dispatchChatVibrationLevel(ctx, command, stopSequence)
		return result, true, err
	case command.Vibration == nil:
		return chatMotionDispatch{}, false, nil
	}
	if err := s.validateChatVibration(command.Vibration); err != nil {
		if errors.Is(err, errVibrationUnavailable) && command.Action != "" && command.Action != chat.MotionActionNone {
			linear := *command
			linear.Vibration = nil
			result, linearErr := s.dispatchChatMotionLocked(ctx, &linear, stopSequence)
			return result, true, errors.Join(linearErr, err)
		}
		return chatMotionDispatch{}, true, err
	}
	if command.Action == "" || command.Action == chat.MotionActionNone {
		result, err := s.dispatchChatVibration(ctx, *command.Vibration, stopSequence)
		return result, true, err
	}
	return chatMotionDispatch{}, false, nil
}

// dispatchChatVibrationLevel applies a Simple or Intermediate level first; it
// never moves anything, so the rest of the command is dispatched as if it had
// come alone.
func (s *Server) dispatchChatVibrationLevel(ctx context.Context, command *chat.MotionCommand, stopSequence *uint64) (chatMotionDispatch, error) {
	levelErr := s.applyChatVibrationLevel(*command.VibrationLevel)
	rest := *command
	rest.VibrationLevel = nil
	if rest.Vibration == nil && (rest.Action == "" || rest.Action == chat.MotionActionNone) {
		return chatMotionDispatch{Action: "vibration", Applied: levelErr == nil}, levelErr
	}
	result, err := s.dispatchChatMotionLocked(ctx, &rest, stopSequence)
	return result, errors.Join(err, levelErr)
}

// validateChatMotionMode prevents a streamed result from crossing a mode
// change. Stop is intentionally exempt: mode selection may close admission for
// new LLM motion, but never the path that makes the device stop.
func (s *Server) validateChatMotionMode(command *chat.MotionCommand) error {
	action := command.Action
	if action == chat.MotionActionStop {
		return nil
	}
	settingsSnapshot, _ := s.store.Snapshot()
	continuous := settingsSnapshot.LLM.MotionGenerationMode == config.LLMMotionModeLayered || settingsSnapshot.LLM.MotionGenerationMode == config.LLMMotionModeCreativeV2
	if continuous != (command.Layered != nil) {
		return errors.New("the LLM motion mode changed before this motion could be applied")
	}
	if command.Layered != nil && ((command.Layered.Gesture != nil) != (settingsSnapshot.LLM.MotionGenerationMode == config.LLMMotionModeCreativeV2)) {
		return errors.New("the continuous motion interface changed before this motion could be applied")
	}
	switch settingsSnapshot.LLM.MotionGenerationMode {
	case config.LLMMotionModeOff:
		return errors.New("LLM motion is switched off")
	case config.LLMMotionModeDynamic:
		if action == chat.MotionActionTarget {
			return errors.New("the LLM motion mode changed before this pattern target could be applied")
		}
	case config.LLMMotionModePattern:
		if action == chat.MotionActionUpdate {
			return errors.New("the LLM motion mode changed before this dynamic update could be applied")
		}
	}
	return nil
}

func (s *Server) applyChatTargetHandoff(
	target motion.MotionTarget,
	apply func() (motion.ActiveMotionState, error),
) (motion.ActiveMotionState, error) {
	handoffGeneration := s.prepareChatTarget()
	state, err := apply()
	if err != nil {
		s.cancelChatTarget(handoffGeneration)
		return state, err
	}
	s.notifyChatTarget(handoffGeneration, target)
	return state, nil
}

func (s *Server) requestStopSequence(r *http.Request) (uint64, error) {
	current := s.stopSequence.Load()
	value := strings.TrimSpace(r.Header.Get(stopSequenceHeader))
	if value == "" {
		return current, nil
	}
	expected, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, errors.New("invalid Emergency Stop sequence")
	}
	if expected != current {
		return 0, errors.New("request was invalidated by Emergency Stop")
	}
	return expected, nil
}

func (s *Server) prepareChatTarget() uint64 {
	if s.modes != nil {
		return s.modes.PrepareChatTarget()
	}
	return 0
}

func (s *Server) cancelChatTarget(generation uint64) {
	if s.modes != nil {
		s.modes.CancelChatTarget(generation)
	}
}

func (s *Server) notifyChatTarget(generation uint64, target motion.MotionTarget) {
	if s.modes != nil {
		s.modes.NotifyChatTarget(generation, target)
	}
}

func (s *Server) handleChatStopFastPath(w http.ResponseWriter, r *http.Request, requestedSessionID string, message string, settings config.LLMSettings) {
	finishInvalidation, _ := s.invalidateWorkForStop("chat_stop", r.Context())
	defer finishInvalidation()
	command := &chat.MotionCommand{Action: chat.MotionActionStop}
	stopCtx, stopCancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
	dispatch, motionErr := s.dispatchChatMotion(stopCtx, command)
	stopCancel()
	reply := chatStopReply(settings.PromptSet)
	diagnostics := chat.MessageDiagnostics{
		Source: "deterministic_stop", Provider: settings.Provider, Model: settings.Model,
		MotionAction: chat.MotionActionStop,
	}
	// Device Stop has completed or timed out before entering conversation storage.
	record, historyErr := s.chatWorkspace.RecordStoppedReply(requestedSessionID, message, reply,
		clientIDFromRequest(r), chatVoiceLevel(settings.ChatVoice) != chat.VoiceUtility, diagnostics)
	if historyErr != nil {
		s.logger.Warn("deterministic Stop chat history unavailable", "error", historyErr)
	}
	sessionID, userSeq, replySeq := record.SessionID, record.UserSeq, record.ReplySeq
	diagnostics = record.Diagnostics
	setSSEHeaders(w)
	emit := s.clientChatEmitter(w, r)
	if err := emit("status", map[string]any{
		"state":         "deterministic_stop",
		"provider":      settings.Provider,
		"model":         settings.Model,
		"session_id":    sessionID,
		"user_seq":      userSeq,
		"current_mood":  diagnostics.Mood,
		"stop_sequence": s.stopSequence.Load(),
	}); err != nil {
		return
	}
	if err := emit("message", map[string]any{
		"reply":             reply,
		"repaired":          false,
		"initial_malformed": false,
		"motion":            command,
		"current_mood":      diagnostics.Mood,
		"diagnostics":       diagnostics,
		"seq":               replySeq,
	}); err != nil {
		return
	}
	if motionErr != nil {
		dispatch.Error = s.safeMotionErrorMessage(motionErr)
		s.logger.Warn("chat deterministic stop failed", "error", dispatch.Error)
	}
	if err := emit("motion", dispatch); err != nil {
		return
	}
	_ = emit("done", map[string]any{
		"ok": motionErr == nil,
	})
}

func (s *Server) deletePendingChatReply(seq int64) {
	if seq <= 0 || s.chatLog == nil {
		return
	}
	if err := s.chatLog.Delete(seq); err != nil {
		s.logger.Warn("delete uncommitted chat reply", "seq", seq, "error", err)
	}
}

// enqueueSpeech submits the displayed reply to the TTS worker when the
// speak-replies setting is on. It runs strictly after the log append, and
// its failures stay in the voice request log — never in chat.
func (s *Server) enqueueSpeech(reply string) *voice.PendingRequest {
	settings, _ := s.store.Snapshot()
	if !settings.Voice.Enabled || !settings.Voice.SpeakReplies {
		return nil
	}
	pending, err := s.voice.Submit(voice.RoleTTS, voiceSpeechRequest(settings.Voice, reply))
	if err != nil {
		s.logger.Warn("TTS enqueue skipped", "error", err)
		return nil
	}
	return pending
}

// enqueueSpeechAt orders this submission against Emergency Stop without ever
// making Stop wait for it. Speech submission reads settings (which can queue
// behind a settings transaction) and reaches the worker supervisor (which can
// queue behind a process spawn); holding a shared mutex across either would
// put database and worker-lifecycle latency in front of the physical Stop.
//
// Stop advances its epoch before invalidating speech, so the ordering is
// closed from this side instead. Either Stop's InvalidateAll observes the
// tracked request, or the epoch moved during submission and this cancels the
// request it just created. Both orders end with no speech surviving a Stop.
func (s *Server) enqueueSpeechAt(ctx context.Context, stopSequence uint64, reply string) *voice.PendingRequest {
	if s.chatCanceled(ctx, stopSequence) {
		return nil
	}
	pending := s.enqueueSpeech(reply)
	if pending == nil {
		return nil
	}
	if s.chatCanceled(ctx, stopSequence) {
		s.voice.Worker(voice.RoleTTS).Cancel(pending)
		return nil
	}
	return pending
}

// chatState is the /api/state block other tabs poll for continuity.
func (s *Server) chatState(ctx context.Context) map[string]any {
	if s.chatWorkspace == nil {
		return map[string]any{"available": false, "latest_seq": int64(0), "active_session_id": "", "current_mood": ""}
	}
	settings, _ := s.store.Snapshot()
	trackMood := settings.LLM.ChatVoice != config.LLMChatVoiceUtility
	cache := &s.summaries.chat
	if trackMood {
		cache = &s.summaries.chatWithMood
	}
	state, err := cache.read(ctx, s.store.Datastore(), func(ctx context.Context) (chatapp.Observation, error) {
		return s.chatWorkspace.Observe(ctx, trackMood)
	})
	var mood any = ""
	if state.CurrentMood != "" {
		mood = state.CurrentMood
	}
	view := map[string]any{"available": err == nil, "latest_seq": state.LatestSeq, "revision": state.Revision,
		"active_session_id": state.ActiveSessionID, "current_mood": mood}
	if s.modes != nil {
		if note := s.modes.EdgeNote(state.ActiveSessionID); note != nil {
			view["next_edge_note_seq"] = note.Seq
		}
	}
	return view
}

func (s *Server) writeChatStorageError(w http.ResponseWriter, err error) {
	s.logger.Error("chat log storage operation failed", "error", err)
	writeError(w, http.StatusInternalServerError, errors.New("chat history storage is unavailable"))
}

func (s *Server) chatMotionTarget(command *chat.MotionCommand, current motion.ActiveMotionState) (motion.MotionTarget, error) {
	if command.Layered != nil {
		settings, _ := s.store.Snapshot()
		target, err := motion.FlowTarget(*command.Layered, settings.EffectiveMotion())
		target.Label, target.Source = "Layered", "chat"
		target.Vibration = command.Vibration
		if command.Layered.Gesture != nil {
			target.Label = "Creative v2"
		}
		return target, err
	}
	if command.Action == chat.MotionActionUpdate || command.CenterPercent != nil || command.SpanPercent != nil ||
		command.SpanMinPercent != nil || command.SpanProfile != "" || len(command.Anchors) > 0 ||
		command.VariationPercent != nil || command.SegmentSeconds != nil {
		return dynamicChatMotionTarget(command, current), nil
	}
	return s.patternChatMotionTarget(command, current)
}

// resolveAreaFocus maps a named zone onto the engine's bounded focus window.
// An unset zone preserves the running target's focus (a focus persists until
// changed — the STGPT-RV behavior); "full" explicitly clears it.
func resolveAreaFocus(zone string, current motion.ActiveMotionState) *motion.AreaFocus {
	if zone == "" {
		if current.Running && current.Target.AreaFocus != nil {
			carried := *current.Target.AreaFocus
			return &carried
		}
		return nil
	}
	focus, ok := zoneAreaFocus(zone)
	if !ok {
		return nil
	}
	return focus
}

// zoneAreaFocus localizes a named zone into a bounded relative window. Zones
// are semantic thirds with overlap so transitions stay smooth; "full" clears
// focus entirely.
func zoneAreaFocus(zone string) (*motion.AreaFocus, bool) {
	switch zone {
	case chat.AreaZoneTip:
		return &motion.AreaFocus{MinPercent: 66, MaxPercent: 100}, true
	case chat.AreaZoneShaft:
		return &motion.AreaFocus{MinPercent: 33, MaxPercent: 67}, true
	case chat.AreaZoneBase:
		return &motion.AreaFocus{MinPercent: 0, MaxPercent: 34}, true
	case chat.AreaZoneFull:
		return nil, true
	default:
		return nil, false
	}
}

func (s *Server) chatMotionContext(settings config.MotionSettings, llmSettings config.LLMSettings) chat.MotionContext {
	context := chat.MotionContext{
		SpeedMinPercent: settings.SpeedMinPercent,
		SpeedMaxPercent: settings.SpeedMaxPercent,
		MotionMode:      chatMotionMode(llmSettings.MotionGenerationMode),
		Envelope:        motion.CurrentPlanningEnvelope(settings),
	}
	// Every capability level gets the vibrator facts; Simple's prompt uses only
	// its level (ADR 0061).
	context.Outputs = s.chatOutputContext(llmSettings)
	engine := s.currentMotionEngine()
	if engine == nil {
		return context
	}
	snapshot := engine.Snapshot()
	if !snapshot.Running && !snapshot.Paused {
		// Stop ends execution, not the saved continuous score. A fresh manual
		// continuation needs the actual previous rhythm instead of a new
		// default. Running/Paused stay false and dispatch still admits a start.
		context.Layered = motion.CloneFlowSpec(snapshot.Target.Flow)
		if context.Layered != nil {
			context.SpeedPercent = snapshot.Target.SpeedPercent
		}
		return context
	}
	context.Running = snapshot.Running && !snapshot.Target.VibrationOnly
	context.Paused = snapshot.Paused
	context.PatternID = string(snapshot.Target.PatternID)
	context.ProgramID = snapshot.Target.ProgramID
	context.RecentPatternIDs = s.recentChatPatternIDs(4)
	context.SpeedPercent = snapshot.Target.SpeedPercent
	context.Area = chatAreaZone(snapshot.Target.AreaFocus)
	context.PreviousFlowSpeedPercent = snapshot.PreviousFlowSpeedPercent
	context.Layered = motion.CloneFlowSpec(snapshot.Target.Flow)
	context.CommandedSummary = &snapshot.Perceptual
	if context.MotionMode == chat.MotionModeDynamic {
		dynamic := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{})
		if snapshot.Target.Dynamic != nil {
			dynamic = motion.NormalizeDynamicDefinition(*snapshot.Target.Dynamic)
		}
		context.CenterPercent = dynamic.CenterPercent
		context.SpanPercent = dynamic.SpanPercent
		context.SpanMinPercent = dynamic.SpanMinPercent
		context.SpanProfile = dynamic.SpanProfile
		context.VariationPercent = dynamic.VariationPercent
		context.SegmentSeconds = dynamic.SegmentSeconds
		context.SectionCount = len(dynamic.Sections)
		for _, anchor := range dynamic.Anchors {
			context.Anchors = append(context.Anchors, anchor.Name)
		}
	}
	return context
}

func chatMotionMode(mode string) chat.MotionMode {
	switch mode {
	case config.LLMMotionModeDynamic:
		return chat.MotionModeDynamic
	case config.LLMMotionModeLayered:
		return chat.MotionModeLayered
	case config.LLMMotionModeCreativeV2:
		return chat.MotionModeCreativeV2
	case config.LLMMotionModeOff:
		return chat.MotionModeOff
	default:
		return chat.MotionModePattern
	}
}

func (s *Server) recentChatPatternIDs(limit int) []string {
	if s.traces == nil || limit < 1 {
		return nil
	}
	patterns := make([]string, 0, limit)
	for _, row := range s.traces.Rows() {
		if row.Source != "chat" {
			continue
		}
		patternID := ""
		if row.Target != nil {
			patternID = strings.TrimSpace(row.Target.PatternIdentifier)
		}
		if row.Retarget != nil && strings.TrimSpace(row.Retarget.NextPatternIdentifier) != "" {
			patternID = strings.TrimSpace(row.Retarget.NextPatternIdentifier)
		}
		if patternID == "" || (len(patterns) > 0 && strings.EqualFold(patterns[len(patterns)-1], patternID)) {
			continue
		}
		patterns = append(patterns, patternID)
	}
	if len(patterns) > limit {
		patterns = patterns[len(patterns)-limit:]
	}
	return patterns
}

func chatAreaZone(focus *motion.AreaFocus) string {
	if focus == nil {
		return chat.AreaZoneFull
	}
	switch *focus {
	case motion.AreaFocus{MinPercent: 66, MaxPercent: 100}:
		return chat.AreaZoneTip
	case motion.AreaFocus{MinPercent: 33, MaxPercent: 67}:
		return chat.AreaZoneShaft
	case motion.AreaFocus{MinPercent: 0, MaxPercent: 34}:
		return chat.AreaZoneBase
	default:
		return "custom"
	}
}

// chatPatternChoicesFor builds the model-visible catalog for the enabled
// capability gates: experimental-tagged patterns stay in the library UI but
// leave the model's menu unless the user opted in.
func (s *Server) chatPatternChoicesFor(capabilities chat.Capabilities) ([]chat.PatternChoice, error) {
	if !capabilities.Motion || !capabilities.Patterns {
		return nil, nil
	}
	choices, err := s.patterns.EnabledChoices()
	if err != nil {
		return nil, err
	}
	result := make([]chat.PatternChoice, 0, len(choices))
	for _, choice := range choices {
		if !capabilities.ExperimentalPatterns && slices.Contains(choice.Tags, motion.TagExperimental) {
			continue
		}
		result = append(result, chat.PatternChoice{
			ID: choice.ID, Name: choice.Name, Description: choice.Description,
			Tags: choice.Tags, Weight: choice.Weight,
		})
	}
	return result, nil
}

// chatCapabilities resolves the settings gates into the chat-layer shape. An
// active persona overrides the two reply-shaping axes and nothing else.
//
// The capability gates come from settings on every path, deliberately: a persona
// is a portrait with a name, and it must never be able to grant a motion
// capability the user did not switch on (docs/persona-page.md §3).
func chatCapabilities(settings config.LLMSettings, active *persona.Persona) chat.Capabilities {
	resolved := settings.Capabilities()
	mode := chatMotionMode(settings.MotionGenerationMode)
	localGuidance, objectRoot := localMotionContract(settings)
	capabilities := chat.Capabilities{
		LocalInference:           localGuidance,
		ActionSchemaObjectRoot:   objectRoot,
		SimpleMotion:             settings.ModelCapabilityLevel() == config.ModelCapabilitySimple,
		AdvancedMotion:           settings.AdvancedMotion(),
		IntermediateMotion:       settings.IntermediateMotion(),
		ChatPlanNote:             settings.ChatPlanNote(),
		SceneMotionOff:           !settings.SceneMotion(),
		SchemaUnenforced:         schemaUnenforced(settings),
		PreserveConversationText: settings.AdvancedMotion(),
		Motion:                   resolved.Motion && mode != chat.MotionModeOff,
		MotionMode:               mode,
		Patterns:                 resolved.Motion && mode == chat.MotionModePattern && resolved.Patterns,
		AreaFocus:                resolved.Motion && mode == chat.MotionModePattern && resolved.AreaFocus,
		ExperimentalPatterns:     resolved.Motion && mode == chat.MotionModePattern && resolved.ExperimentalPatterns,
		Voice:                    chatVoiceLevel(settings.ChatVoice),
	}
	if settings.ActiveConnection != nil {
		_, capabilities.HistoryMessages, capabilities.HistoryBytes = settings.ActiveConnection.ConversationWindow()
	} else if settings.AdvancedMotion() {
		// Storage and prompt composition must agree on the saved local window.
		window := config.ModelConnection{ContextWindow: settings.LocalContextSize()}
		_, capabilities.HistoryMessages, capabilities.HistoryBytes = window.ConversationWindow()
	} else if (capabilities.SimpleMotion || capabilities.IntermediateMotion) && mode == chat.MotionModeLayered && settings.Provider == config.LLMProviderLlamaCPP &&
		settings.LlamaCPPMode == config.LlamaCPPModeManaged && settings.LocalContextSize() >= config.MinimumLocalContext(config.ModelCapabilityIntermediate) {
		capabilities.HistoryMessages, capabilities.HistoryBytes = chat.ManagedLayeredHistoryLimit, chat.PromptHistoryBytes
	}
	if active != nil {
		capabilities.Voice = chatVoiceLevel(active.ChatVoice)
		capabilities.Style = chatReactionStyle(active.ReactionStyle)
	}
	capabilities.ReplyLength = chatReplyLength(effectiveReplyLength(settings, active))
	return capabilities
}

// schemaUnenforced reports a provider that may drop the response schema. Ollama
// and the managed llama.cpp runtime always enforce it; an external server is any
// OpenAI-compatible endpoint, and some ignore structured output.
func schemaUnenforced(settings config.LLMSettings) bool {
	return settings.Provider == config.LLMProviderLlamaCPP && settings.LlamaCPPMode == config.LlamaCPPModeExternal
}

// effectiveReplyLength is the persona's override when it sets one, else the
// Settings reply length.
func effectiveReplyLength(settings config.LLMSettings, active *persona.Persona) string {
	if active != nil && active.ReplyLength != "" {
		return active.ReplyLength
	}
	return settings.ReplyLength
}

func chatReplyLength(length string) chat.ReplyLength {
	switch length {
	case config.LLMReplyLengthShort:
		return chat.ReplyLengthShort
	case config.LLMReplyLengthDetailed:
		return chat.ReplyLengthDetailed
	default:
		return chat.ReplyLengthBalanced
	}
}

func chatVoiceLevel(voice string) chat.VoiceLevel {
	switch voice {
	case config.LLMChatVoiceWarm:
		return chat.VoiceWarm
	case config.LLMChatVoiceIntimate:
		return chat.VoiceIntimate
	case config.LLMChatVoiceExplicit:
		return chat.VoiceExplicit
	default:
		return chat.VoiceUtility
	}
}

// chatReactionStyle maps the stored style token onto the prompt-layer enum. An
// unrecognized token resolves to neutral, which composes nothing — the same
// answer a persona that never chose a style gets.
func chatReactionStyle(style string) chat.ReactionStyle {
	switch style {
	case config.LLMReactionStylePlayful:
		return chat.StylePlayful
	case config.LLMReactionStyleTender:
		return chat.StyleTender
	case config.LLMReactionStyleDominant:
		return chat.StyleDominant
	case config.LLMReactionStyleSubmissive:
		return chat.StyleSubmissive
	case config.LLMReactionStyleTeasing:
		return chat.StyleTeasing
	default:
		return chat.StyleNeutral
	}
}

func isChatStopMessage(message string) bool {
	normalized := normalizedChatControl(message)
	switch normalized {
	case "pause", "pause motion", "pause the motion", "pausa", "pausa el movimiento", "pause o movimento", "暂停", "暂停运动", "一時停止":
		return true
	}
	return isTerminalChatStop(normalized)
}

func normalizedChatControl(message string) string {
	normalized := strings.ToLower(strings.TrimSpace(message))
	normalized = strings.Join(strings.FieldsFunc(normalized, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
	}), " ")
	normalized = strings.TrimSuffix(normalized, " right now")
	normalized = strings.TrimSuffix(normalized, " now")
	return normalized
}

func isTerminalChatStop(normalized string) bool {
	switch normalized {
	case "stop", "stop motion", "stop the motion",
		"end", "end motion", "end the motion", "emergency stop", "please stop", "stop please",
		"please stop motion", "please stop the motion", "stop motion please", "stop the motion please", "stop everything",
		"stop moving", "please stop moving", "stop the device", "turn motion off", "turn off motion", "enough", "that s enough", "thats enough",
		"para", "detén", "deten", "detener", "detén el movimiento", "deten el movimiento", "detener el movimiento", "para el movimiento", "detener todo",
		"parada de emergencia", "por favor detén el movimiento",
		"pare", "parar", "pare o movimento", "parar o movimento", "parar tudo",
		"parada de emergência", "por favor pare o movimento",
		"停止", "停止运动", "全部停止", "停下", "停下运动", "紧急停止", "请停止运动",
		"止めて", "動きを止めて", "モーションを止めて", "モーションを停止", "停止して", "すべて停止", "緊急停止", "動きを止めてください":
		return true
	default:
		return false
	}
}

func chatStopReply(promptSet string) string {
	switch promptSet {
	case chat.PromptSetIDSpanish:
		return "Deteniendo el movimiento."
	case chat.PromptSetIDPortugueseBrazil:
		return "Parando o movimento."
	case chat.PromptSetIDSimplifiedChinese:
		return "正在停止运动。"
	case chat.PromptSetIDJapanese:
		return "モーションを停止します。"
	default:
		return "Stopping motion."
	}
}

func setSSEHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
}

func writeSSE(w http.ResponseWriter, event string, payload any) error {
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	// Only the socket write is bounded. HTTP/2 deadlines otherwise terminate
	// a healthy stream while a slow model is computing its next token.
	defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode SSE payload: %w", err)
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return err
	}
	if err := controller.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

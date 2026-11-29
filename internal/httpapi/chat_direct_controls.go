package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func isChatStopMessage(message string) bool  { return chat.DirectControl(message) != "" }
func isChatPauseMessage(message string) bool { return chat.DirectControl(message) == "pause" }

func (s *Server) usesReversibleChatPause(settings config.Settings, body chatStreamRequest) bool {
	if !isChatPauseMessage(body.Message) || !edgeFeedbackEnabled(settings.LLM) ||
		settings.LLM.MotionGenerationMode == config.LLMMotionModeOff || body.MotionOwner != "" {
		return false
	}
	engine := s.currentMotionEngine()
	if engine == nil {
		return false
	}
	state := engine.Snapshot()
	return state.StillHold || state.AllowsMovingHold()
}

func (s *Server) handleChatPauseFastPath(w http.ResponseWriter, r *http.Request, body chatStreamRequest, settings config.LLMSettings) {
	if !s.requireController(w, r) {
		return
	}
	stop, ok := s.requireChatStopSequence(w, r)
	if !ok {
		return
	}
	engine := s.currentMotionEngine()
	if engine == nil {
		writeError(w, http.StatusConflict, errMotionUnavailable)
		return
	}
	stream := engine.Snapshot().StreamID
	ctx := r.Context()
	release, err := s.beginDeferredMotion(ctx)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	dispatch := chatMotionDispatch{Action: chat.EdgePause}
	err = s.chatWorkspace.WithinActiveSession(ctx, body.SessionID, func(session string) error {
		body.SessionID = session
		state, err := s.pauseChatStream(r, engine, stream, stop)
		dispatch.Engine, dispatch.Applied = state, err == nil
		return err
	})
	release()
	if err != nil {
		writeError(w, http.StatusConflict, errors.New(s.safeMotionErrorMessage(err)))
		return
	}
	s.writeChatControlReply(w, r, body, settings, dispatch, nil, stop)
}

func (s *Server) pauseChatStream(r *http.Request, engine *motion.Engine, stream string, stop uint64) (motion.ActiveMotionState, error) {
	// Once admitted, Pause belongs to this controller and run. Closing the
	// browser must not leave motion running. Stop and handoff revoke the binding.
	ctx, cancel := context.WithTimeout(s.lifecycleCtx, 15*time.Second)
	defer cancel()
	detach := s.controller.bindRequest(controllerActor(r, clientIDFromRequest(r)), cancel)
	if detach == nil {
		return motion.ActiveMotionState{}, modes.ErrEdgeChanged
	}
	defer detach()
	initial := engine.Snapshot()
	if r.Context().Err() != nil || ctx.Err() != nil || s.stopSequence.Load() != stop || s.currentMotionEngine() != engine ||
		stream == "" || initial.StreamID != stream || (!initial.StillHold && !initial.AllowsMovingHold()) {
		return initial, modes.ErrEdgeChanged
	}
	// A model edit already committed to this stream is part of the destination.
	// Cancel first, then obtain the guarded plan. Later human edits keep priority.
	s.interruptForEdge()
	before := engine.Snapshot()
	if before.StreamID != stream {
		return before, modes.ErrEdgeChanged
	}
	if _, err := s.pauseStillEdge(ctx, engine, before, nil, false); err != nil {
		return engine.Snapshot(), err
	}
	state := engine.Snapshot()
	if ctx.Err() != nil || !state.StillHold || state.StreamID != stream || s.currentMotionEngine() != engine || s.stopSequence.Load() != stop {
		return state, modes.ErrEdgeChanged
	}
	return state, nil
}

func (s *Server) stopFromChat(ctx context.Context) (chatMotionDispatch, error) {
	// Global invalidation cancels the originating model turn as well. A Stop
	// that was admitted still needs its receipt from each configured output.
	outcome, err := s.emergencyStopWithAdmission(context.WithoutCancel(ctx), "chat_stop", &s.stopAdmission)
	if err == nil && stopStatus(outcome, nil) == "unconfirmed" {
		err = errors.New("device Stop is unconfirmed")
	}
	return chatMotionDispatch{Applied: true, Action: chat.MotionActionStop, Engine: outcome.state}, err
}

func (s *Server) writeChatControlReply(w http.ResponseWriter, r *http.Request, body chatStreamRequest, settings config.LLMSettings, dispatch chatMotionDispatch, motionErr error, sequence uint64) {
	source, reply := "deterministic_pause", chatPauseReply(settings.PromptSet)
	var command *chat.MotionCommand
	if dispatch.Action == chat.MotionActionStop {
		source, reply = "deterministic_stop", chatStopReply(settings.PromptSet)
		command = &chat.MotionCommand{Action: chat.MotionActionStop}
	}
	diagnostics := chat.MessageDiagnostics{
		Source: source, Provider: settings.Provider, Model: settings.Model, MotionAction: dispatch.Action,
	}
	// Record the transcript after the device operation.
	record, historyErr := s.chatWorkspace.RecordControlReply(body.SessionID, body.Message, reply,
		clientIDFromRequest(r), chatVoiceLevel(settings.ChatVoice) != chat.VoiceUtility, diagnostics)
	if historyErr != nil {
		s.logger.Warn("chat control history unavailable", "action", dispatch.Action, "error", historyErr)
	}
	sessionID, userSeq, replySeq := record.SessionID, record.UserSeq, record.ReplySeq
	diagnostics = record.Diagnostics
	setSSEHeaders(w)
	emit := s.clientChatEmitter(w, r)
	if err := emit("status", map[string]any{
		"state":         source,
		"provider":      settings.Provider,
		"model":         settings.Model,
		"session_id":    sessionID,
		"user_seq":      userSeq,
		"current_mood":  diagnostics.Mood,
		"stop_sequence": sequence,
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
		s.logger.Warn("chat control failed", "action", dispatch.Action, "error", dispatch.Error)
	}
	if err := emit("motion", dispatch); err != nil {
		return
	}
	_ = emit("done", map[string]any{
		"ok": motionErr == nil,
	})
}

func chatPauseReply(promptSet string) string {
	switch promptSet {
	case chat.PromptSetIDSpanish:
		return "Movimiento en pausa. Puedes reanudarlo cuando quieras."
	case chat.PromptSetIDPortugueseBrazil:
		return "Movimento pausado. Você pode retomar quando quiser."
	case chat.PromptSetIDSimplifiedChinese:
		return "动作已暂停。准备好时可以继续。"
	case chat.PromptSetIDJapanese:
		return "動きを一時停止しました。準備ができたら再開できます。"
	default:
		return "Paused. Resume when you’re ready."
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

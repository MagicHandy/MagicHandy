package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/modes"
)

type edgeChatKey struct{}

func (s *Server) usesReversibleChatPause(settings config.Settings, body chatStreamRequest) bool {
	if isTerminalChatStop(normalizedChatControl(body.Message)) || !edgeFeedbackEnabled(settings.LLM) ||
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

func (s *Server) admitInteractiveEdgeChat(ctx context.Context, settings config.Settings, holder chat.MotionHolder, session string) (context.Context, uint64, time.Time, bool) {
	if !edgeFeedbackEnabled(settings.LLM) || settings.LLM.MotionGenerationMode == config.LLMMotionModeOff || holder != chat.MotionHolderSettings {
		session = ""
	}
	id, started, turn := s.beginEdgeChatActivity(settings.Voice, session)
	if turn == nil {
		return ctx, id, started, true
	}
	return context.WithValue(ctx, edgeChatKey{}, turn), id, started, turn.EntryOnly
}

func (s *Server) beginEdgeChatActivity(voice config.VoiceSettings, session string) (uint64, time.Time, *modes.EdgeTurn) {
	s.motionReview.invalidate()
	id, turn := s.modes.BeginEdgeChat(session)
	started := time.Now()
	s.interruptChatSpeech(voice)
	return id, started, turn
}

func activeEdgeBase(ctx context.Context) string {
	if t, ok := ctx.Value(edgeChatKey{}).(*modes.EdgeTurn); ok && t.State == "moving" {
		return t.PlanID
	}
	return ""
}

func (s *Server) liveEdgeContext(ctx context.Context) *chat.LiveEdgeContext {
	t, ok := ctx.Value(edgeChatKey{}).(*modes.EdgeTurn)
	if !ok {
		return nil
	}
	settings, _ := s.store.Snapshot()
	return &chat.LiveEdgeContext{EntryOnly: t.EntryOnly, HasNote: t.NoteSeq > 0, NoteText: t.NoteText, State: t.State, Pace: t.Pace, Previous: t.Previous, Minimum: t.Minimum, Maximum: t.Maximum,
		Automatic: t.Automatic, AutopilotHold: t.AutopilotHold, Remaining: t.Remaining, TempoOnly: t.TempoOnly, NextFeedback: edgePlannerUsesFeedback(settings.LLM)}
}

func (s *Server) dispatchCompletedChat(ctx context.Context, session string, result chat.Result, sequence uint64) (chatMotionDispatch, error) {
	t, scoped := ctx.Value(edgeChatKey{}).(*modes.EdgeTurn)
	if !scoped || t.EntryOnly && result.Edge == nil {
		s.afterLiveChatTurn(session, result.Response)
		return s.dispatchChatMotionAt(ctx, result.Response.Motion, &sequence)
	}
	d := result.Edge
	if d == nil {
		return chatMotionDispatch{}, errors.New("missing Edge decision")
	}
	defer s.prepareEdgePaces()
	release, err := s.beginDeferredMotion(ctx)
	if err != nil {
		return chatMotionDispatch{}, err
	}
	defer release()
	if s.chatCanceled(ctx, sequence) {
		return chatMotionDispatch{}, modes.ErrEdgeChanged
	}
	var note *modes.EdgeNote
	if d.Future != "none" {
		note = &modes.EdgeNote{Seq: result.UserSeq, Session: session, EntryPace: d.NextPace, Text: d.Quote}
	}
	dispatch := chatMotionDispatch{Action: d.Choice}
	switch d.Choice {
	case "moving_hold", "hold_still", "resume_paused":
		if d.Choice == "moving_hold" {
			cfg, _ := s.store.Snapshot()
			_, err = s.modes.EnterEdgeFromChat(ctx, t, result.UserSeq, edgePlannerUsesFeedback(cfg.LLM))
		} else {
			_, err = s.stillEdge(ctx, d.Choice == "resume_paused")
		}
		dispatch.Applied = err == nil
		if engine := s.currentMotionEngine(); engine != nil {
			dispatch.Engine = engine.Snapshot()
		}
		if err == nil {
			s.modes.RememberEdgeNote(t, note)
		}
		return dispatch, err
	}
	err = s.modes.ApplyEdgeChat(ctx, t, d.Choice, d.Pace, note, func() error {
		if s.chatCanceled(ctx, sequence) {
			return modes.ErrEdgeChanged
		}
		if d.Choice == "ordinary" {
			s.afterLiveChatTurn(session, result.Response)
		}
		var motionErr error
		dispatch, motionErr = s.dispatchManualChatMotion(ctx, result.Response.Motion, &sequence)
		return motionErr
	})
	if err == nil && (d.Choice == "tune" || d.Choice == "return_previous" || d.Choice == "stay") {
		dispatch.Applied = true
		if engine := s.currentMotionEngine(); engine != nil {
			dispatch.Engine = engine.Snapshot()
		}
	}
	return dispatch, err
}

func (s *Server) handleChatEdgeNote(w http.ResponseWriter, r *http.Request) {
	id, err := s.chatWorkspace.ResolveActive(r.Context(), r.URL.Query().Get("session_id"))
	if err != nil {
		s.writeChatSessionError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"note": s.modes.EdgeNote(id)})
}

func (s *Server) clearEdgeNote(r *http.Request) error {
	query := r.URL.Query()
	id, err := s.chatWorkspace.ResolveActive(r.Context(), query.Get("session_id"))
	if err != nil {
		return err
	}
	seq, err := strconv.ParseInt(query.Get("note_seq"), 10, 64)
	if err != nil || !s.modes.ClearEdgeNote(id, seq) {
		return modes.ErrEdgeChanged
	}
	return nil
}

func (s *Server) handleClearEdgeNote(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	if err := s.clearEdgeNote(r); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"cleared": true})
}

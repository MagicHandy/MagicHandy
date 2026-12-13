package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/modes"
)

// newModeManager wires the mode manager to the server's engine lifecycle.
// Modes see only the narrow engine surface — construction of transports and
// dispatch-owner rules stay inside the server.
func (s *Server) newModeManager() (*modes.Manager, error) {
	return modes.NewManager(modes.Options{
		PlanningFailed: s.recordPlanningFailure,
		Ensure: func(context.Context) (modes.Engine, error) {
			engine, admission, err := s.motionEngineForStart()
			if err != nil {
				return nil, err
			}
			return admittedMotionEngine{Engine: engine, admission: admission}, nil
		},
		Current: func() modes.Engine {
			engine := s.currentMotionEngine()
			if engine == nil {
				return nil
			}
			return engine
		},
		Settings: func() config.MotionSettings {
			settings, _ := s.store.Snapshot()
			return settings.EffectiveMotion()
		},
		FreestyleSettings: func() config.FreestyleSettings {
			settings, _ := s.store.Snapshot()
			return settings.Freestyle
		},
		AutopilotSettings: func() config.AutopilotSettings {
			settings, _ := s.store.Snapshot()
			return settings.Autopilot
		},
		MotionGenerationMode: func() string {
			settings, _ := s.store.Snapshot()
			return settings.LLM.MotionGenerationMode
		},
		TempoLeads: func() bool {
			settings, _ := s.store.Snapshot()
			return tempoLeads(settings.Device)
		},
		PrepareNextDecision: func() bool {
			settings, _ := s.store.Snapshot()
			return prepareAutopilotDecisions(settings)
		},
		Traces:             s.traces,
		Decide:             s.autopilotDecide,
		DecideEdge:         s.decideEdge,
		EdgeAdmitted:       s.interruptForEdge,
		EdgeApplied:        s.recordMovingEdge,
		EdgePlanned:        s.recordEdgePlan,
		EdgePaceHistory:    s.readEdgePaceHistory,
		EdgePaceApplied:    s.rememberEdgePace,
		ApplyAutopilotEdge: s.applyAutopilotEdge,
		DecideSpeech:       s.autopilotDecideSpeech,
		CanAnnounce:        s.autopilotCanAnnounce,
		Announce:           s.autopilotAnnounce,
		ObserveChoice:      s.reviewAutopilotChoice,
		ReviewEnabled:      func() bool { settings, _ := s.store.Snapshot(); return settings.LLM.MotionReviewer.Enabled },
	})
}

func (s *Server) handleModesGet(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.modes.Status())
}

func (s *Server) handleAutopilotPreferences(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var body struct {
		config.AutopilotSettings
		IntermediatePlanning *bool `json:"intermediate_planning"`
		AllowEdgeControls    *bool `json:"allow_edge_controls"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var updateErr error
	_, saved, saveErr, runtimeErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		preferences := body.AutopilotSettings
		preferences.AllowEdgeControls = current.Autopilot.AllowEdgeControls
		if body.AllowEdgeControls != nil {
			preferences.AllowEdgeControls = *body.AllowEdgeControls
		}
		preferences.IntermediatePlanning = current.Autopilot.IntermediatePlanning
		if body.IntermediatePlanning != nil {
			preferences.IntermediatePlanning = *body.IntermediatePlanning
		}
		current.Autopilot = preferences
		var next config.Settings
		next, updateErr = config.NormalizeSettings(current)
		return next, updateErr
	})
	if updateErr != nil {
		writeError(w, http.StatusBadRequest, updateErr)
		return
	}
	if saveErr != nil {
		writeError(w, http.StatusInternalServerError, errors.New("autopilot preferences could not be saved"))
		return
	}
	payload := map[string]any{"autopilot": saved.Autopilot}
	status := http.StatusOK
	if runtimeErr != nil {
		status = http.StatusBadGateway
		payload["error"] = "Autopilot preferences were saved, but the active runtime could not apply them"
	}
	writeJSON(w, status, payload)
}

// handleFreestylePreferences saves Freestyle's feel, controls and shape. A
// running stream reads them on its next tick and eases into them after the
// motion already queued; nothing here touches the engine directly.
func (s *Server) handleFreestylePreferences(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var preferences config.FreestyleSettings
	if err := decodeJSON(r, &preferences); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var updateErr error
	_, saved, saveErr, runtimeErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		current.Freestyle = preferences
		var next config.Settings
		next, updateErr = config.NormalizeSettings(current)
		return next, updateErr
	})
	if updateErr != nil {
		writeError(w, http.StatusBadRequest, updateErr)
		return
	}
	if saveErr != nil {
		writeError(w, http.StatusInternalServerError, errors.New("freestyle preferences could not be saved"))
		return
	}
	payload := map[string]any{"freestyle": saved.Freestyle}
	status := http.StatusOK
	if runtimeErr != nil {
		status = http.StatusBadGateway
		payload["error"] = "Freestyle preferences were saved, but the active runtime could not apply them"
	}
	writeJSON(w, status, payload)
}

func (s *Server) handleModeStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	finishLab := s.cancelLabSession()
	defer finishLab()
	stopSequence := s.stopSequence.Load()
	var body struct {
		Mode string `json:"mode"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, _ := s.store.Snapshot()
	if body.Mode == modes.ModeAutopilot || body.Mode == modes.ModeFreestyle {
		if reason := s.soloVibratorBlock(settings.Device); reason != "" {
			if body.Mode == modes.ModeAutopilot {
				s.recordPlanningFailure(reason, 0, 0)
			}
			writeError(w, http.StatusConflict, vibratorBlockError(reason))
			return
		}
	}
	if body.Mode == modes.ModeAutopilot && settings.LLM.MotionGenerationMode == config.LLMMotionModeOff {
		writeError(w, http.StatusBadRequest, errors.New("autopilot motion is off; choose a motion mode in the sidebar"))
		return
	}
	finishSessionChange := s.chatWorkspace.BeginModeChange()
	defer finishSessionChange()
	s.personaMutationMu.Lock()
	defer s.personaMutationMu.Unlock()
	if body.Mode == modes.ModeAutopilot {
		// A fresh run starts developing again; a standing wish belonged to the
		// motion that was playing before.
		s.autopilotHold.release()
	}
	status, err := s.modes.Start(r.Context(), body.Mode)
	if err != nil {
		message := err.Error()
		if body.Mode == modes.ModeFreestyle || body.Mode == modes.ModeAutopilot || body.Mode == modes.ModeChat {
			message = s.clientRuntimeError(r, err)
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
		return
	}
	if s.stopSequence.Load() != stopSequence {
		s.modes.NotifyUserStop()
		if engine := s.currentMotionEngine(); engine != nil {
			_, _ = engine.Stop(context.Background(), "mode_start_invalidated")
		}
		writeError(w, http.StatusConflict, errors.New("mode start was invalidated by Emergency Stop"))
		return
	}
	writeJSON(w, http.StatusOK, status)
}

// handleModeStop ends the active mode. By default it also stops motion
// (matching the old app's stop-auto behavior); disabling chat keepalive sends
// stop_motion:false so live chat-driven motion is not interrupted.
func (s *Server) handleModeStop(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	finishSessionChange := s.chatWorkspace.BeginModeChange()
	defer finishSessionChange()
	s.personaMutationMu.Lock()
	defer s.personaMutationMu.Unlock()
	stopMotion := true
	if r.ContentLength != 0 {
		var body struct {
			StopMotion *bool `json:"stop_motion,omitempty"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if body.StopMotion != nil {
			stopMotion = *body.StopMotion
		}
	}
	finishModeStop := s.modes.BeginUserStop()
	defer finishModeStop()
	if stopMotion {
		if engine := s.currentMotionEngine(); engine != nil {
			if _, err := engine.Stop(r.Context(), "mode_stopped"); err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": "mode stopped, but the motion stop failed: " + s.clientRuntimeError(r, err)})
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, s.modes.Status())
}

// handleAutopilotArc lets the user place or clear visible session buildup. The
// bar is as much the user's as the model's: a progression you can see but not
// move would be a readout, not an override.
func (s *Server) handleAutopilotArc(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	if s.modes == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("mode manager is unavailable"))
		return
	}
	var body struct {
		// Percent places the bar. Reset clears it and re-anchors the clock.
		Percent *int `json:"percent,omitempty"`
		Reset   bool `json:"reset,omitempty"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var applied bool
	switch {
	case body.Reset:
		applied = s.modes.ResetSessionArc()
	case body.Percent != nil:
		if *body.Percent < 0 || *body.Percent > 100 {
			writeError(w, http.StatusBadRequest, errors.New("session buildup percent must be between 0 and 100"))
			return
		}
		applied = s.modes.SetSessionArcPercent(*body.Percent)
	default:
		writeError(w, http.StatusBadRequest, errors.New("supply percent or reset"))
		return
	}
	if !applied {
		writeError(w, http.StatusConflict, errors.New("start Autopilot before placing session buildup"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session_arc": s.modes.SessionArcSnapshot()})
}

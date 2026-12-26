package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/accounts"
	"github.com/mapledaemon/MagicHandy/internal/audit"
	"github.com/mapledaemon/MagicHandy/internal/netaccess"
)

const (
	controllerHeaderName       = "X-MagicHandy-Client-ID"
	controllerGenerationHeader = "X-MagicHandy-Control-Generation"
	controllerEpochHeader      = "X-MagicHandy-Control-Epoch"
	// A hidden tab marks its requests. Its observations never renew its lease,
	// not even an unprotected local one (ADR 0056); its heartbeats do only for
	// a tab that may keep its session while hidden (ADR 0080).
	controllerBackgroundHeader = "X-MagicHandy-Background"
	controllerLeaseTTL         = 15 * time.Second
)

var (
	errControllerTakeoverInProgress = errors.New("another controller takeover is already in progress")
	errControllerTakeoverNotPending = errors.New("controller takeover is no longer pending")
)

type controllerSnapshot struct {
	Revision              uint64 `json:"revision"`
	CommandTicket         string `json:"command_ticket,omitempty"`
	CommandTicketMillis   int64  `json:"command_ticket_ms,omitempty"`
	CommandSequence       uint64 `json:"command_sequence"`
	Epoch                 string `json:"epoch"`
	Generation            uint64 `json:"generation"`
	HeartbeatRequired     bool   `json:"heartbeat_required"`
	ClientID              string `json:"client_id,omitempty"`
	Active                bool   `json:"active"`
	ReadOnly              bool   `json:"read_only"`
	Reason                string `json:"reason,omitempty"`
	ActiveClientID        string `json:"active_client_id,omitempty"`
	ActiveClientAgeMillis int64  `json:"active_client_age_ms,omitempty"`
	LeaseExpiresInMillis  int64  `json:"lease_expires_in_ms,omitempty"`
	TakeoverInProgress    bool   `json:"takeover_in_progress,omitempty"`
	// RemoteHeld tells the owner tab that its phone remote is keeping the
	// lease alive, so a hidden owner stays awake to carry out the phone's
	// commands (ADR 0056).
	RemoteHeld bool `json:"remote_held,omitempty"`
	// BackgroundHold tells the owner tab that it may keep its own session
	// while it is hidden, by sending heartbeats marked as background (ADR 0080).
	BackgroundHold bool `json:"background_hold,omitempty"`
}

type controllerTakeoverResponse struct {
	Controller    controllerSnapshot `json:"controller"`
	Changed       bool               `json:"changed"`
	StopConfirmed bool               `json:"stop_confirmed"`
	StopSequence  uint64             `json:"stop_sequence"`
	Warning       string             `json:"warning,omitempty"`
}

func (s *Server) controllerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/controller", s.handleControllerState)
	mux.HandleFunc("POST /api/controller/heartbeat", s.handleControllerHeartbeat)
	mux.HandleFunc("POST /api/controller/takeover", s.handleControllerTakeover)
	mux.HandleFunc("GET /api/controller/commands/{id}", s.handleCommandReceipt)
}

func (s *Server) handleControllerState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.controllerState(r))
}

func (s *Server) handleControllerTakeover(w http.ResponseWriter, r *http.Request) {
	if !s.currentControllerEpoch(r) {
		writeError(w, http.StatusConflict, errors.New("server restarted; refresh before taking control"))
		return
	}
	if s.quiescing.Load() {
		writeError(w, http.StatusServiceUnavailable, errServerQuiescing)
		return
	}
	clientID := cleanControllerClientID(r.Header.Get(controllerHeaderName))
	if clientID == "" {
		writeError(w, http.StatusBadRequest, errors.New("controller takeover requires a client id header"))
		return
	}

	actor := controllerActor(r, clientID)
	controller, started, err := s.controller.BeginTakeover(actor)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":      err.Error(),
			"controller": controller,
		})
		return
	}
	if !started {
		writeJSON(w, http.StatusOK, controllerTakeoverResponse{
			Controller:    s.commandSnapshot(r, controller),
			Changed:       false,
			StopConfirmed: true,
			StopSequence:  s.stopSequence.Load(),
		})
		return
	}

	completed := false
	defer func() {
		if !completed {
			s.controller.CancelTakeover(actor)
		}
	}()

	_, stopErr := s.emergencyStop(r.Context(), "controller_takeover")
	if r.Context().Err() != nil {
		writeError(w, http.StatusConflict, errors.New("controller takeover was canceled"))
		return
	}
	controller, err = s.controller.CompleteTakeover(actor)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	completed = true
	s.recordAccessEvent(r.Context(), audit.Event{Kind: audit.ControlTransferred, Outcome: "success", Generation: controller.Generation, GrantID: actor.grantID, Operation: "takeover"})

	response := controllerTakeoverResponse{
		Controller:    s.commandSnapshot(r, controller),
		Changed:       true,
		StopConfirmed: stopErr == nil,
		StopSequence:  s.stopSequence.Load(),
	}
	if stopErr != nil {
		response.Warning = "Control transferred after local Stop, but physical Stop could not be confirmed: " +
			s.safeMotionErrorMessage(stopErr)
		if !s.capabilities(r).ConfigureHost {
			response.Warning = "Stop is unconfirmed. Check the device locally."
		}
	}
	s.logger.Info("controller ownership transferred",
		"stop_confirmed", response.StopConfirmed,
	)
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) controllerState(r *http.Request) controllerSnapshot {
	observe := s.controller.Observe
	if r.Header.Get(controllerBackgroundHeader) == "1" {
		observe = s.controller.Peek
	}
	snapshot := observe(controllerActor(r, clientIDFromRequest(r)))
	if !s.capabilities(r).Control {
		snapshot.Active, snapshot.ReadOnly = false, true
		snapshot.Reason = "this account is an observer; ask the administrator for a control permission"
	}
	return s.commandSnapshot(r, snapshot)
}

// keepsSessionWhileHidden reports whether a hidden tab may keep its own
// protected session: an administrator's full interface on this computer or its
// private network (ADR 0080). A page elsewhere, an operator and the phone
// remote stay under the foreground-only rule, because hiding such a page may
// mean that nobody is attending the device.
func (s *Server) keepsSessionWhileHidden(r *http.Request) bool {
	return s.capabilities(r).ConfigureHost && netaccess.SameNetwork(r)
}

func (s *Server) commandSnapshot(r *http.Request, snapshot controllerSnapshot) controllerSnapshot {
	if snapshot.Active && snapshot.HeartbeatRequired {
		snapshot.BackgroundHold = s.keepsSessionWhileHidden(r)
		snapshot.CommandSequence = s.commands.lastSequence(commandScope{actor: controllerActor(r, clientIDFromRequest(r)), generation: snapshot.Generation})
	}
	return snapshot
}

func (s *Server) requireController(w http.ResponseWriter, r *http.Request) bool {
	if !s.capabilities(r).Control {
		writeError(w, http.StatusForbidden, errors.New("this account does not have permission to control motion"))
		return false
	}
	if s.quiescing.Load() {
		writeError(w, http.StatusServiceUnavailable, errServerQuiescing)
		return false
	}
	snapshot, _ := s.controller.Authority(controllerActor(r, cleanControllerClientID(r.Header.Get(controllerHeaderName))))
	generationOK := true
	if snapshot.HeartbeatRequired {
		generation, err := strconv.ParseUint(r.Header.Get(controllerGenerationHeader), 10, 64)
		generationOK = err == nil && generation == snapshot.Generation && s.currentControllerEpoch(r)
	}
	if snapshot.Active && generationOK && r.Context().Err() == nil {
		if binding, ok := r.Context().Value(controllerRequestBindingKey{}).(*controllerRequestBinding); ok &&
			!binding.bind(&s.controller, controllerActor(r, clientIDFromRequest(r))) {
			writeError(w, http.StatusConflict, errors.New("controller changed before command admission"))
			return false
		}
		return s.admitControlCommand(w, r, snapshot)
	}
	message := "this client is read-only; the active controller owns device commands"
	if snapshot.Active && !generationOK {
		message = "controller state changed; refresh before sending another command"
	}
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":      message,
		"controller": snapshot,
	})
	return false
}

func controllerActor(r *http.Request, clientID string) controllerIdentity {
	if session, ok := authenticatedSession(r); ok {
		return sessionControllerIdentity(session.session, clientID)
	}
	return controllerIdentity{clientID: clientID}
}

func sessionControllerIdentity(session accounts.Session, clientID string) controllerIdentity {
	actor := controllerIdentity{clientID: clientID, sessionKey: session.Key}
	if grant := session.ControlGrant; grant != nil {
		actor.grantID = grant.ID
		if grant.ExpiresAt != nil {
			actor.grantExpires = *grant.ExpiresAt
		}
	}
	return actor
}

// keepControlAcrossLogin carries a live session to a repeated sign-in in the
// same browser. The new cookie replaces the one the controlling tab was using,
// so without this that tab loses its session within 15 seconds. Both logins
// must be valid and name the same account and control profile; the tab that
// signed in gains nothing by it.
func (s *Server) keepControlAcrossLogin(r *http.Request, next accounts.Session) {
	previous, ok := authenticatedSession(r)
	if !ok || previous.session.Account.ID != next.Account.ID || previous.session.Interface != next.Interface ||
		previous.session.ControlAccountID != next.ControlAccountID || !next.CanControl(time.Now()) {
		return
	}
	if s.controller.MoveSession(sessionControllerIdentity(previous.session, ""), sessionControllerIdentity(next, "")) {
		s.logger.Info("controller session kept across a new sign-in in the same browser")
	}
}

func (s *Server) currentControllerEpoch(r *http.Request) bool {
	_, authenticated := authenticatedSession(r)
	return !authenticated || r.Header.Get(controllerEpochHeader) == s.controller.epoch
}

func (s *Server) handleControllerHeartbeat(w http.ResponseWriter, r *http.Request) {
	if s.quiescing.Load() {
		writeError(w, http.StatusServiceUnavailable, errServerQuiescing)
		return
	}
	if !s.capabilities(r).Control {
		writeJSON(w, http.StatusOK, s.controllerState(r))
		return
	}
	actor := controllerActor(r, cleanControllerClientID(r.Header.Get(controllerHeaderName)))
	if actor.clientID == "" {
		writeError(w, http.StatusBadRequest, errors.New("controller heartbeat requires a client id header"))
		return
	}
	generation, err := strconv.ParseUint(r.Header.Get(controllerGenerationHeader), 10, 64)
	background := r.Header.Get(controllerBackgroundHeader) == "1"
	if actor.sessionKey != "" && (err != nil || !s.currentControllerEpoch(r) || background && !s.keepsSessionWhileHidden(r)) {
		writeJSON(w, http.StatusOK, s.controllerState(r))
		return
	}
	snapshot, claimed := s.controller.heartbeatTransition(actor, generation, background)
	if claimed {
		s.recordAccessEvent(r.Context(), audit.Event{Kind: audit.ControlClaimed, Outcome: "success", Generation: snapshot.Generation, GrantID: actor.grantID})
	}
	writeJSON(w, http.StatusOK, s.commandSnapshot(r, snapshot))
}

func (s *Server) bootstrapController(r *http.Request, sessionKey string) {
	actor := controllerIdentity{clientID: cleanControllerClientID(r.Header.Get(controllerHeaderName)), sessionKey: sessionKey}
	if actor.clientID == "" {
		if s.controller.BeginLocalLoss() {
			s.stopLostController("account_protection_enabled")
		}
		return
	}
	_, started, err := s.controller.BeginTakeover(actor)
	if err != nil || !started {
		return
	}
	defer s.controller.CancelTakeover(actor)
	_, _ = s.emergencyStop(r.Context(), "account_protection_enabled")
	if r.Context().Err() == nil {
		if snapshot, err := s.controller.CompleteTakeover(actor); err == nil {
			s.recordAccessEvent(r.Context(), audit.Event{Kind: audit.ControlTransferred, Outcome: "success", Generation: snapshot.Generation, Operation: "takeover"})
		}
	}
}

func clientIDFromRequest(r *http.Request) string {
	clientID := strings.TrimSpace(r.Header.Get(controllerHeaderName))
	if clientID == "" {
		clientID = strings.TrimSpace(r.URL.Query().Get("client_id"))
	}
	return cleanControllerClientID(clientID)
}

func cleanControllerClientID(clientID string) string {
	clientID = strings.TrimSpace(clientID)
	if len(clientID) > 120 {
		clientID = clientID[:120]
	}
	clientID = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r
		case r >= 'A' && r <= 'Z':
			return r
		case r >= '0' && r <= '9':
			return r
		case r == '-' || r == '_' || r == '.':
			return r
		default:
			return -1
		}
	}, clientID)
	return clientID
}

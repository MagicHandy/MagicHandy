package httpapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/audit"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/deviceapp"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

var errMotionUnavailable = errors.New("motion engine is unavailable for the configured transport")
var errServerQuiescing = errors.New("MagicHandy is shutting down")

const motionEventInterval = 125 * time.Millisecond

// Nearby subscribers can share a capture. Leave room for ticker jitter so
// one stream advances to a fresh playback estimate on its next emission.
const motionObservationShareWindow = motionEventInterval / 2

// motionRuntime owns the live motion engine used by the manual UI controls.
// It is nil-safe: when the configured transport is not a full command
// transport, the engine is absent and motion endpoints report unavailable
// rather than panicking.
type motionRuntime struct {
	life      deviceapp.Lifecycle
	transport transport.Transport
	simulated bool
}

// admittedMotionEngine carries the Stop epoch captured while the server still
// owned the engine. Modes can use their narrow Engine interface without
// reopening the admission race before Start.
type admittedMotionEngine struct {
	*motion.Engine
	admission uint64
}

func (engine admittedMotionEngine) Start(ctx context.Context, target motion.MotionTarget, settings config.MotionSettings) (motion.ActiveMotionState, error) {
	return engine.StartAtGeneration(ctx, target, settings, engine.admission)
}

func newMotionRuntime(runtime Runtime) motionRuntime {
	return motionRuntime{transport: runtime.MotionTransport, simulated: runtime.MotionSimulated}
}

// motionRequest is the optional body for start/target control.
type motionRequest struct {
	Pattern      string           `json:"pattern,omitempty"`
	SpeedPercent int              `json:"speed_percent,omitempty"`
	Lab          *motion.LabStart `json:"lab,omitempty"`
}

func (r motionRequest) target(settings config.MotionSettings) (motion.MotionTarget, error) {
	if r.Lab != nil {
		if r.Pattern != "" || r.SpeedPercent != 0 {
			return motion.MotionTarget{}, errors.New("motion lab and manual pattern fields cannot be mixed")
		}
		if r.Lab.SettingsKey != motion.LabSettingsKey(settings) {
			return motion.MotionTarget{}, errors.New("motion settings changed; refresh the lab preview before starting")
		}
		if r.Lab.Flow != nil {
			if r.Lab.Method != "flow" || r.Lab.Request != (motion.LabRequest{}) {
				return motion.MotionTarget{}, errors.New("flow and legacy lab fields cannot be mixed")
			}
			return motion.FlowTarget(*r.Lab.Flow, settings)
		}
		return r.Lab.Request.Target(r.Lab.Method)
	}
	if definition, ok := motion.BuiltinPatternDefinition(motion.PatternID(r.Pattern)); ok && slices.Contains(definition.Tags, motion.TagDeprecated) {
		return motion.MotionTarget{}, errors.New("legacy built-ins are disabled; select a continuous pattern")
	}
	return motion.MotionTarget{
		Label:        "Manual",
		Source:       motion.TargetSourceManualUI,
		PatternID:    motion.PatternID(r.Pattern),
		SpeedPercent: r.SpeedPercent,
	}, nil
}

// motionState returns a UI-facing snapshot; the "available" flag lets the
// frontend show an honest "motion unavailable" state instead of guessing.
func (s *Server) motionObservation(shared bool) map[string]any {
	s.observations.motionMu.Lock()
	defer s.observations.motionMu.Unlock()
	now, sequence := time.Now(), s.stopSequence.Load()
	if shared && s.observations.motionValue != nil && s.observations.motionStop == sequence && now.Sub(s.observations.motionCaptured) < motionObservationShareWindow {
		return maps.Clone(s.observations.motionValue)
	}
	state := s.motionStateValue()
	state["stop_sequence"] = sequence
	state["observation"] = s.observationStamp()
	s.observations.motionCaptured, s.observations.motionStop, s.observations.motionValue = now, sequence, state
	return maps.Clone(state)
}

func (s *Server) motionStateValue() map[string]any {
	state := map[string]any{"available": true}
	if engine := s.currentMotionEngine(); engine != nil {
		snapshot := engine.Observation()
		if snapshot.Running || snapshot.Paused || snapshot.Completing {
			// Any live run is newer than the latest fault.
			s.settleMotionFault()
			live := map[string]any{
				"available": true,
				"engine":    snapshot,
			}
			if fault := s.motionFaultValue(); fault != nil {
				live["fault"] = fault
			}
			return live
		}
		if snapshot.StartupRecovery != nil || snapshot.LinkedSession != nil && snapshot.LinkedSession.Status == "failed" {
			// Keep the failure visible after Stop, independently of whether
			// the selected connections are ready for another run.
			state["engine"] = snapshot
		}
	}
	if fault := s.motionFaultValue(); fault != nil {
		state["fault"] = fault
	}
	if err := s.playbackReadiness(); err != nil {
		state["available"] = false
		state["error"] = err.Error()
	}
	return state
}

func (s *Server) handleMotionState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.clientMotionState(r))
}

func (s *Server) handleMotionEvents(w http.ResponseWriter, r *http.Request) {
	_, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming responses are unavailable"))
		return
	}

	setSSEHeaders(w)
	w.WriteHeader(http.StatusOK)

	remoteTab := remoteIdentity(r, clientIDFromRequest(r))
	var remoteAfter uint64
	var sent motionStreamFrame
	// Every tick looks; an idle, unchanged observation goes out only on the
	// heartbeat. Remote commands are delivered on every tick either way.
	emit := func(shared, force bool) bool {
		observation := s.clientMotionObservation(r, shared)
		if due, frame := sent.due(observation, time.Now(), force); due {
			if err := writeSSE(w, "motion", observation); err != nil {
				return false
			}
			sent = frame
		}
		return s.deliverRemoteCommands(w, r, remoteTab, &remoteAfter)
	}
	changed := s.observations.nextMotionChange()
	if !emit(false, true) {
		return
	}

	ticker := time.NewTicker(motionEventInterval)
	defer ticker.Stop()
	for {
		force := false
		select {
		case <-s.lifecycleCtx.Done():
			return
		case <-r.Context().Done():
			return
		case <-changed:
			changed = s.observations.nextMotionChange()
			ticker.Reset(motionEventInterval)
			force = true
		case <-ticker.C:
		}
		if !emit(true, force) {
			return
		}
	}
}

func (s *Server) handleMotionStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	finishLab := s.cancelLabSession()
	defer finishLab()
	stopSequence := s.stopSequence.Load()

	var body motionRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if body.Lab != nil {
		ctx, finish, err := s.beginLabMotion(r.Context())
		if err != nil {
			writeError(w, http.StatusForbidden, err)
			return
		}
		defer finish()
		r = r.WithContext(ctx)
	}
	settings, _ := s.store.Snapshot()
	if _, err := body.target(settings.EffectiveMotion()); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	finishModeStop := func() {}
	if s.modes != nil {
		finishModeStop = s.modes.BeginUserStop()
	}
	defer finishModeStop()
	if state, err := s.stopActiveMotionForReplacement(r.Context(), "manual_test_replace"); err != nil {
		s.writeMotionResult(w, r, state, err)
		return
	}
	finishModeStop()
	// A canceled mode operation can publish its engine while being drained.
	// Recheck after the drain so manual testing never races a late mode start.
	if state, err := s.stopActiveMotionForReplacement(r.Context(), "manual_test_replace"); err != nil {
		s.writeMotionResult(w, r, state, err)
		return
	}
	engine, admission, err := s.motionEngineForStart()
	if err != nil {
		message := s.safeMotionErrorMessage(err)
		if !s.capabilities(r).ConfigureHost {
			message = clientFailure(message)
		}
		writeError(w, http.StatusServiceUnavailable, errors.New(message))
		return
	}
	settings, _ = s.store.Snapshot()
	// Revalidate after draining prior work; a settings edit may have occurred
	// during that wait. Stop epochs are checked independently below.
	target, err := body.target(settings.EffectiveMotion())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if s.stopSequence.Load() != stopSequence {
		writeError(w, http.StatusConflict, errors.New("motion start was invalidated by Emergency Stop"))
		return
	}
	state, err := engine.StartAtGeneration(r.Context(), target, settings.EffectiveMotion(), admission)
	s.writeMotionResult(w, r, state, err)
}

func (s *Server) handleMotionTarget(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}

	engine := s.currentMotionEngine()
	if engine == nil {
		writeError(w, http.StatusServiceUnavailable, errMotionUnavailable)
		return
	}
	state := engine.Snapshot()
	manualActive := state.Target.Source == motion.TargetSourceManualUI &&
		(state.Running || state.Starting || state.Paused || state.Completing)
	if !manualActive {
		writeError(w, http.StatusConflict, errors.New("manual target changes require an active manual motion test"))
		return
	}
	var body motionRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if body.Lab != nil {
		writeError(w, http.StatusBadRequest, errors.New("motion lab requires an explicit start"))
		return
	}
	settings, _ := s.store.Snapshot()
	target, err := body.target(settings.EffectiveMotion())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := engine.ApplyTarget(r.Context(), target, "ui_target")
	s.writeMotionResult(w, r, updated, err)
}

// handleMotionQuick patches motion settings (speed/stroke/direction), persists
// them, and applies them to any active loop immediately, so quick controls take
// effect without a save-and-restart cycle.
func (s *Server) handleMotionQuick(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}

	var body struct {
		SpeedMinPercent  *int    `json:"speed_min_percent,omitempty"`
		SpeedMaxPercent  *int    `json:"speed_max_percent,omitempty"`
		StrokeMinPercent *int    `json:"stroke_min_percent,omitempty"`
		StrokeMaxPercent *int    `json:"stroke_max_percent,omitempty"`
		ReverseDirection *bool   `json:"reverse_direction,omitempty"`
		Style            *string `json:"style,omitempty"`
		HandyModel       *string `json:"handy_model,omitempty"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if body.HandyModel != nil && !s.capabilities(r).ConfigureHost {
		writeError(w, http.StatusForbidden, errors.New(administratorHostAccessRequired))
		return
	}

	_, saved, err, refreshErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		motionSettings := current.Motion
		if body.SpeedMinPercent != nil {
			motionSettings.SpeedMinPercent = *body.SpeedMinPercent
		}
		if body.SpeedMaxPercent != nil {
			motionSettings.SpeedMaxPercent = *body.SpeedMaxPercent
		}
		if body.StrokeMinPercent != nil {
			motionSettings.StrokeMinPercent = *body.StrokeMinPercent
		}
		if body.StrokeMaxPercent != nil {
			motionSettings.StrokeMaxPercent = *body.StrokeMaxPercent
		}
		if body.ReverseDirection != nil {
			motionSettings.ReverseDirection = *body.ReverseDirection
		}
		if body.Style != nil {
			motionSettings.Style = *body.Style
		}
		if body.HandyModel != nil {
			motionSettings.HandyModel = *body.HandyModel
		}
		current.Motion = motionSettings
		return current, nil
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	payload := map[string]any{"motion": saved.Public().Motion}
	if engine := s.currentMotionEngine(); engine != nil {
		payload["engine"] = s.clientMotionSnapshot(r, engine.Snapshot())
	}
	status := http.StatusOK
	if refreshErr != nil {
		status = http.StatusBadGateway
		payload["error"] = "settings were saved, but active motion could not apply them"
	}
	writeJSON(w, status, payload)
}

type emergencyStopResult struct {
	pending            bool
	state              motion.ActiveMotionState
	transportResult    transport.CommandResult
	engineAvailable    bool
	transportAvailable bool
}

func (s *Server) handleMotionStop(w http.ResponseWriter, r *http.Request) {
	s.handleEmergencyStop(w, r, "ui_stop")
}

// ConsoleStopResult is the outcome of a Stop from the launch console.
type ConsoleStopResult struct {
	Status string
	// Available reports that a motion engine or device transport received it.
	Available bool
	// Confirmed reports that the device acknowledged it.
	Confirmed bool
}

// ConsoleStop serves the launch console's Stop key. It shares the Stop
// button's emergency-stop path, admission and audit, so the device can be
// stopped from the console window even with no browser open.
func (s *Server) ConsoleStop(ctx context.Context) (ConsoleStopResult, error) {
	outcome, err := s.emergencyStopWithAdmission(ctx, "console_stop", &s.stopAdmission)
	return s.consoleStopFeedback(outcome, err)
}

func (s *Server) consoleStopFeedback(outcome emergencyStopResult, err error) (ConsoleStopResult, error) {
	available, confirmed := stopConfirmation(outcome, err)
	result := ConsoleStopResult{Status: stopStatus(outcome, err), Available: available, Confirmed: confirmed}
	if err != nil {
		return result, errors.New(s.safeMotionErrorMessage(err))
	}
	return result, nil
}

func (s *Server) handleEmergencyStop(w http.ResponseWriter, r *http.Request, reason string) {
	finishUnreadBody(w, r)
	outcome, err := s.emergencyStopWithAdmission(r.Context(), reason, &s.stopAdmission)
	s.writeEmergencyStopReply(w, r, outcome, err)
}

func (s *Server) writeEmergencyStopReply(w http.ResponseWriter, r *http.Request, outcome emergencyStopResult, err error) {
	if s.auth.authenticationRequired() || outcome.pending {
		s.writePublicStopResult(w, outcome, err)
		return
	}
	status, payload := stopReply(outcome, err)
	if outcome.engineAvailable {
		payload["engine"] = s.clientMotionSnapshot(r, outcome.state)
	} else if outcome.transportAvailable {
		payload["transport_result"] = transport.SafeCommandResult(outcome.transportResult)
	}
	if err != nil {
		message := s.safeMotionErrorMessage(err)
		if !outcome.engineAvailable && !outcome.transportAvailable {
			message = "stop could not reach the configured transport: " + message
		}
		payload["error"] = message
	}
	writeBoundedJSON(w, status, payload)
}

func (s *Server) emergencyStop(ctx context.Context, reason string) (outcome emergencyStopResult, err error) {
	return s.emergencyStopWithAdmission(ctx, reason, nil)
}

func (s *Server) emergencyStopWithAdmission(ctx context.Context, reason string, admission *stopAdmissionRuntime) (outcome emergencyStopResult, err error) {
	var sequence uint64
	defer func() {
		result := "success"
		if _, confirmed := stopConfirmation(outcome, err); !confirmed {
			result = "unconfirmed"
		}
		s.recordAccessEvent(ctx, audit.Event{Kind: audit.StopFinished, Outcome: result, Operation: auditStopOperation(reason), StopSequence: sequence})
	}()
	finishStop, sequence := s.beginGlobalStop(reason, ctx)
	defer finishStop()
	var request *stopAdmission
	if admission != nil {
		// Invalidate before choosing a shared operation. A request delayed
		// before invalidation cannot reuse a Stop from before a newer Start.
		request = admission.enter()
		defer request.release()
		if !request.leader {
			return request.await(ctx)
		}
	}
	return s.dispatchEmergencyStop(ctx, reason, request)
}

func (s *Server) dispatchEmergencyStop(ctx context.Context, reason string, request *stopAdmission) (outcome emergencyStopResult, err error) {
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	// The Coyote's zero and the Intiface StopAllDevices run beside the engine
	// Stop rather than after it.
	waitCoyote := s.startCoyoteZero()
	waitIntiface := s.startIntifaceEmergencyStop()
	waitAutoblow := s.startAutoblowEmergencyStop()

	// The engine and the selected fallback transport are mutually exclusive.
	// Holding lifecycleMu prevents a replacement engine from appearing between
	// that decision and physical Stop.
	releaseOwner := s.motion.life.Hold()
	defer releaseOwner()
	if request != nil {
		defer func() { request.complete(outcome, err) }()
	}
	// Complete shared Stop replies only after both outputs have finished, and
	// include a failed zero in confirmation rather than only logging it.
	defer func() { err = errors.Join(err, waitCoyote(), waitIntiface(), waitAutoblow()) }()
	stopped, err := s.motion.life.Stop(stopCtx, reason, func(owner string) error {
		named := make(chan error, 1)
		go func() { named <- s.stopNamedHandysOutsideEngine(stopCtx, owner, reason) }()
		return errors.Join(s.stopHandyOutsideEngine(stopCtx, owner, reason), <-named)
	}, func() (transport.CommandResult, error) {
		return s.stopSelectedTransport(stopCtx, reason+"_no_engine")
	})
	// Re-settle after draining the engine so a recovery fault that raced with
	// Stop cannot leave an active fault badge after Stop completed. The
	// engine's own fault covers a recovery that is still archiving it.
	s.settleMotionFaultAfterStop(stopped.State.Fault)
	return emergencyStopResult{state: stopped.State, engineAvailable: stopped.Engine, transportResult: stopped.Result,
		transportAvailable: !stopped.Engine && stopped.Result.Status != "no_devices" && (err == nil || stopped.Result.Transport != "")}, err
}

func (s *Server) beginGlobalStop(reason string, origins ...context.Context) (func(), uint64) {
	// Publish every emergency-stop activation, including repeated idle stops,
	// so browser-owned capture can discard pending speech in every client.
	finishInvalidation, sequence := s.invalidateWorkForStop(reason, origins...)
	// A Stop supersedes any fault: motion is now stopped because it was asked to be.
	s.settleMotionFault()
	s.nativeBluetooth.owner.Interrupt()
	s.interruptNamedHandys()
	// Mark autonomous modes stopped before touching the engine, but drain their
	// goroutine only after Engine.Stop has canceled any blocked mode startup.
	finishModeStop := func() {}
	if s.modes != nil {
		finishModeStop = s.modes.BeginUserStop()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			finishModeStop()
			finishInvalidation()
		})
	}, sequence
}

func stopAcknowledgementError(result transport.CommandResult, err error) error {
	if err == nil && !result.ConfirmsStop() {
		return errors.New("device did not acknowledge Stop")
	}
	return err
}

func (s *Server) stopSelectedTransport(ctx context.Context, reason string) (transport.CommandResult, error) {
	commandTransport, buildErr := s.newSelectedStopTransport()
	if commandTransport == nil {
		return transport.CommandResult{OK: buildErr == nil, Status: "no_devices"}, buildErr
	}
	result, stopErr := commandTransport.Stop(ctx, transport.StopCommand{Reason: reason})
	switch selected := commandTransport.(type) {
	case *transport.CloudRESTTransport:
		diagnostics := s.saveCloudDiagnostics(selected.Diagnostics())
		s.traceCloudResult(reason, diagnostics, result)
	case *transport.BrowserBluetoothTransport:
		diagnostics := selected.Diagnostics()
		if diagnostics.Name == transport.BrowserBluetoothName {
			diagnostics = s.saveBluetoothDiagnostics(diagnostics)
		}
		s.traceBluetoothResult(reason, diagnostics, result)
	}
	return result, errors.Join(buildErr, stopErr)
}

func (s *Server) invalidateWorkForStop(reason string, origins ...context.Context) (func(), uint64) {
	// Let the stop-causing request deliver its acknowledgement. Every other
	// request admitted under the old protected generation is canceled.
	for _, origin := range origins {
		if detach, ok := origin.Value(controllerCancellationKey{}).(func() bool); ok {
			detach()
		}
	}
	cause := errChatEmergencyStop
	if reason == "position_reset" {
		cause = errChatPositionReset
	}
	s.controller.advanceStopGeneration(cause)
	sequence := s.stopSequence.Add(1)
	if reason == "position_reset" {
		s.recordPositionResetSequence(sequence)
	}
	// Local readiness checks and warmups are not chat turns. Cancel their
	// scheduler lane too, including installations without account sessions.
	s.llmRequests.invalidate()
	s.edgePaces.reset(false)
	s.cloudRequests.invalidate()
	s.motionReview.invalidate()
	s.hostedRequests.invalidate()
	finishLab := s.cancelLabSession()
	if s.mediaSync != nil {
		s.mediaSync.Invalidate(reason)
	}
	// A remote command requested before this Stop must not run after it.
	if s.remote != nil {
		s.remote.Clear(s.stopCommandClearedMessage())
	}
	s.chatWorkspace.CancelTurns()
	// No lock is taken around invalidation: the epoch above is already
	// published, so a chat turn that submits speech concurrently either lands
	// before this sweep and is invalidated here, or observes the new epoch and
	// cancels its own request (enqueueSpeechAt). Waiting on a shared delivery
	// mutex here would put settings and worker-spawn latency ahead of the
	// physical Stop below.
	pendingASR := s.voice.InvalidateAll(voice.RoleASR)
	pendingTTS := s.voice.InvalidateAll(voice.RoleTTS)
	return func() {
		finishLab()
		s.voice.CancelInvalidated(voice.RoleASR, pendingASR)
		s.voice.CancelInvalidated(voice.RoleTTS, pendingTTS)
	}, sequence
}

func (s *Server) newHandyStopTransport(settings config.Settings) (transport.Transport, error) {
	if s.motion.transport != nil {
		return s.motion.transport, nil
	}
	if s.motion.simulated {
		return nil, errors.New("motion simulator is unavailable")
	}
	if settings.Device.HSPDispatchOwner == config.DispatchOwnerCloudREST {
		return s.newCloudTransportForControl()
	}
	return s.newHandyMotionTransport(settings)
}

// handleMotionPause freezes active motion (phase retained for resume). Unlike
// Stop it is a control action, so read-only clients cannot trigger it.
func (s *Server) handleMotionPause(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	finishModePause, admitted := s.modes.BeginUserPause()
	engine := s.currentMotionEngine()
	if engine == nil {
		finishModePause(false)
		writeError(w, http.StatusServiceUnavailable, errMotionUnavailable)
		return
	}
	if !admitted {
		finishModePause(false)
		s.writeMotionResult(w, r, engine.Snapshot(), nil)
		return
	}
	state, err := engine.Pause(r.Context(), "ui_pause")
	finishModePause(state.Paused)
	if state.Paused {
		s.observations.notifyMotionChange()
	}
	s.writeMotionResult(w, r, state, err)
}

func (s *Server) handleMotionResume(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	finishModeResume, admitted := s.modes.BeginUserResume()
	engine := s.currentMotionEngine()
	if engine == nil {
		finishModeResume(false)
		writeError(w, http.StatusServiceUnavailable, errMotionUnavailable)
		return
	}
	if !admitted {
		finishModeResume(false)
		s.writeMotionResult(w, r, engine.Snapshot(), nil)
		return
	}
	// A persisted settings transition and Resume must agree on the first wire
	// command. Stop does not take this lock and can interrupt startup.
	state, err := s.motion.life.Resume(r.Context(), engine, func() config.MotionSettings {
		latest, _ := s.store.Snapshot()
		return latest.EffectiveMotion()
	})
	finishModeResume(err == nil && state.Running && !state.Paused)
	s.writeMotionResult(w, r, state, err)
}

// writeMotionResult always returns the resolved engine state so the UI can
// reconcile optimistic controls, and reports transport failures as 502 with the
// state attached rather than a bare error.
func (s *Server) writeMotionResult(w http.ResponseWriter, r *http.Request, state motion.ActiveMotionState, err error) {
	status := http.StatusOK
	payload := map[string]any{"available": true, "engine": s.clientMotionSnapshot(r, state)}
	if err != nil {
		status = http.StatusBadGateway
		payload["error"] = s.safeMotionErrorMessage(err)
		if !s.capabilities(r).ConfigureHost {
			payload["error"] = administratorDetails
		}
	}
	writeJSON(w, status, payload)
}

func (s *Server) safeMotionErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	if safeCloud := safeCloudErrorMessage(err); safeCloud != err.Error() {
		return safeCloud
	}
	settings, _ := s.store.Snapshot()
	switch settings.Device.HSPDispatchOwner {
	case config.DispatchOwnerCloudREST:
		return safeCloudErrorMessage(err)
	case config.DispatchOwnerBrowserBluetooth:
		return safeBluetoothErrorMessage(err)
	default:
		return err.Error()
	}
}

// refreshActiveMotion applies saved settings to running motion immediately so
// quick controls take effect without a stop/start (ADR 0002, Invariant 9).
func (s *Server) refreshActiveMotion(ctx context.Context, settings config.MotionSettings) error {
	return s.motion.life.ApplySettings(ctx, settings)
}

func (s *Server) updateSettingsAndRuntime(
	ctx context.Context,
	mutate func(config.Settings) (config.Settings, error),
) (previous config.Settings, saved config.Settings, saveErr error, runtimeErr error) {
	releaseSettings := s.motion.life.HoldSettings()
	defer releaseSettings()

	previous, saved, saveErr = s.store.UpdateContext(ctx, mutate)
	if saveErr != nil {
		return previous, saved, saveErr, nil
	}
	// Persisted settings remain authoritative if the requesting browser goes
	// away. Runtime transitions, especially transport teardown, must therefore
	// not be canceled by request disconnect.
	transitionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	runtimeErr = s.applySettingsRuntimeTransition(transitionCtx, previous, saved)
	return previous, saved, nil, runtimeErr
}

func (s *Server) applySettingsRuntimeTransition(ctx context.Context, previous config.Settings, next config.Settings) error {
	s.applyPlanningSettingsTransition(previous, next)
	s.applyVoiceSettingsTransition(previous, next)
	var runtimeErr error
	if previous.Labs.Enabled && !next.Labs.Enabled {
		runtimeErr = s.disableLabs(ctx)
	}
	if s.media != nil && !slices.Equal(previous.Media.LibraryPaths, next.Media.LibraryPaths) {
		if _, err := s.media.RetainLocations(ctx, next.Media.LibraryPaths); err != nil {
			runtimeErr = errors.Join(runtimeErr, fmt.Errorf("apply media library settings: %w", err))
		}
	}
	runtimeErr = errors.Join(runtimeErr, s.applyLLMSettingsTransition(ctx, previous.LLM, next.LLM))
	stoppedForDevice, deviceErr := s.applyDeviceSettingsTransition(ctx, previous, next)
	runtimeErr = errors.Join(runtimeErr, deviceErr)
	if stoppedForDevice {
		return runtimeErr
	}
	if stopped, stopErr := s.stopMediaForPolicyChange(ctx, previous, next); stopped {
		return errors.Join(runtimeErr, stopErr)
	}
	// Prompt, persona, and other non-motion settings must not emit transport
	// traffic. Live refresh is only for an actual MotionSettings change.
	if previous.Motion == next.Motion {
		return runtimeErr
	}
	return errors.Join(runtimeErr, s.refreshActiveMotion(ctx, next.EffectiveMotion()))
}

// applyDeviceSettingsTransition stops active motion, including any autonomous
// mode, when what it drives or how it reaches the Handy changed, and applies
// Coyote settings. It reports whether motion was stopped.
func (s *Server) applyDeviceSettingsTransition(ctx context.Context, previous, next config.Settings) (bool, error) {
	namedStopped, namedErr := s.applyHandyConnectionsTransition(ctx, previous, next)
	dispatchOwnerChanged := previous.Device.HSPDispatchOwner != next.Device.HSPDispatchOwner
	handyRemoved := previous.Device.HasDevice(config.DeviceOutputHandy) && !next.Device.HasDevice(config.DeviceOutputHandy)
	ownerChanged := dispatchOwnerChanged || !slices.Equal(previous.Device.PlaybackSet(), next.Device.PlaybackSet()) || previous.Device.LinkedFailurePolicy != next.Device.LinkedFailurePolicy || handyRemoved
	intifaceAddressChanged := previous.Device.IntifaceServerAddress != next.Device.IntifaceServerAddress
	cloudConfigChanged := previous.Device.FirmwareAPIRequirement != next.Device.FirmwareAPIRequirement ||
		previous.Device.APIApplicationIDSource != next.Device.APIApplicationIDSource ||
		previous.Device.APIApplicationIDOverride != next.Device.APIApplicationIDOverride ||
		previous.Device.HandyConnectionKey != next.Device.HandyConnectionKey
	if !ownerChanged && !intifaceAddressChanged && !cloudConfigChanged {
		return namedStopped, errors.Join(namedErr, s.applyCoyoteSettingsTransition(previous, next), s.applyVibratorSettingsTransition(ctx, previous, next),
			s.applyAutoblowSettingsTransition(ctx, previous, next))
	}
	reason := "transport_config_changed"
	if ownerChanged {
		reason = "dispatch_owner_changed"
	}
	if s.modes != nil {
		s.modes.Stop(reason)
	}
	stopErr := s.stopAndClearMotionEngine(ctx, reason)
	// The Intiface session is shared by every device that reaches it. A new
	// address ends it for all of them; the Handy leaving Intiface releases
	// only its own lease. Changing playback alone keeps the session.
	var removeErr error
	switch {
	case intifaceAddressChanged:
		s.closeIntiface()
	case dispatchOwnerChanged && previous.Device.HSPDispatchOwner == config.DispatchOwnerIntiface:
		removeErr = s.releaseIntifaceLease(ctx, config.DeviceOutputHandy)
	}
	if dispatchOwnerChanged && previous.Device.HSPDispatchOwner == config.DispatchOwnerNativeBluetooth {
		removeErr = s.nativeBluetooth.owner.Disconnect(ctx)
	}
	if handyRemoved {
		removeErr = errors.Join(removeErr, s.removeHandyConnection(ctx, previous))
	}
	return true, errors.Join(namedErr, stopErr, removeErr, s.applyCoyoteSettingsTransition(previous, next), s.applyVibratorSettingsTransition(ctx, previous, next),
		s.applyAutoblowSettingsTransition(ctx, previous, next))
}

func (s *Server) applyPlanningSettingsTransition(previous, next config.Settings) {
	deviceOrModeChanged := previous.Motion != next.Motion || previous.Autopilot != next.Autopilot || !reflect.DeepEqual(previous.Device, next.Device)
	if !deviceOrModeChanged && localRuntimeEditOnly(previous.LLM, next.LLM) {
		s.motionReview.invalidate()
		if s.modes != nil {
			s.modes.NotifyAutopilotSettingsChanged()
		}
	} else if deviceOrModeChanged || !reflect.DeepEqual(previous.LLM, next.LLM) {
		s.invalidateCloudPlanning()
	}
	s.removeDeletedConnectionKeys(previous.LLM.Connections, next.LLM.Connections)
}

// A saved local worker can change while named connections continue serving chat.
// Shared prompt, role and motion settings still invalidate all affected work.
func localRuntimeEditOnly(previous, next config.LLMSettings) bool {
	if !next.ConversationSettings().IsHosted() || reflect.DeepEqual(previous, next) {
		return false
	}
	previous.Provider, previous.Model, previous.LocalCapabilityLevel = next.Provider, next.Model, next.LocalCapabilityLevel
	previous.ManagedLoadPolicy, previous.LlamaCPPMode = next.ManagedLoadPolicy, next.LlamaCPPMode
	previous.LlamaCPPBaseURL, previous.LlamaCPPContextSize = next.LlamaCPPBaseURL, next.LlamaCPPContextSize
	previous.OllamaBaseURL, previous.OllamaModelsPath = next.OllamaBaseURL, next.OllamaModelsPath
	return reflect.DeepEqual(previous, next)
}

// removeDeletedConnectionKeys runs only after a successful save, so a
// discarded draft never loses a key. Only ids the save removed are touched.
func (s *Server) removeDeletedConnectionKeys(previous, next []config.ModelConnection) {
	if s.cloudPlanning.auth == nil {
		return
	}
	kept := make(map[string]bool, len(next))
	for _, connection := range next {
		kept[connection.ID] = true
	}
	var removed []string
	for _, connection := range previous {
		if !kept[connection.ID] {
			removed = append(removed, connection.ID)
		}
	}
	if len(removed) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.cloudPlanning.auth.RemoveConnectionKeys(ctx, removed); err != nil {
		s.logger.Warn("remove deleted model connection keys", "error", err)
	}
}

// stopMediaForPolicyChange ends an active clock-locked run when a setting it
// baked into its buffered points changed. Neither the script offset nor the
// speed cap can be applied to points the device has already accepted.
func (s *Server) stopMediaForPolicyChange(
	ctx context.Context,
	previous config.Settings,
	next config.Settings,
) (bool, error) {
	// The script offset is deliberately absent: it moves the clock the video
	// follows rather than the points the device holds, so it applies live.
	switch {
	case previous.Media.ScriptSmoothingPercent != next.Media.ScriptSmoothingPercent,
		previous.Media.PeakRoundingMillis != next.Media.PeakRoundingMillis:
		return s.stopActiveMedia(ctx, "media_script_filters_changed")
	case mediaSpeedPolicyChanged(previous.Motion, next.Motion):
		return s.stopActiveMedia(ctx, "media_speed_policy_changed")
	default:
		return false, nil
	}
}

// stopActiveMedia ends a clock-locked run whose buffered points were built
// under a policy that no longer applies. Already-accepted HSP points cannot be
// rewritten, so the honest response is to stop and let playback re-arm.
func (s *Server) stopActiveMedia(ctx context.Context, reason string) (bool, error) {
	engine := s.currentMotionEngine()
	if engine == nil {
		return false, nil
	}
	state := engine.Snapshot()
	if state.Target.Source != motion.TargetSourceMedia || !motionStateActive(state) {
		return false, nil
	}
	if s.mediaSync != nil {
		s.mediaSync.Invalidate(reason)
	}
	return true, s.stopAndClearActiveMediaEngine(ctx, reason)
}

func mediaSpeedPolicyChanged(previous, next config.MotionSettings) bool {
	return previous.ApplyVideoSpeedLimit != next.ApplyVideoSpeedLimit ||
		(next.ApplyVideoSpeedLimit && (previous.SpeedMaxPercent != next.SpeedMaxPercent ||
			previous.HandyModel != next.HandyModel))
}

func motionStateActive(state motion.ActiveMotionState) bool {
	return state.Running || state.Starting || state.Paused || state.Completing
}

func (s *Server) stopMediaEngineIfOwned(
	ctx context.Context,
	videoID string,
	reason string,
) (motion.ActiveMotionState, bool, error) {
	releaseOwner := s.motion.life.Hold()
	defer releaseOwner()
	engine := s.currentMotionEngine()
	if engine == nil {
		return motion.ActiveMotionState{}, false, nil
	}
	state := engine.Snapshot()
	if state.Target.Source != motion.TargetSourceMedia ||
		state.Target.MediaID != videoID ||
		!motionStateActive(state) {
		return state, false, nil
	}
	stopped, err := engine.Stop(ctx, reason)
	return stopped, true, err
}

func (s *Server) stopAndClearActiveMediaEngine(ctx context.Context, reason string) error {
	releaseOwner := s.motion.life.Hold()
	defer releaseOwner()
	engine := s.currentMotionEngine()
	if engine == nil {
		return nil
	}
	state := engine.Snapshot()
	if state.Target.Source != motion.TargetSourceMedia || !motionStateActive(state) {
		return nil
	}
	return s.stopAndClearMotionEngineLocked(ctx, reason)
}

func (s *Server) stopAndClearMotionEngine(ctx context.Context, reason string) error {
	releaseOwner := s.motion.life.Hold()
	defer releaseOwner()
	return s.stopAndClearMotionEngineLocked(ctx, reason)
}

func (s *Server) stopAndClearMotionEngineLocked(ctx context.Context, reason string) error {
	return s.motion.life.Retire(ctx, reason)
}

// Quiesce rejects new controller work, drains autonomous planners, and stops
// device motion before HTTP shutdown waits for active handlers.
func (s *Server) Quiesce() {
	s.quiescing.Store(true)
	s.quiesceOnce.Do(func() {
		if s.lifecycleCancel != nil {
			s.lifecycleCancel()
		}
		finishInvalidation, _ := s.invalidateWorkForStop("server_shutdown")
		defer finishInvalidation()
		if s.mediaSync != nil {
			s.mediaSync.Shutdown()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.stopAndClearMotionEngine(ctx, "server_shutdown")
		if s.modes != nil {
			s.modes.Shutdown()
		}
		s.closeIntiface()
		s.closeNamedHandys(ctx)
		s.closeCoyote()
		// Closing stops a connected Autoblow device: nothing else would, since
		// its motor keeps its last speed until told otherwise.
		s.closeAutoblow()
		_ = s.nativeBluetooth.owner.Close()
	})
}

// Close releases runtime and datastore resources after quiescing device work.
// It is idempotent so startup failures and deferred shutdown can share it.
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		s.Quiesce()
		s.edgePaces.reset(true)
		s.motionReview.close()
		if s.cloudPlanning.auth != nil {
			s.cloudPlanning.auth.Close()
		}
		if s.networkAutomation != nil {
			s.networkAutomation.Close()
		}
		s.closeAccessWorkers()
		s.stopModelCheck()
		// An admitted install may still be registering its completion worker.
		s.runtimeUpdateMu.Lock()
		updateDone := s.runtimeUpdateDone
		s.runtimeUpdateMu.Unlock()
		if updateDone != nil {
			<-updateDone
		}
		s.stopLLMAutoload()
		if s.setup != nil {
			s.setup.Close()
		}
		if err := s.closeLLM(); err != nil {
			s.logger.Warn("LLM provider did not close cleanly during shutdown", "error", err)
		}
		if s.managedLLM != nil {
			s.managedLLM.Close()
		}
		s.stopVoiceAutoload()
		if s.voice != nil {
			s.voice.Shutdown()
		}
		if s.chatLog != nil {
			settings, _ := s.store.Snapshot()
			if err := s.chatWorkspace.ReconcileShutdown(settings.Chat.KeepUnsavedOnExit); err != nil {
				s.logger.Warn("chat workspace did not reconcile cleanly during shutdown", "error", err)
			}
			_ = s.chatLog.Close()
		}
		if s.patterns != nil {
			_ = s.patterns.Close()
		}
		if s.media != nil {
			_ = s.media.Close()
		}
		if s.models != nil {
			_ = s.models.Close()
		}
		if s.personas != nil {
			_ = s.personas.Close()
		}
		s.personalization.Close()
		if s.traceArchive != nil {
			s.traceArchive.close()
		}
		if s.faultArchive != nil {
			s.faultArchive.close()
		}
		if s.planningArchive != nil {
			s.planningArchive.close()
		}
		s.closeMotionFaults()
		if s.accessAudit != nil {
			s.recordAccessEvent(context.Background(), audit.Event{Kind: audit.ServerStopped, Outcome: "success", Operation: "shutdown", StopSequence: s.stopSequence.Load()})
			s.accessAudit.Close()
		}
		if s.store != nil {
			_ = s.store.Close()
		}
	})
}

func (s *Server) motionEngineForStart() (*motion.Engine, uint64, error) {
	return s.motion.life.Admit(func() (string, bool, error) {
		if s.quiescing.Load() {
			return "", false, errServerQuiescing
		}
		if s.coyote.owner.Status().ReferencePulse {
			return "", false, errors.New("wait for the Coyote channel test to finish before starting playback")
		}
		settings, _ := s.store.Snapshot()
		// A fresh chat start can supply a new independent envelope even
		// when the previously selected scalar is zero.
		if reason := s.soloVibratorBlock(settings.Device); reason != "" && reason != "level_zero" {
			return "", false, vibratorBlockError(reason)
		}
		return s.engineOwnerKey(settings.Device), settings.Device.Plays(config.DeviceOutputCoyote), nil
	}, func() (*motion.Engine, error) {
		owner, err := s.newSelectedMotionTransport()
		if err != nil {
			return nil, err
		}
		engine, err := motion.NewEngine(motion.EngineOptions{Transport: owner, Traces: s.traces,
			ArchiveTrace: s.persistLastMotionTrace, ArchiveFault: s.persistMotionFault})
		if err == nil {
			settings, _ := s.store.Snapshot()
			if settings.Device.Plays(config.DeviceVibrator) {
				if v, err := s.currentVibrator(); err == nil {
					setVibrationResolution(engine, v.Status(), settings.Vibration.TimingOffsetMillis)
				}
			}
		}
		return engine, err
	})
}

func (s *Server) motionAdmissionFor(engine *motion.Engine) (uint64, error) {
	releaseOwner := s.motion.life.Hold()
	defer releaseOwner()
	if s.quiescing.Load() {
		return 0, errServerQuiescing
	}
	current, _ := s.currentMotionEngineWithOwner()
	if current != engine {
		return 0, errMotionUnavailable
	}
	return engine.AdmissionGeneration(), nil
}

func (s *Server) stopActiveMotionForReplacement(ctx context.Context, reason string) (motion.ActiveMotionState, error) {
	engine := s.currentMotionEngine()
	if engine == nil {
		return motion.ActiveMotionState{}, nil
	}
	state := engine.Snapshot()
	if !state.Running && !state.Starting && !state.Completing && !state.Paused {
		return state, nil
	}
	return engine.Stop(ctx, reason)
}

func (s *Server) newHandyMotionTransport(settings config.Settings) (transport.Transport, error) {
	if s.motion.transport != nil {
		return s.motion.transport, nil
	}
	if s.motion.simulated {
		return nil, errors.New("motion simulator is unavailable")
	}
	if settings.Device.HSPDispatchOwner == config.DispatchOwnerNativeBluetooth {
		if !s.nativeBluetooth.owner.Status().Connected {
			return nil, errors.New("native Bluetooth is not connected")
		}
		return s.nativeBluetooth.owner.NewTransport(transport.HandyBluetoothOptions{ReverseDirection: settings.EffectiveMotion().ReverseDirection}), nil
	}
	switch settings.Device.HSPDispatchOwner {
	case config.DispatchOwnerCloudREST:
		cloud, err := s.newCloudTransport()
		if err != nil {
			return nil, err
		}
		return cloud, nil
	case config.DispatchOwnerBrowserBluetooth:
		snapshot := s.bluetooth.bridge.Snapshot()
		if !snapshot.Ready {
			message := snapshot.Message
			if message == "" {
				message = "Bluetooth is not connected."
			}
			return nil, fmt.Errorf("browser Bluetooth is not ready: %s", message)
		}
		bluetooth, err := s.newBluetoothTransport()
		if err != nil {
			return nil, err
		}
		return bluetooth, nil
	case config.DispatchOwnerIntiface:
		return s.readyIntifaceHandy()
	default:
		return nil, errMotionUnavailable
	}
}

func (s *Server) readyIntifaceHandy() (*transport.Intiface, error) {
	intiface, err := s.currentIntiface()
	if err != nil {
		return nil, err
	}
	s.intiface.mu.Lock()
	leased := s.intiface.leases[config.DeviceOutputHandy]
	s.intiface.mu.Unlock()
	if !leased {
		return nil, errors.New("connect the Handy through Intiface first")
	}
	status := intiface.Status()
	if status.SelectedDeviceIndex == nil || status.SelectedActuatorIndex == nil {
		return nil, errors.New("an Intiface linear actuator must be selected")
	}
	return intiface, nil
}

func (s *Server) currentMotionEngine() *motion.Engine {
	engine, _ := s.motion.life.Current()
	return engine
}

func (s *Server) currentMotionEngineWithOwner() (*motion.Engine, string) {
	return s.motion.life.Current()
}

func (s *Server) setMotionEngine(engine *motion.Engine, owner string) {
	s.motion.life.Install(engine, owner)
}

package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// A live run keeps the devices it started with (ADR 0081). The saved device
// list describes the next start: a device added to playback waits for it, and
// one a run does not drive can be changed freely. Taking a companion out stops
// only that companion. The run ends when its clock device leaves or changes
// its connection, because nothing else can carry on that device's timing.

func motionRunLive(state motion.ActiveMotionState) bool {
	return state.Running || state.Starting || state.Completing || state.Paused
}

// runDevices lists the devices an engine was built for, its clock first.
func runDevices(owner string) []string {
	devices, _, _ := strings.Cut(owner, "/")
	if devices == "" || devices == config.DeviceOutputNone {
		return nil
	}
	return strings.Split(devices, "+")
}

// departed reports a device that no longer takes part in a run it started in.
func departed(state motion.ActiveMotionState, device string) bool {
	linked := state.LinkedSession
	return linked != nil && (slices.Contains(linked.RetiredDevices, device) || slices.Contains(linked.LeftDevices, device))
}

// liveRunKeepsEngine reports whether the live run still matches the devices it
// drives. Everything else in the saved list may differ until the next start.
func (s *Server) liveRunKeepsEngine(device config.DeviceSettings) (string, bool) {
	engine, owner := s.currentMotionEngineWithOwner()
	if engine == nil {
		return "", false
	}
	state := engine.Observation()
	if !state.Running && !state.Starting && !state.Paused {
		// A finishing run takes no more edits: whatever follows is a new start.
		return "", false
	}
	current := 0
	for _, id := range runDevices(owner) {
		if departed(state, id) {
			continue
		}
		if !device.Plays(id) || !strings.Contains(owner+"/", s.deviceBinding(device, id, true)+"/") {
			return "", false
		}
		current++
	}
	return owner, current > 0
}

// endDeviceInRun ends one device's part in the current run before its
// connection or participation changes. The others keep playing when the
// device is a companion. When it is the run clock, or the last one playing,
// the run and any mode driving it stop. saved is the playback set the device
// belonged to. It reports whether motion was stopped.
func (s *Server) endDeviceInRun(ctx context.Context, saved []string, device, reason string) (bool, error) {
	if done, err := s.leaveLiveRun(ctx, device); done {
		return false, err
	}
	if engine, _ := s.motion.life.Current(); engine == nil || !motionRunLive(engine.Observation()) {
		if len(saved) > 1 && saved[0] != device {
			// Between runs, a mode simply starts its next one without it.
			return false, s.retireIdleEngine(ctx, reason)
		}
	}
	if s.modes != nil {
		s.modes.Stop(reason)
	}
	return true, s.stopAndClearMotionEngine(ctx, reason)
}

// leaveLiveRun takes a companion out of the live run, and is done at once for
// a device that run does not drive.
func (s *Server) leaveLiveRun(ctx context.Context, device string) (bool, error) {
	stop, done := s.releaseFromLiveRun(device)
	if stop == nil {
		return done, nil
	}
	s.observations.notifyMotionChange()
	return done, stop(ctx)
}

// releaseFromLiveRun decides under the engine's admission and never waits for a
// device there: Emergency Stop needs the same admission, and the other devices
// are still moving.
func (s *Server) releaseFromLiveRun(device string) (func(context.Context) error, bool) {
	release := s.motion.life.Hold()
	defer release()
	engine, owner := s.motion.life.Current()
	if engine == nil || !motionRunLive(engine.Observation()) {
		return nil, false
	}
	if !engineOwnerPlays(owner, device) {
		return nil, true
	}
	return engine.LeaveLinkedRun(device)
}

// retireIdleEngine drops an engine that no run uses, so the next start is
// built for the saved devices. It never touches a live run.
func (s *Server) retireIdleEngine(ctx context.Context, reason string) error {
	release := s.motion.life.Hold()
	defer release()
	if engine, _ := s.motion.life.Current(); engine == nil || motionRunLive(engine.Observation()) {
		return nil
	}
	return s.stopAndClearMotionEngineLocked(ctx, reason)
}

// startablePlayback lists the devices a fresh start drives. The first
// included device is the run clock and has to be ready. Under "keep going on
// healthy devices" a companion that is not ready is left out, as it would be
// if it failed a moment later; otherwise every included device has to be ready.
func (s *Server) startablePlayback(settings config.Settings) []string {
	devices := settings.Device.PlaybackSet()
	if len(devices) < 2 || settings.Device.LinkedFailurePolicy != config.LinkedFailureContinueHealthy {
		return devices
	}
	ready := []string{devices[0]}
	for _, id := range devices[1:] {
		if s.playbackDeviceReady(settings, id) == nil {
			ready = append(ready, id)
		}
	}
	return ready
}

// waitingDevices lists devices included in playback that the live run does not
// drive: they join at the next start.
func (s *Server) waitingDevices(owner string, state motion.ActiveMotionState) []string {
	if !motionRunLive(state) {
		return nil
	}
	settings, _ := s.store.Snapshot()
	var waiting []string
	for _, id := range settings.Device.PlaybackSet() {
		left := state.LinkedSession != nil && slices.Contains(state.LinkedSession.LeftDevices, id)
		if left || !engineOwnerPlays(owner, id) {
			waiting = append(waiting, id)
		}
	}
	return waiting
}

// outsideLiveRun reports a device that motion would not reach now.
func (s *Server) outsideLiveRun(device string) bool {
	engine, owner := s.currentMotionEngineWithOwner()
	if engine == nil {
		return false
	}
	state := engine.Observation()
	if !state.Running {
		return false
	}
	away := state.LinkedSession != nil && slices.Contains(state.LinkedSession.AwayDevices, device)
	return away || departed(state, device) || !engineOwnerPlays(owner, device)
}

// applyLinkedFailurePolicy changes how a run treats a lost device. It is not a
// reason to stop one.
func (s *Server) applyLinkedFailurePolicy(device config.DeviceSettings) {
	if engine := s.currentMotionEngine(); engine != nil {
		engine.SetLinkedFailurePolicy(device.LinkedFailurePolicy == config.LinkedFailureContinueHealthy)
	}
}

// handyLinkChanged reports a change to how the primary Handy is reached.
// Credentials of a method it does not use do not matter to a run.
func handyLinkChanged(previous, next config.DeviceSettings) bool {
	switch {
	case previous.HSPDispatchOwner != next.HSPDispatchOwner:
		return true
	case previous.HSPDispatchOwner == config.DispatchOwnerIntiface:
		return previous.IntifaceServerAddress != next.IntifaceServerAddress
	case previous.HSPDispatchOwner == config.DispatchOwnerCloudREST:
		return cloudLinkChanged(previous, next)
	default:
		return false
	}
}

func cloudLinkChanged(previous, next config.DeviceSettings) bool {
	return previous.FirmwareAPIRequirement != next.FirmwareAPIRequirement ||
		previous.APIApplicationIDSource != next.APIApplicationIDSource ||
		previous.APIApplicationIDOverride != next.APIApplicationIDOverride ||
		previous.HandyConnectionKey != next.HandyConnectionKey
}

// applyDeviceSettingsTransition ends the part of each device that left
// playback or whose connection changed, applies the failure policy to a live
// run, and applies the other device settings. It reports whether motion stopped.
func (s *Server) applyDeviceSettingsTransition(ctx context.Context, previous, next config.Settings) (bool, error) {
	was, now := previous.Device, next.Device
	stopped, errs := s.applyHandyConnectionsTransition(ctx, previous, next)
	if was.LinkedFailurePolicy != now.LinkedFailurePolicy {
		s.applyLinkedFailurePolicy(now)
	}
	addressChanged := was.IntifaceServerAddress != now.IntifaceServerAddress
	reason := "transport_config_changed"
	if was.HSPDispatchOwner != now.HSPDispatchOwner || !slices.Equal(was.PlaybackSet(), now.PlaybackSet()) {
		reason = "dispatch_owner_changed"
	}
	changed := !slices.Equal(was.PlaybackSet(), now.PlaybackSet()) || handyLinkChanged(was, now) || cloudLinkChanged(was, now) || addressChanged ||
		was.HasDevice(config.DeviceOutputHandy) && !now.HasDevice(config.DeviceOutputHandy)
	for _, id := range was.PlaybackSet() {
		relinked := id == config.DeviceOutputHandy && handyLinkChanged(was, now) || id == config.DeviceVibrator && addressChanged
		if now.Plays(id) && !relinked {
			continue
		}
		ended, err := s.endDeviceInRun(ctx, was.PlaybackSet(), id, reason)
		stopped, errs = stopped || ended, errors.Join(errs, err)
	}
	if changed && !stopped {
		errs = errors.Join(errs, s.retireIdleEngine(ctx, reason))
	}
	errs = errors.Join(errs, s.releaseChangedHandyLink(ctx, previous, next, addressChanged),
		s.applyCoyoteSettingsTransition(previous, next), s.applyVibratorSettingsTransition(ctx, previous, next),
		s.applyAutoblowSettingsTransition(ctx, previous, next))
	return stopped, errs
}

// releaseChangedHandyLink closes what the previous Handy connection held. The
// Intiface session is shared by every device that reaches it: a new address
// ends it for all of them, while the Handy leaving Intiface releases only its
// own lease. Changing playback alone keeps the session.
func (s *Server) releaseChangedHandyLink(ctx context.Context, previous, next config.Settings, addressChanged bool) error {
	was, now := previous.Device, next.Device
	methodChanged := was.HSPDispatchOwner != now.HSPDispatchOwner
	var errs error
	switch {
	case addressChanged:
		s.closeIntiface()
	case methodChanged && was.HSPDispatchOwner == config.DispatchOwnerIntiface:
		errs = s.releaseIntifaceLease(ctx, config.DeviceOutputHandy)
	}
	if methodChanged && was.HSPDispatchOwner == config.DispatchOwnerNativeBluetooth {
		errs = s.nativeBluetooth.owner.Disconnect(ctx)
	}
	if was.HasDevice(config.DeviceOutputHandy) && !now.HasDevice(config.DeviceOutputHandy) {
		errs = errors.Join(errs, s.removeHandyConnection(ctx, previous))
	}
	return errs
}

var _ transport.LinkedRunControl = (*transport.FanOut)(nil)

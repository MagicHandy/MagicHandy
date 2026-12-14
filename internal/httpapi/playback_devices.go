package httpapi

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

var errNoPlaybackDevices = errors.New("include a device in playback before starting motion")

// deviceLabel names a playback device in linked-session errors and warnings.
func deviceLabel(device string) string {
	switch device {
	case config.DeviceOutputHandy:
		return "Handy"
	case config.DeviceOutputCoyote:
		return "Coyote"
	case config.DeviceVibrator:
		return "Vibrator"
	case config.DeviceAutoblow:
		return "Autoblow Ultra"
	case config.DeviceVacuGlide:
		return "VacuGlide"
	default:
		return device
	}
}

// motionOwnerKey names what an engine was built for: the playback set and,
// when the Handy plays, its dispatch owner. Any change replaces the engine.
func motionOwnerKey(device config.DeviceSettings) string {
	devices := device.PlaybackSet()
	key := strings.Join(devices, "+")
	if key == "" {
		key = config.DeviceOutputNone
	}
	if slices.Contains(devices, config.DeviceOutputHandy) {
		key += "/" + device.HSPDispatchOwner
	}
	return key
}

// engineOwnerKey extends motionOwnerKey with each playing device's
// connection binding, so a reconnected or reselected device always builds a
// new engine.
func (s *Server) engineOwnerKey(device config.DeviceSettings) string {
	owner := motionOwnerKey(device)
	if device.Plays(config.DeviceOutputCoyote) {
		owner += fmt.Sprintf("/coyote-%d", s.coyote.owner.SessionID())
	}
	if device.Plays(config.DeviceOutputHandy) && device.HSPDispatchOwner == config.DispatchOwnerBrowserBluetooth {
		owner += fmt.Sprintf("/ble-%d", s.bluetooth.bridge.SessionID())
	}
	if device.Plays(config.DeviceOutputHandy) && device.HSPDispatchOwner == config.DispatchOwnerNativeBluetooth {
		owner += fmt.Sprintf("/native-ble-%d", s.nativeBluetooth.owner.SessionID())
	}
	if device.Plays(config.DeviceVibrator) {
		// A missing vibrator must not replace the healthy participants on
		// the next edit. Only preserve an established linked run. A fresh
		// start still requires all requested outputs to be ready.
		keepRun := false
		if device.LinkedFailurePolicy == config.LinkedFailureContinueHealthy && len(device.PlaybackSet()) > 1 {
			if engine := s.currentMotionEngine(); engine != nil {
				state := engine.Snapshot()
				keepRun = state.Running && state.LinkedSession != nil && state.LinkedSession.ContinueHealthy
			}
		}
		owner += s.vibratorEngineSuffix(keepRun)
	}
	return owner + s.autoblowEngineSuffix(device) + s.namedHandyOwnerSuffix(device)
}

// engineOwnerPlays reports whether the engine built for owner drives device.
func engineOwnerPlays(owner, device string) bool {
	devices, _, _ := strings.Cut(owner, "/")
	return slices.Contains(strings.Split(devices, "+"), device)
}

// newSelectedMotionTransport builds what the playback set drives: one device
// directly, or several through one linked session whose first device is the
// run clock. Companions are prepared before the clock device, so a companion
// that is not ready fails before the Handy's transport is touched.
func (s *Server) newSelectedMotionTransport() (transport.Transport, error) {
	settings, _ := s.store.Snapshot()
	devices := settings.Device.PlaybackSet()
	if len(devices) == 0 {
		return nil, errNoPlaybackDevices
	}
	participants := make([]transport.LinkedParticipant, len(devices))
	for index := len(devices) - 1; index >= 0; index-- {
		owner, err := s.playbackDeviceTransport(settings, devices[index])
		if err != nil {
			return nil, err
		}
		label := deviceLabel(devices[index])
		if c, ok := settings.Device.HandyConnection(devices[index]); ok {
			label = c.Name
		}
		participants[index] = transport.LinkedParticipant{ID: devices[index], Label: label, Transport: owner}
	}
	if len(participants) == 1 {
		return participants[0].Transport, nil
	}
	return transport.NewLinkedSession(participants, settings.Device.LinkedFailurePolicy == config.LinkedFailureContinueHealthy), nil
}

func (s *Server) playbackDeviceTransport(settings config.Settings, device string) (transport.Transport, error) {
	if config.IsHandyConnectionID(device) {
		return s.namedHandyTransport(device)
	}
	switch device {
	case config.DeviceOutputHandy:
		return s.newHandyMotionTransport(settings)
	case config.DeviceOutputCoyote:
		return s.coyoteMotionTransport()
	case config.DeviceVibrator:
		return s.vibratorMotionTransport()
	case config.DeviceAutoblow, config.DeviceVacuGlide:
		return s.autoblowMotionTransport(device)
	default:
		return nil, fmt.Errorf("unknown playback device %q", device)
	}
}

// playbackReadiness observes the selected owners without constructing sessions.
func (s *Server) playbackReadiness() error {
	settings, _ := s.store.Snapshot()
	devices := settings.Device.PlaybackSet()
	if len(devices) == 0 {
		return errNoPlaybackDevices
	}
	for index := len(devices) - 1; index >= 0; index-- {
		if err := s.playbackDeviceReady(settings, devices[index]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) playbackDeviceReady(settings config.Settings, device string) error {
	switch device {
	case config.DeviceOutputHandy:
		if s.motion.transport != nil {
			return nil
		}
		if s.motion.simulated {
			return errors.New("motion simulator is unavailable")
		}
		return s.primaryHandyReady(settings)
	case config.DeviceOutputCoyote:
		return s.coyote.owner.MotionReady()
	case config.DeviceVibrator:
		v, err := s.currentVibrator()
		if err != nil {
			return err
		}
		return v.MotionReady()
	case config.DeviceAutoblow, config.DeviceVacuGlide:
		if (device == config.DeviceAutoblow && s.autoblow.ultra.Connected()) || (device == config.DeviceVacuGlide && s.autoblow.vacuglide.Connected()) {
			return nil
		}
		return errors.New("connect the selected Autoblow device before playback")
	default:
		_, _, _, err := s.namedHandyBinding(device)
		return err
	}
}

func (s *Server) primaryHandyReady(settings config.Settings) error {
	switch settings.Device.HSPDispatchOwner {
	case config.DispatchOwnerCloudREST:
		if _, err := transport.BuildCloudAuthMetadata(cloudPrerequisites(settings)); err != nil {
			return err
		}
		if s.cloud.baseURL != "" {
			if err := (transport.CloudEndpointConfig{BaseURL: s.cloud.baseURL}).Validate(); err != nil {
				return err
			}
		}
		if s.cloudControlReleased() {
			return errCloudControlReleased
		}
	case config.DispatchOwnerNativeBluetooth:
		if !s.nativeBluetooth.owner.Status().Connected {
			return errors.New("native Bluetooth is not connected")
		}
	case config.DispatchOwnerBrowserBluetooth:
		snapshot := s.bluetooth.bridge.Snapshot()
		if !snapshot.Ready {
			message := snapshot.Message
			if message == "" {
				message = "Bluetooth is not connected."
			}
			return fmt.Errorf("browser Bluetooth is not ready: %s", message)
		}
	case config.DispatchOwnerIntiface:
		_, err := s.readyIntifaceHandy()
		return err
	default:
		return errMotionUnavailable
	}
	return nil
}

// newSelectedStopTransport reaches every configured device, whether or not
// it plays, so Stop without an engine still silences a prepared device.
func (s *Server) newSelectedStopTransport() (transport.Transport, error) {
	settings, _ := s.store.Snapshot()
	var participants []transport.LinkedParticipant
	var buildErr error
	// An excluded Cloud placeholder with no key has never acquired a device.
	// It must not turn another device's confirmed Stop into a setup failure.
	primaryReachable := settings.Device.Plays(config.DeviceOutputHandy) || s.motion.transport != nil || settings.Device.HSPDispatchOwner != config.DispatchOwnerCloudREST || settings.Device.HandyConnectionKey != ""
	if settings.Device.HasDevice(config.DeviceOutputHandy) && primaryReachable {
		handy, err := s.newHandyStopTransport(settings)
		if err != nil {
			buildErr = errors.Join(buildErr, err)
		} else {
			participants = append(participants, transport.LinkedParticipant{ID: config.DeviceOutputHandy, Label: deviceLabel(config.DeviceOutputHandy), Transport: handy})
		}
	}
	for _, c := range settings.Device.HandyConnections {
		if owner, _ := s.handyEntry(c.ID).current(); owner != nil {
			participants = append(participants, transport.LinkedParticipant{ID: c.ID, Label: c.Name, Transport: owner})
		}
	}
	if settings.Device.HasDevice(config.DeviceOutputCoyote) {
		participants = append(participants, transport.LinkedParticipant{ID: config.DeviceOutputCoyote, Label: deviceLabel(config.DeviceOutputCoyote), Transport: s.coyote.owner})
	}
	if vibrator, err := s.currentVibrator(); err == nil && settings.Device.HasDevice(config.DeviceVibrator) {
		participants = append(participants, transport.LinkedParticipant{ID: config.DeviceVibrator, Label: deviceLabel(config.DeviceVibrator), Transport: vibrator})
	}
	if s.autoblow.ultra != nil && s.autoblow.ultra.Connected() {
		participants = append(participants, transport.LinkedParticipant{ID: config.DeviceAutoblow, Label: deviceLabel(config.DeviceAutoblow), Transport: s.autoblow.ultra})
	}
	if s.autoblow.vacuglide != nil && s.autoblow.vacuglide.Connected() {
		participants = append(participants, transport.LinkedParticipant{ID: config.DeviceVacuGlide, Label: deviceLabel(config.DeviceVacuGlide), Transport: s.autoblow.vacuglide})
	}
	switch len(participants) {
	case 0:
		return nil, buildErr
	case 1:
		return participants[0].Transport, buildErr
	default:
		return transport.NewLinkedSession(participants, false), buildErr
	}
}

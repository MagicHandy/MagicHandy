package httpapi

import (
	"errors"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// A muted companion may sit out a linked run. A sole vibrator needs a usable
// output before we admit a start, even when its transport is already bound.
func soloVibrator(device config.DeviceSettings) bool {
	devices := device.PlaybackSet()
	return len(devices) == 1 && devices[0] == config.DeviceVibrator
}

func vibratorBlock(v transport.IntifaceVibratorStatus) string {
	switch {
	case v.PlaybackState == "disconnected":
		return "not_connected"
	case v.PlaybackState == "stale":
		return "stale"
	case !v.Selected:
		return "not_selected"
	case v.CeilingPercent == 0:
		return "max_zero"
	case v.EffectiveCeilingPercent == 0:
		return "below_motor_step"
	case v.Suspended:
		return "stopped"
	case v.Testing:
		return "testing"
	case v.SilentReason == "level_zero":
		return "level_zero"
	}
	return ""
}

func (s *Server) soloVibratorBlock(device config.DeviceSettings) string {
	if !soloVibrator(device) {
		return ""
	}
	v, err := s.currentVibrator()
	if err != nil {
		return "not_connected"
	}
	return vibratorBlock(v.Status())
}

func vibratorBlockError(reason string) error {
	switch reason {
	case "not_connected":
		return errVibratorNotConnected
	case "not_selected":
		return errors.New("choose the vibrator in Devices before starting playback")
	case "stale":
		return errors.New("reconnect the vibrator and select it again")
	case "max_zero":
		return errors.New("the vibrator Max is zero")
	case "below_motor_step":
		return errors.New("the vibrator Max is below its smallest motor step")
	case "level_zero":
		return errors.New("the model level is zero; request a new vibration level in chat first")
	case "testing":
		return errors.New("wait for the vibrator test to finish")
	case "stopped":
		return errors.New("vibration is paused by Stop; choose Resume now in Devices before starting playback")
	}
	return nil
}

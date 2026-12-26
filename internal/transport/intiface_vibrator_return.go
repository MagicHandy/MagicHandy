package transport

import (
	"context"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

// A Bluetooth vibrator that drops its link often comes back by itself within
// seconds. The owner therefore remembers the chosen device while the Intiface
// session lasts and prepares it again when it reappears (ADR 0081).
//
// Outside a run that is only preparation: the device is stopped, silent and
// ready for the next start. During a run the owner keeps the run's clock and
// frames for vibratorReturnWindow, sends nothing, and reports PlaybackStateAway.
// The linked session decides whether the run goes on meanwhile. A device that
// returns in time rises from zero to the level the run has reached. Stop,
// Pause, a new choice or a release ends the wait, and a suspension that Stop
// left stays in force.
const (
	vibratorReturnWindow = time.Minute
	vibratorReturnRise   = 2 * time.Second
)

// vibratorAbsence remembers a chosen device that left the Intiface session.
type vibratorAbsence struct {
	known     bool
	index     uint32
	name      string
	suspended bool
	// waitUntil is when the current run gives up on it; zero when no run waits.
	waitUntil time.Time
}

func (v *IntifaceVibrator) deviceRemovedLocked(deviceIndex uint32) func() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.selection.selected || v.selection.deviceIndex != deviceIndex {
		return nil
	}
	absent := vibratorAbsence{known: true, index: deviceIndex, name: v.selection.deviceName, suspended: v.suspended}
	if v.stream.playing && v.testUntil.IsZero() && !v.stalled.Load() {
		absent.waitUntil = v.clock().Add(vibratorReturnWindow)
		v.invalidateOutputLocked()
		v.selection = vibratorSelection{}
		v.level = 0
		v.absent = absent
	} else {
		v.loseDeviceLocked()
		v.absent = absent
	}
	v.addEventLocked("device_removed", 0, nil)
	return nil
}

// loseDeviceLocked ends the binding to a device that left the session.
func (v *IntifaceVibrator) loseDeviceLocked() {
	v.removedEpoch = v.epoch
	v.lostEpoch = v.epoch
	v.invalidateLocked("stale")
	v.selection = vibratorSelection{}
	v.epoch++
}

// waitingLocked reports whether the current run still waits for its device.
func (v *IntifaceVibrator) waitingLocked() bool { return !v.absent.waitUntil.IsZero() }

// expireAbsenceLocked gives up on a device that stayed away too long. It is
// still remembered, so its later return prepares it for the next start.
func (v *IntifaceVibrator) expireAbsenceLocked(now time.Time) {
	if v.waitingLocked() && !now.Before(v.absent.waitUntil) {
		v.loseDeviceLocked()
		v.addEventLocked("device_return_expired", 0, nil)
	}
}

// followWhileAwayLocked keeps the run's frames bounded while nothing is sent.
func (v *IntifaceVibrator) followWhileAwayLocked(now time.Time) {
	v.expireAbsenceLocked(now)
	if !v.waitingLocked() {
		return
	}
	at := int64(v.stream.origin.StreamMillis(now)) - int64(v.config.OffsetMillis)
	v.stream.timeline.Prune(at - vibration.SpeedWindowMillis - vibratorPruneMillis)
}

// returnRiseLocked scales output after a device rejoined its run.
func (v *IntifaceVibrator) returnRiseLocked(now time.Time) float64 {
	if v.returnedAt.IsZero() {
		return 1
	}
	if elapsed := now.Sub(v.returnedAt); elapsed < vibratorReturnRise {
		return max(0, float64(elapsed)/float64(vibratorReturnRise))
	}
	v.returnedAt = time.Time{}
	return 1
}

func (v *IntifaceVibrator) deviceAddedLocked(device IntifaceDevice) func() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.absent.known || v.selection.selected || v.absent.index != device.DeviceIndex || v.absent.name != device.DeviceName {
		return nil
	}
	return func() {
		// The caller reads the socket that must answer the preparation.
		v.session.startWorker(func(ctx context.Context) { v.restoreDevice(ctx, device.DeviceIndex) })
	}
}

// restoreDevice claims and stops the returned device before it is ready, as a
// person's choice does. It never lifts a suspension, starts a run or crosses a
// Stop: only a run that is still waiting continues.
func (v *IntifaceVibrator) restoreDevice(ctx context.Context, deviceIndex uint32) {
	v.lifecycleMu.Lock()
	defer v.lifecycleMu.Unlock()
	if !v.expects(deviceIndex) {
		return
	}
	selection, err := v.prepareSelection(deviceIndex)
	if err != nil {
		return
	}
	stopCtx, cancel := context.WithTimeout(ctx, vibratorStopTimeout)
	err = v.session.requestOK(stopCtx, "StopDeviceCmd", map[string]any{"DeviceIndex": deviceIndex})
	cancel()
	v.session.mu.Lock()
	defer v.session.mu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.clock()
	v.expireAbsenceLocked(now)
	incarnation, present := v.session.incarnationLocked(deviceIndex)
	if err != nil || !present || incarnation != selection.incarnation || !v.absent.known || v.selection.selected {
		v.session.releaseClaimLocked(v, deviceIndex)
		return
	}
	absent, waiting := v.absent, v.waitingLocked()
	v.absent = vibratorAbsence{}
	v.selection = selection
	v.lastSent = time.Time{}
	v.watchedIndex.Store(deviceIndex)
	if waiting {
		v.returnedAt = now
		v.addEventLocked("device_returned", 0, nil)
		v.signalLocked()
		return
	}
	v.lostEpoch = 0
	v.epoch++
	v.control++
	v.suspended = absent.suspended
	v.stream.state = "idle"
	v.addEventLocked("device_ready", 0, nil)
}

func (v *IntifaceVibrator) expects(deviceIndex uint32) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.absent.known && v.absent.index == deviceIndex && !v.selection.selected
}

package transport

import (
	"context"
	"errors"
	"slices"
	"time"
)

var errStopUnconfirmed = errors.New("the device did not confirm Stop")

// LinkedSessionStatus distinguishes saved playback choices from participants
// retired during this run. It contains no device identifiers or raw errors.
type LinkedSessionStatus struct {
	Status          string   `json:"status"`
	ContinueHealthy bool     `json:"continue_healthy"`
	RetiredDevices  []string `json:"retired_devices"`
	// AwayDevices dropped their link and may still return to this run.
	AwayDevices []string `json:"away_devices"`
	// LeftDevices were taken out of this run by a person. That is no failure.
	LeftDevices []string `json:"left_devices"`
	// IdleDevices are selected participants that this scalar-only run does not
	// drive. The UI must not describe them as following the active device.
	IdleDevices []string `json:"idle_devices"`
}

// LinkedSessionStatusProvider exposes state only; it never polls or commands.
type LinkedSessionStatusProvider interface {
	LinkedSessionStatus() LinkedSessionStatus
}

// LinkedSessionStatus reports this run's latched failure/retirement state.
func (f *FanOut) LinkedSessionStatus() LinkedSessionStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	status := LinkedSessionStatus{Status: "ready", ContinueHealthy: f.continueHealthy, RetiredDevices: []string{}, AwayDevices: []string{}, LeftDevices: []string{}, IdleDevices: []string{}}
	for index, retired := range f.retired {
		id := f.participants[index].ID
		switch {
		case f.left[index]:
			status.LeftDevices = append(status.LeftDevices, id)
		case retired:
			status.RetiredDevices = append(status.RetiredDevices, id)
			status.Status = "degraded"
		case f.away[index]:
			status.AwayDevices = append(status.AwayDevices, id)
			status.Status = "degraded"
		case f.idleInRunLocked(index):
			status.IdleDevices = append(status.IdleDevices, id)
		}
	}
	if f.fault != nil {
		status.Status = "failed"
	}
	return status
}

// SetContinueHealthy applies a changed failure policy to this session.
func (f *FanOut) SetContinueHealthy(continueHealthy bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.continueHealthy = continueHealthy
}

// LeaveRun leaves one companion out of this session from now on. The returned
// function stops it.
func (f *FanOut) LeaveRun(id string) (func(context.Context) error, bool) {
	nothing := func(context.Context) error { return nil }
	f.mu.Lock()
	defer f.mu.Unlock()
	index := slices.IndexFunc(f.participants, func(p LinkedParticipant) bool { return p.ID == id })
	if index < 0 || f.left[index] {
		return nothing, true
	}
	if f.starting || f.fault != nil || index == f.clockLocked() || f.healthyOthersLocked(index) == 0 {
		return nil, false
	}
	stopped := f.retired[index]
	f.left[index], f.retired[index], f.away[index] = true, true, false
	f.warnings = ""
	if stopped {
		return nothing, true
	}
	participant := f.participants[index]
	return func(ctx context.Context) error {
		// The run is over for this device: like a fault Stop, this also zeroes
		// electrical output. A global Stop still reaches it, now or later.
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		result, err := participant.Transport.Stop(stopCtx, StopCommand{Reason: "left_run", Fault: true})
		if err == nil && !result.ConfirmsStop() {
			err = errStopUnconfirmed
		}
		return labelError(participant.Label, err)
	}, true
}

// clockLocked is the first participant this run still plays.
func (f *FanOut) clockLocked() int {
	for index, retired := range f.retired {
		if !retired && !f.idleInRunLocked(index) {
			return index
		}
	}
	return -1
}

// waitsFor reports whether the run goes on without a companion that may still
// return. Only the continue policy waits, and only beside a healthy device.
func (f *FanOut) waitsFor(index int, state string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.away[index] = state == PlaybackStateAway && f.continueHealthy && f.healthyOthersLocked(index) > 0
	return f.away[index]
}

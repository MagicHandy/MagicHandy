package motion

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// Starvation recovery (ADR 0077). An owner whose device pauses in place when
// its accepted points run out, and resumes from the same stream time when the
// next refill lands, does not need its run stopped for one late refill. The
// engine re-anchors its playback clock to the device's own playhead and keeps
// going. A starvation that does not clear, or that keeps recurring, still
// fail-stops exactly as before.
const (
	// starvationPersistLimit bounds one episode: the device must report a
	// healthy state again within this long of the engine first seeing it starve.
	starvationPersistLimit = 4 * time.Second
	// starvationWindow and maxStarvationEpisodes bound how often episodes may
	// recur before the connection is treated as unusable for this run.
	starvationWindow      = time.Minute
	maxStarvationEpisodes = 4
	// maxStarvationResyncMillis rejects a playhead that disagrees with the
	// engine clock by more than any real stall could explain.
	maxStarvationResyncMillis = int64(30_000)
	// maxRefillLatencyAllowanceMillis caps how much one slow command may add
	// to the interactive refill horizon.
	maxRefillLatencyAllowanceMillis = int64(1000)
)

// Fault kinds name why the engine ended a run on its own. They are stable
// identifiers for the UI and never carry device or transport text.
const (
	FaultStarved              = "starved"
	FaultDevicePaused         = "device_paused"
	FaultDeviceStopped        = "device_stopped"
	FaultDeviceUnavailable    = "device_unavailable"
	FaultVibratorDisconnected = "vibrator_disconnected"
	FaultDispatchFailed       = "dispatch_failed"
	FaultFrameRejected        = "frame_rejected"
	FaultStrokeWindow         = "stroke_window_failed"
	FaultOutputFailed         = "output_failed"
)

// Fault records the engine ending a run on its own.
type Fault struct {
	Kind      string `json:"kind"`
	At        string `json:"at"`
	RunMillis int64  `json:"run_ms"`
}

// playbackStateIsStarvation reports the device having run out of accepted
// points. Paused is deliberately excluded: the engine never pauses HSP, so a
// paused device was paused by someone else and must not be resumed by refills.
func playbackStateIsStarvation(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "starving", "starved", "hsp_starving", "hsp_state_starving", "hsp_paused_on_starving":
		return true
	default:
		return false
	}
}

// playbackFaultKind names an unhealthy playback state for the UI.
func playbackFaultKind(state string) string {
	switch state = strings.ToLower(strings.TrimSpace(state)); {
	case playbackStateIsStarvation(state):
		return FaultStarved
	case state == "paused" || state == "hsp_state_paused":
		return FaultDevicePaused
	case state == "stopped" || state == "not_initialized":
		return FaultDeviceStopped
	default:
		return FaultDeviceUnavailable
	}
}

// resumesThroughStarvationLocked reports whether this run may continue past a
// starvation report: an established interactive run on an owner that pauses on
// starvation. Clock-locked media keeps fail-stop, because a device that paused
// would otherwise trail its video for the rest of the run.
func (e *Engine) resumesThroughStarvationLocked() bool {
	return e.resumesAfterStarvation && !e.starting && e.plan.Target.Media == nil
}

// continueThroughStarvation keeps an interactive run alive while the device
// waits for its next refill. The first observation of an episode re-anchors the
// clock; an episode that outlasts starvationPersistLimit, or more than
// maxStarvationEpisodes episodes within starvationWindow, fail-stops.
func (e *Engine) continueThroughStarvation(ctx context.Context, runEpoch uint64, reason, state string) error {
	now := e.now()
	e.mu.Lock()
	if err := e.validateRunLocked(runEpoch); err != nil {
		e.mu.Unlock()
		return err
	}
	if !e.starvingSince.IsZero() {
		stalled := now.Sub(e.starvingSince)
		e.mu.Unlock()
		if stalled <= starvationPersistLimit {
			return nil
		}
		message := fmt.Sprintf("motion recovery stopped active stream after playback stayed %q for %s during %s",
			state, stalled.Round(time.Millisecond), reason)
		return e.stopForRecovery(ctx, runEpoch, "recovery_"+reason, FaultStarved, message)
	}
	e.starvingSince = now
	episodes := e.starvationEpisodes[:0]
	for _, at := range e.starvationEpisodes {
		if now.Sub(at) < starvationWindow {
			episodes = append(episodes, at)
		}
	}
	e.starvationEpisodes = append(episodes, now)
	count := len(e.starvationEpisodes)
	e.mu.Unlock()
	if count > maxStarvationEpisodes {
		message := fmt.Sprintf("motion recovery stopped active stream after %d starvation episodes within %s during %s",
			count, starvationWindow, reason)
		return e.stopForRecovery(ctx, runEpoch, "recovery_"+reason, FaultStarved, message)
	}
	return e.resyncPlaybackClock(ctx, runEpoch, count)
}

// endStarvationEpisode clears the open episode once the device reports a
// healthy state again. Recent episodes stay counted for the recurrence bound.
func (e *Engine) endStarvationEpisode(runEpoch uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.validateRunLocked(runEpoch) == nil {
		e.starvingSince = time.Time{}
	}
}

// resyncPlaybackClock re-anchors the engine clock to the device's playhead.
//
// The playhead P is sampled somewhere inside the read's round trip, so the
// anchor uses the moment the read was sent: the engine then estimates at or
// slightly ahead of the device, never behind it. Ahead only means the next
// refill comes a little early; behind would shrink the real buffer and invite
// the next stall. If the read fails the clock is left alone, which is the same
// safe direction, since a device that paused is behind the unadjusted clock.
func (e *Engine) resyncPlaybackClock(ctx context.Context, runEpoch uint64, episode int) error {
	reader, ok := e.transport.(transport.PlaybackClockReader)
	if !ok {
		e.traceStarvation(runEpoch, fmt.Sprintf("resync=unavailable;episode=%d", episode))
		return nil
	}
	e.commandMu.Lock()
	commandCtx, cleanup, err := e.contextForRun(ctx, runEpoch)
	if err != nil {
		e.commandMu.Unlock()
		return err
	}
	requestedAt := e.now()
	reading, result, readErr := reader.ReadPlaybackClock(commandCtx)
	cleanup()
	e.recordTransportResultWithAnnotation("starvation_clock_read", nil, transport.Command{Kind: transport.CommandKindHSPState},
		result, readErr, fmt.Sprintf("episode=%d", episode))
	if readErr != nil {
		e.commandMu.Unlock()
		if verr := e.validateRun(runEpoch); verr != nil {
			return verr
		}
		e.traceStarvation(runEpoch, fmt.Sprintf("resync=read_failed;episode=%d", episode))
		return nil
	}

	// Keep commandMu held until either the clock is re-anchored or recovery
	// fences the run, so no concurrent append can race a paused or implausible read.
	if state := strings.ToLower(strings.TrimSpace(reading.PlaybackState)); state != "" && playbackStateNeedsRecovery(state) && !playbackStateIsStarvation(state) {
		message := fmt.Sprintf("motion recovery stopped active stream after playback state %q during starvation clock read", reading.PlaybackState)
		return e.failFromCommandLock(ctx, runEpoch, "recovery_starvation_resync", playbackFaultKind(state), message)
	}
	if reading.StreamMillis < 0 {
		message := fmt.Sprintf("motion recovery stopped active stream after negative device playhead %d ms", reading.StreamMillis)
		return e.failFromCommandLock(ctx, runEpoch, "recovery_starvation_resync", FaultStarved, message)
	}

	e.mu.Lock()
	if err := e.validateRunLocked(runEpoch); err != nil {
		e.mu.Unlock()
		e.commandMu.Unlock()
		return err
	}
	anchor := requestedAt.Add(-time.Duration(reading.StreamMillis) * time.Millisecond)
	shift := anchor.Sub(e.startedAt).Milliseconds()
	if shift > maxStarvationResyncMillis || shift < -maxStarvationResyncMillis {
		e.mu.Unlock()
		message := fmt.Sprintf("motion recovery stopped active stream after the device clock disagreed by %d ms", shift)
		return e.failFromCommandLock(ctx, runEpoch, "recovery_starvation_resync", FaultStarved, message)
	}
	// Keep the run timer and session clock continuous: the stall is run time,
	// it just did not advance the stream.
	e.startedAt = anchor
	e.runMillisAccum += shift
	e.traceStateLocked("starvation_resynced", fmt.Sprintf("shift_ms=%d;device_ms=%d;state=%s;episode=%d",
		shift, reading.StreamMillis, reading.PlaybackState, episode))
	e.mu.Unlock()
	e.commandMu.Unlock()
	return nil
}

// failFromCommandLock fences recovery while holding commandMu, then releases
// commandMu before completing the safety stop.
func (e *Engine) failFromCommandLock(ctx context.Context, runEpoch uint64, reason, kind, message string) error {
	recovery, prepareErr := e.prepareRecovery(runEpoch, kind, message)
	e.commandMu.Unlock()
	if prepareErr != nil {
		return prepareErr
	}
	return e.finishRecovery(ctx, reason, message, recovery)
}

func (e *Engine) traceStarvation(runEpoch uint64, annotation string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.validateRunLocked(runEpoch) == nil {
		e.traceStateLocked("starvation_continued", annotation)
	}
}

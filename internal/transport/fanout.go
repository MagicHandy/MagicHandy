package transport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

type playbackAligner interface{ AlignPlaybackStart(time.Time) }

// AlignedPlayer starts a companion on another participant's clock: stream
// millisecond 0 is start, so it never renders against its own provisional
// anchor before a linked session aligns it.
type AlignedPlayer interface {
	PlayAligned(ctx context.Context, command PlayCommand, start time.Time) (CommandResult, error)
}

// boundedStarvationGraceOwner marks a companion transport that immediately
// silences output on "starving" and transitions to terminal "starved" after its
// own bounded grace period (companion.Coverage). FanOut lets that grace window
// elapse before latching so a slow refill on another linked participant does
// not permanently kill a healthy local companion that recovers within grace.
type boundedStarvationGraceOwner interface {
	HasBoundedStarvationGrace() bool
}

// LinkedParticipant is one device in a linked playback session. ID is the
// stable singleton or named-instance identifier; Label names it in
// errors and warnings.
type LinkedParticipant struct {
	ID        string
	Label     string
	Transport Transport
}

// FanOut is one linked playback session. The first participant is the run
// clock: companions start on its playback origin. Sampling honors all owners
// and each telemetry-capable slider prepares independently. A fault latches, so
// reconnecting cannot silently rejoin an existing run. One exception is bounded:
// under continueHealthy a companion that reports PlaybackStateAway keeps
// receiving the run's frames and may resume by itself (ADR 0081).
type FanOut struct {
	vibrationOnly     bool
	tempoOnly         bool
	participants      []LinkedParticipant
	mu                sync.Mutex
	playing           bool
	starting          bool
	playbackStartedAt time.Time
	fault             error
	continueHealthy   bool
	retired           []bool
	// left marks participants a person took out of the run; they are also
	// retired. away marks companions that may still return to it.
	left               []bool
	away               []bool
	warnings           string
	faultStopped       bool
	faultParticipant   string
	faultPlaybackState string
}

type fanOutWithStartup struct {
	*FanOut
	startup MotionStartupStateProvider
}

// NewFanOut creates a Handy + Coyote linked session with stop-all failure
// handling.
func NewFanOut(primary, companion Transport) Transport {
	return NewFanOutWithPolicy(primary, companion, false)
}

// NewFanOutWithPolicy creates a Handy + Coyote linked session that optionally
// retires a failed participant during playback.
func NewFanOutWithPolicy(primary, companion Transport, continueHealthy bool) Transport {
	return NewLinkedSession([]LinkedParticipant{
		{ID: "handy", Label: "Handy", Transport: primary},
		{ID: "coyote", Label: "Coyote", Transport: companion},
	}, continueHealthy)
}

// NewLinkedSession links participants in run-clock order. With
// continueHealthy, an established run retires a failed participant while any
// other stays healthy, and a companion that cannot start is left out. The run
// clock must always start, and a retired participant cannot hot-join.
func NewLinkedSession(participants []LinkedParticipant, continueHealthy bool) Transport {
	fanOut := &FanOut{
		participants:    append([]LinkedParticipant(nil), participants...),
		continueHealthy: continueHealthy,
		retired:         make([]bool, len(participants)),
		left:            make([]bool, len(participants)),
		away:            make([]bool, len(participants)),
	}
	if len(participants) > 0 {
		if startup, ok := participants[0].Transport.(MotionStartupStateProvider); ok {
			return &fanOutWithStartup{FanOut: fanOut, startup: startup}
		}
	}
	return fanOut
}

// MotionStartupParticipants lets the shared engine position each physical
// slider from its own telemetry. A primary's lead-in is never broadcast to
// another slider that may be resting at a different position.
func (f *FanOut) MotionStartupParticipants() []LinkedParticipant {
	f.mu.Lock()
	defer f.mu.Unlock()
	result := make([]LinkedParticipant, 0, len(f.participants))
	for i, p := range f.participants {
		if !f.retired[i] {
			result = append(result, p)
		}
	}
	return result
}

func (f *fanOutWithStartup) ReadMotionStartupState(ctx context.Context) (MotionStartupState, MotionStartupStateResults, error) {
	state, results, err := f.startup.ReadMotionStartupState(ctx)
	if err != nil {
		f.latch(f.participants[0].Label, err)
	}
	return state, results, err
}

// Stop always reaches every participant, even if one fails or was retired.
// Fault stops zero electrical outputs; an ordinary Pause retains strength.
func (f *FanOut) Stop(ctx context.Context, command StopCommand) (CommandResult, error) {
	f.mu.Lock()
	command.Fault = command.Fault || f.fault != nil && !f.faultStopped
	f.playing = false
	f.vibrationOnly = false
	f.tempoOnly = false
	f.playbackStartedAt = time.Time{}
	for index, away := range f.away {
		if away {
			// Stop and Pause end the wait: the companion joins the next run.
			f.away[index], f.retired[index] = false, true
		}
	}
	f.mu.Unlock()
	results := make([]CommandResult, len(f.participants))
	errs := make([]error, len(f.participants))
	var wait sync.WaitGroup
	for index := 1; index < len(f.participants); index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			results[index], errs[index] = f.participants[index].Transport.Stop(ctx, command)
		}(index)
	}
	if len(f.participants) > 0 {
		results[0], errs[0] = f.participants[0].Transport.Stop(ctx, command)
	}
	wait.Wait()
	labeled := make([]error, len(errs))
	for index, err := range errs {
		labeled[index] = labelError(f.participants[index].Label, err)
	}
	err := errors.Join(labeled...)
	var result CommandResult
	if len(results) > 0 {
		result = results[0]
	}
	for _, participant := range results {
		if !participant.ConfirmsStop() {
			result.OK = false
			break
		}
	}
	if err != nil {
		f.latch("linked Stop", err)
		result.OK = false
		result.Error = err.Error()
	}
	if err == nil && result.ConfirmsStop() && command.Fault {
		f.mu.Lock()
		f.faultStopped = true
		f.mu.Unlock()
	}
	return result, err
}

// SetStrokeWindow applies the shared stroke window to each active participant.
func (f *FanOut) SetStrokeWindow(ctx context.Context, command StrokeWindowCommand) (CommandResult, error) {
	return f.dispatchSelected(ctx, scalarAll, CommandKindStrokeWindow, func(t Transport) (CommandResult, error) { return t.SetStrokeWindow(ctx, command) })
}

// AppendPoints sends the shared engine's points to each active participant.
func (f *FanOut) AppendPoints(ctx context.Context, command AppendPointsCommand) (CommandResult, error) {
	if len(command.Points) > 0 {
		f.mu.Lock()
		f.vibrationOnly = command.VibrationOnly
		f.tempoOnly = command.TempoOnly
		f.mu.Unlock()
	}
	only := scalarAll
	switch {
	case len(command.Points) > 0:
	case command.Tempo != nil || command.Air != nil:
		only = scalarTempo
	case command.Vibration != nil:
		only = scalarVibration
	}
	return f.dispatchSelected(ctx, only, CommandKindPointsAdd, func(t Transport) (CommandResult, error) { return t.AppendPoints(ctx, command) })
}

// A frame with no points updates one scalar channel's owners only.
type scalarSelection int

const (
	scalarAll scalarSelection = iota
	scalarVibration
	scalarTempo
)

func (f *FanOut) playsScalar(index int, only scalarSelection) bool {
	switch only {
	case scalarVibration:
		return f.participants[index].ID == "vibrator"
	case scalarTempo:
		output, ok := f.participants[index].Transport.(TempoOutput)
		return ok && output.TakesTempo()
	default:
		return true
	}
}

// idleInRunLocked reports a participant a vibration- or tempo-only run leaves
// idle.
func (f *FanOut) idleInRunLocked(index int) bool {
	return (f.vibrationOnly && !f.playsScalar(index, scalarVibration)) || (f.tempoOnly && !f.playsScalar(index, scalarTempo))
}

// TakesTempo reports whether any active participant plays tempo.
func (f *FanOut) TakesTempo() bool { return f.takesScalar(scalarTempo) }

// TakesVibration reports whether any active participant plays vibration.
func (f *FanOut) TakesVibration() bool { return f.takesScalar(scalarVibration) }

func (f *FanOut) takesScalar(only scalarSelection) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for index := range f.participants {
		if !f.retired[index] && f.playsScalar(index, only) {
			return true
		}
	}
	return false
}

// departed reports a participant that no longer takes part in the run.
func (f *FanOut) departed(index int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.retired[index]
}

// Independent device I/O shares the same frame and runs concurrently, so each
// extra Cloud device does not add another round trip to every append. All writes
// finish before rollback/return; no detached command can outlive this operation.
func (f *FanOut) dispatchSelected(ctx context.Context, only scalarSelection, kind CommandKind, send func(Transport) (CommandResult, error)) (CommandResult, error) {
	started := time.Now()
	f.mu.Lock()
	fault, retired := f.fault, f.recipientsLocked(only)
	f.mu.Unlock()
	if fault != nil {
		return CommandResult{}, fault
	}
	if err := f.selectOutputs(retired, only); err != nil {
		return CommandResult{}, err
	}
	results := make([]CommandResult, len(f.participants))
	errs := make([]error, len(f.participants))
	var wait sync.WaitGroup
	for index, p := range f.participants {
		if retired[index] {
			continue
		}
		wait.Add(1)
		go func(index int, owner Transport) { defer wait.Done(); results[index], errs[index] = send(owner) }(index, p.Transport)
	}
	wait.Wait()
	var result CommandResult
	var latency int64
	allConfirmed := true
	delivered := 0
	for index, p := range f.participants {
		if retired[index] || f.departed(index) {
			// Taken out while this command was on its way, its own Stop may have
			// interrupted it. The run no longer depends on that answer.
			continue
		}
		if err := errs[index]; err != nil {
			if errors.Is(err, ErrAirRejected) || errors.Is(err, errAutoblowSuperseded) {
				// Permission limits and Stop superseding a queued write leave
				// the participant available for a later run.
				return results[index], err
			}
			if only != scalarAll && ctx.Err() != nil {
				return results[index], ctx.Err()
			}
			if f.goesOnWithout(ctx, index, err) {
				continue
			}
			return results[index], f.failedCommand(ctx, p.Label, err)
		}
		delivered++
		latency = max(latency, results[index].LatencyMillis)
		allConfirmed = results[index].Confirms(kind) && allConfirmed
		if !result.OK {
			result = results[index]
		}
	}
	// A scalar-only edit can race participant removal before Diagnostics
	// retires the recipient. Keep the healthy primary live, but do not
	// report delivery when no scalar recipient accepted the frame.
	if delivered == 0 && only != scalarAll {
		return CommandResult{}, scalarUnavailableError(only)
	}
	result.LatencyMillis = max(result.LatencyMillis, latency, time.Since(started).Milliseconds())
	result.OK = result.OK && allConfirmed
	return result, nil
}

func scalarUnavailableError(only scalarSelection) error {
	if only == scalarTempo {
		return ErrTempoUnavailable
	}
	return ErrVibrationUnavailable
}

func (f *FanOut) selectOutputs(inactive []bool, only scalarSelection) error {
	if only == scalarAll {
		return nil
	}
	active := false
	for index := range f.participants {
		inactive[index] = inactive[index] || !f.playsScalar(index, only)
		active = active || !inactive[index]
	}
	if active {
		return nil
	}
	return scalarUnavailableError(only)
}

// Play establishes one clock, then starts the companions concurrently at its
// current position. All starts drain before failure rollback or return.
func (f *FanOut) Play(ctx context.Context, command PlayCommand) (CommandResult, error) {
	started := time.Now()
	f.mu.Lock()
	f.vibrationOnly = command.VibrationOnly
	f.tempoOnly = command.TempoOnly
	f.starting = true
	fault, retired := f.fault, f.inactiveSnapshotLocked()
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.starting = false
		f.mu.Unlock()
	}()
	if fault != nil {
		return CommandResult{}, fault
	}
	clock := -1
	var result CommandResult
	for index, p := range f.participants {
		if retired[index] {
			continue
		}
		next, err := p.Transport.Play(ctx, command)
		if err != nil {
			if f.retire(ctx, index, err) {
				retired[index] = true
				continue
			}
			return next, f.failedCommand(ctx, p.Label, err)
		}
		clock, result = index, next
		break
	}
	if clock < 0 {
		return CommandResult{}, errors.New("no linked device can start")
	}
	var origin time.Time
	if provider, ok := f.participants[clock].Transport.(PlaybackStartTimeProvider); ok {
		origin = provider.PlaybackStartTime()
	}
	errs := make([]error, len(f.participants))
	var wait sync.WaitGroup
	for index, p := range f.participants {
		if index == clock || retired[index] {
			continue
		}
		wait.Add(1)
		go func(index int, owner Transport) {
			defer wait.Done()
			_, errs[index] = playCompanion(ctx, owner, command, origin)
		}(index, p.Transport)
	}
	wait.Wait()
	for index, err := range errs {
		if err != nil && !f.leaveOut(ctx, index, err) {
			return result, f.failedCommand(ctx, f.participants[index].Label, err)
		}
	}
	f.mu.Lock()
	f.playing = true
	f.playbackStartedAt = origin
	f.mu.Unlock()
	result.LatencyMillis = max(result.LatencyMillis, time.Since(started).Milliseconds())
	return result, nil
}

func playCompanion(ctx context.Context, companion Transport, command PlayCommand, start time.Time) (CommandResult, error) {
	if aligned, ok := companion.(AlignedPlayer); ok && !start.IsZero() {
		return aligned.PlayAligned(ctx, command, start)
	}
	result, err := companion.Play(ctx, command)
	if err == nil && !start.IsZero() {
		if aligner, ok := companion.(playbackAligner); ok {
			aligner.AlignPlaybackStart(start)
		}
	}
	return result, err
}

// goesOnWithout decides whether the session continues after one participant's
// command failed: it may still return, or it is retired or left out.
func (f *FanOut) goesOnWithout(ctx context.Context, index int, cause error) bool {
	return f.waitsFor(index, f.participants[index].Transport.Diagnostics().PlaybackState) ||
		f.retire(ctx, index, cause) || f.leaveOut(ctx, index, cause)
}

// retire only applies to an established run with the explicit continue
// policy, and only while another participant stays healthy.
func (f *FanOut) retire(ctx context.Context, index int, cause error) bool {
	return f.retireWhen(ctx, index, cause, false)
}

// leaveOut retires a companion that fails while the run starts or resumes,
// under the same policy: a companion lost while paused must not keep the rest
// from resuming. The run clock has to start.
func (f *FanOut) leaveOut(ctx context.Context, index int, cause error) bool {
	return f.retireWhen(ctx, index, cause, true)
}

func (f *FanOut) retireWhen(ctx context.Context, index int, cause error, starting bool) bool {
	f.mu.Lock()
	allowed := f.playing || starting && index != f.clockLocked()
	if !allowed || !f.continueHealthy || f.healthyOthersLocked(index) == 0 {
		f.mu.Unlock()
		return false
	}
	already := f.retired[index]
	f.retired[index], f.away[index] = true, false
	label := f.participants[index].Label
	f.warnings = label + " failed; continuing on the other devices. Reconnect and start again to rejoin."
	f.mu.Unlock()
	if already {
		return true
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	result, err := f.participants[index].Transport.Stop(stopCtx, StopCommand{Reason: "linked_participant_failed", Fault: true})
	if err != nil || !result.ConfirmsStop() {
		f.mu.Lock()
		f.warnings += " Stop could not be confirmed."
		f.mu.Unlock()
	}
	_ = cause // Never expose raw transport errors in diagnostic summaries.
	return true
}

func (f *FanOut) healthyOthersLocked(index int) int {
	count := 0
	for other, retired := range f.retired {
		if other != index && !retired && !f.away[other] && !f.idleInRunLocked(other) {
			count++
		}
	}
	return count
}

// Stop every participant as soon as a command fails; the engine then
// records/reconciles its own stopped state through its normal recovery path.
func (f *FanOut) failedCommand(ctx context.Context, participant string, cause error) error {
	f.latch(participant, cause)
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, stopErr := f.Stop(stopCtx, StopCommand{Reason: "linked_participant_failed", Fault: true})
	return errors.Join(labelError(participant, cause), stopErr)
}

func labelError(participant string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", participant, err)
}

func (f *FanOut) latch(participant string, err error) {
	f.latchWithState(participant, "stale", err)
}

func (f *FanOut) latchWithState(participant, playbackState string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fault == nil {
		f.fault = labelError(participant, err)
		f.faultParticipant = participant
		f.faultPlaybackState = playbackState
	}
}

// Diagnostics is sampled by the engine's existing health loop. It has no
// independent dispatch goroutine and cannot resume a failed session.
func (f *FanOut) Diagnostics() TransportDiagnostics {
	states := make([]TransportDiagnostics, len(f.participants))
	stopping := false
	var latency int64
	for index, participant := range f.participants {
		states[index] = participant.Transport.Diagnostics()
		latency = max(latency, states[index].LastLatencyMillis)
	}
	f.mu.Lock()
	playing, fault, retired := f.playing, f.fault, f.inactiveSnapshotLocked()
	f.mu.Unlock()
	for index, state := range states {
		stopping = stopping || !retired[index] && state.PlaybackState == "stopping"
	}
	if fault == nil && playing && !stopping {
		for index, state := range states {
			if retired[index] || f.waitsFor(index, state.PlaybackState) {
				continue
			}
			if !state.Connected || linkedParticipantPlaybackUnhealthy(f.participants[index].Transport, state.PlaybackState) {
				cause := fmt.Errorf("playback lost (%s); linked session stopped", state.PlaybackState)
				if state.VibratorDisconnected {
					cause = ErrVibratorDisconnected
				}
				if !f.retire(context.Background(), index, cause) {
					faultState := "stale"
					if state.Connected && linkedPlaybackStarvation(state.PlaybackState) {
						faultState = "starved"
					}
					f.latchWithState(f.participants[index].Label, faultState, cause)
				}
			}
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.diagnosticSummaryLocked(states, latency)
}

func (f *FanOut) diagnosticSummaryLocked(states []TransportDiagnostics, latency int64) TransportDiagnostics {
	if len(states) == 0 {
		return TransportDiagnostics{}
	}
	// Report the clock participant, or the first one still playing.
	reported := -1
	connected := true
	for index, state := range states {
		if f.retired[index] || f.away[index] || f.idleInRunLocked(index) {
			continue
		}
		if reported < 0 {
			reported = index
		}
		connected = connected && state.Connected
	}
	result := states[0]
	if reported >= 0 {
		result = states[reported]
		// When a grace-eligible companion (such as IntifaceVibrator during a
		// vibration-only run or after another participant retires under
		// continue_healthy) is inside its bounded silent starving window, keep
		// the linked summary playing so the engine does not prematurely
		// fail-stop before the companion transitions to terminal "starved".
		if f.fault == nil && f.playing && strings.EqualFold(strings.TrimSpace(result.PlaybackState), "starving") {
			if grace, ok := f.participants[reported].Transport.(boundedStarvationGraceOwner); ok && grace.HasBoundedStarvationGrace() {
				result.PlaybackState = "playing"
			}
		}
	}
	result.LastLatencyMillis = latency
	result.Connected = connected
	if f.fault != nil {
		result.VibratorDisconnected = errors.Is(f.fault, ErrVibratorDisconnected)
		if result.VibratorDisconnected {
			result.PlaybackState = "stale"
			result.LastError = "Vibrator disconnected from Intiface; linked session stopped."
		} else if f.faultPlaybackState == "starved" {
			result.PlaybackState = "starved"
			result.LastError = f.faultParticipant + " ran out of motion data; linked session stopped. Start a new session."
		} else {
			result.PlaybackState = "stale"
			result.LastError = f.faultParticipant + " failed; linked session stopped. Start a new session."
		}
	} else if index := slices.Index(f.away, true); index >= 0 {
		result.LastError = f.participants[index].Label + " disconnected; continuing on the other devices. It resumes by itself if it returns within a minute."
	} else if f.warnings != "" {
		result.LastError = f.warnings
	}
	return result
}

func linkedParticipantPlaybackUnhealthy(owner Transport, state string) bool {
	normalized := strings.ToLower(strings.TrimSpace(state))
	if normalized == "starving" {
		if grace, ok := owner.(boundedStarvationGraceOwner); ok && grace.HasBoundedStarvationGrace() {
			return false
		}
	}
	return linkedPlaybackUnhealthy(normalized)
}

func linkedPlaybackStarvation(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "starved", "starving", "hsp_paused_on_starving", "hsp_starving", "hsp_state_starving":
		return true
	default:
		return false
	}
}

func linkedPlaybackUnhealthy(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "idle", "disconnected", "not_initialized", "stopped", "paused", "starved", "starving", "rejected", "stale", "hsp_paused_on_starving", "hsp_starving", "hsp_state_paused", "hsp_state_starving":
		return true
	default:
		return false
	}
}

// MotionTimingCapabilities takes the strictest value of each limit.
func (f *FanOut) MotionTimingCapabilities() MotionTimingCapabilities {
	var result MotionTimingCapabilities
	for _, participant := range f.participants {
		timing := timingOf(participant.Transport)
		result.MinimumPointInterval = max(result.MinimumPointInterval, timing.MinimumPointInterval)
		result.MinimumBufferedLead = max(result.MinimumBufferedLead, timing.MinimumBufferedLead)
		result.RefillArrivalMargin = max(result.RefillArrivalMargin, timing.RefillArrivalMargin)
		result.MinimumMediaBufferedLead = max(result.MinimumMediaBufferedLead, timing.MinimumMediaBufferedLead)
	}
	return result
}

// MotionSamplingCapabilities honors every participant's encoding limits.
func (f *FanOut) MotionSamplingCapabilities() MotionSamplingCapabilities {
	var result MotionSamplingCapabilities
	// The physical acceptance covers one Original Handy on Cloud. Preserve
	// existing shared-stream fitting for multi-device sessions.
	result.PreferSparseGeneratedMotion = len(f.participants) == 1
	for _, p := range f.participants {
		if provider, ok := p.Transport.(MotionSamplingCapabilitiesProvider); ok {
			c := provider.MotionSamplingCapabilities()
			result.PreferSparseGeneratedMotion = result.PreferSparseGeneratedMotion && c.PreferSparseGeneratedMotion
			result.PositionResolutionPercent = max(result.PositionResolutionPercent, c.PositionResolutionPercent)
			result.ResolutionAfterStrokeWindow = result.ResolutionAfterStrokeWindow || c.ResolutionAfterStrokeWindow
			if c.MaximumPointsPerAppend > 0 && (result.MaximumPointsPerAppend == 0 || c.MaximumPointsPerAppend < result.MaximumPointsPerAppend) {
				result.MaximumPointsPerAppend = c.MaximumPointsPerAppend
			}
			result.PreferredPointInterval = max(result.PreferredPointInterval, c.PreferredPointInterval)
		} else {
			result.PreferSparseGeneratedMotion = false
		}
	}
	return result
}

// PlaybackStartTime is the clock chosen by the last successful Play. When a
// failed clock is retired, a later resume must report the surviving clock to
// the engine as well as to its companions.
func (f *FanOut) PlaybackStartTime() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.playbackStartedAt
}

func timingOf(owner Transport) MotionTimingCapabilities {
	if provider, ok := owner.(MotionTimingCapabilitiesProvider); ok {
		return provider.MotionTimingCapabilities()
	}
	return MotionTimingCapabilities{}
}

// recipientsLocked marks who does not take a frame. An absent companion takes
// the run's frames, so it can resume in step, but nobody would feel an edit
// meant for one scalar channel alone.
func (f *FanOut) recipientsLocked(only scalarSelection) []bool {
	skip := f.inactiveSnapshotLocked()
	for index, away := range f.away {
		skip[index] = skip[index] || away && only != scalarAll
	}
	return skip
}

// Only dispatch/health snapshots exclude idle outputs; retired remains a fault
// latch and global Stop still visits every configured participant.
func (f *FanOut) inactiveSnapshotLocked() []bool {
	result := append([]bool(nil), f.retired...)
	for index := range f.participants {
		result[index] = result[index] || f.idleInRunLocked(index)
	}
	return result
}

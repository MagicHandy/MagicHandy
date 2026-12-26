package transport

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/companion"
)

// vibratorSend is one composed level command.
type vibratorSend struct {
	deviceIndex uint32
	generation  uint64
	epoch       uint64
	serial      uint64
	run         uint64
	steps       []int
	fields      map[string]any
}

// MotionTransport admits a new engine bound to the current selection. A
// reselected or reconnected vibrator ends the old binding, so an old engine
// cannot append, play or stop the new device.
func (v *IntifaceVibrator) MotionTransport() (Transport, error) {
	v.session.mu.Lock()
	connected := v.session.connected
	v.session.mu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.motionReadyLocked(connected); err != nil {
		return nil, err
	}
	return &vibratorRun{owner: v, epoch: v.epoch}, nil
}

// MotionReady checks vibrator selection without binding a run.
func (v *IntifaceVibrator) MotionReady() error {
	v.session.mu.Lock()
	connected := v.session.connected
	v.session.mu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.motionReadyLocked(connected)
}

func (v *IntifaceVibrator) motionReadyLocked(connected bool) error {
	if !connected {
		return errors.New("Intiface connection is stale")
	}
	if !v.selection.selected {
		return errVibratorNotSelected
	}
	return nil
}

// AppendPoints stores the stream's neutral points. The owner only samples
// them; it never reshapes the frame.
func (v *IntifaceVibrator) AppendPoints(ctx context.Context, command AppendPointsCommand) (CommandResult, error) {
	return v.appendPoints(ctx, command, 0)
}
func (v *IntifaceVibrator) appendPoints(ctx context.Context, command AppendPointsCommand, epoch uint64) (CommandResult, error) {
	recorded := Command{Kind: CommandKindPointsAdd, PointsAdd: &command}
	if err := ctx.Err(); err != nil {
		return v.record(recorded, err)
	}
	points := make([]companion.Point, 0, len(command.Points))
	for _, point := range command.Points {
		points = append(points, companion.Point{TimeMillis: point.TimeMillis, Position: point.PositionPercent})
	}
	envelope, err := vibrationFrameTimeline(command.Vibration)
	if err != nil {
		return v.record(recorded, err)
	}
	if command.Vibration != nil {
		v.session.writeMu.Lock()
		defer v.session.writeMu.Unlock()
	}
	v.mu.Lock()
	if epoch != 0 && v.epoch != epoch {
		err := v.bindingErrorLocked(epoch)
		v.mu.Unlock()
		return CommandResult{}, err
	}
	if len(command.Points) == 0 && v.waitingLocked() {
		// The run's frames are kept for a device that may return, but an edit
		// for this device alone must not be reported as felt.
		v.mu.Unlock()
		return v.record(recorded, ErrVibratorDisconnected)
	}
	newStream := command.StreamID != v.stream.id
	if !newStream && command.Vibration != nil && command.Vibration.Revision < v.stream.vibrationRevision {
		v.mu.Unlock()
		return v.record(recorded, errPacerSuperseded)
	}
	next := v.stream.timeline
	if newStream {
		if len(command.Points) == 0 {
			v.mu.Unlock()
			return v.record(recorded, errVibratorStale)
		}
		next = companion.Timeline{}
	}
	if len(points) > 0 {
		err = next.Append(points)
	}
	if err == nil {
		if newStream {
			v.stream.vibration = companion.Timeline{}
			v.stream.vibrationRevision = 0
			v.stream.independent = false
			v.stream.followRange = false
			v.stream.id = command.StreamID
		}
		v.stream.timeline = next
		if command.SpeedPercent > 0 || newStream {
			v.stream.speedPercent = command.SpeedPercent
		}
		v.applyVibrationFrameLocked(command.Vibration, envelope)
		v.refreshStarvingCoverageLocked()
	}
	v.mu.Unlock()
	return v.record(recorded, err)
}

// observeCoverageLocked enforces the bounded vibratorStarveAfter deadline
// before accepting restored coverage so a late refill arriving after grace
// expired (between 100 ms pacer ticks) cannot resurrect a starved stream.
func (v *IntifaceVibrator) observeCoverageLocked(now time.Time, covered bool) string {
	previous := v.stream.state
	if v.stream.coverage.Expired(now) {
		v.stream.state = companion.StateStarved
	} else {
		v.stream.state = v.stream.coverage.Observe(now, covered)
	}
	if v.stream.state != previous {
		v.addEventLocked("coverage", 0, nil)
	}
	if v.stream.state == companion.StateStarved {
		v.stream.playing = false
		v.playingFlag.Store(false)
	}
	return v.stream.state
}

// refreshStarvingCoverageLocked restores StateCovered synchronously when fresh
// points cover the current playhead inside the bounded grace window, or locks
// in terminal StateStarved if the grace deadline already elapsed before the
// next pacer tick.
func (v *IntifaceVibrator) refreshStarvingCoverageLocked() {
	if !v.stream.playing || v.stream.state != companion.StateStarving {
		return
	}
	now := v.clock()
	if v.stream.coverage.Expired(now) {
		v.observeCoverageLocked(now, false)
		v.signalLocked()
		return
	}
	at := v.stream.origin.StreamMillis(now) - float64(v.config.OffsetMillis)
	covered := v.stream.renderer.Covered(&v.stream.timeline, at)
	if v.stream.independent && !v.config.FollowOnly {
		covered = v.stream.renderer.EnvelopeCovered(&v.stream.vibration, at)
	}
	if !covered {
		return
	}
	v.observeCoverageLocked(now, true)
	v.signalLocked()
}

// Play starts the stream on its own clock: stream millisecond 0 lands after
// a short pre-roll.
func (v *IntifaceVibrator) Play(ctx context.Context, command PlayCommand) (CommandResult, error) {
	return v.play(ctx, command, time.Time{})
}

// PlayAligned starts the stream on a linked session's clock, so no level is
// rendered against a provisional anchor first.
func (v *IntifaceVibrator) PlayAligned(ctx context.Context, command PlayCommand, start time.Time) (CommandResult, error) {
	return v.play(ctx, command, start)
}

func (v *IntifaceVibrator) play(ctx context.Context, command PlayCommand, start time.Time) (CommandResult, error) {
	return v.playBound(ctx, command, start, 0)
}
func (v *IntifaceVibrator) playBound(ctx context.Context, command PlayCommand, start time.Time, epoch uint64) (CommandResult, error) {
	v.lifecycleMu.Lock()
	defer v.lifecycleMu.Unlock()
	recorded := Command{Kind: CommandKindPointsPlay, PointsPlay: &command}
	if err := ctx.Err(); err != nil {
		return v.record(recorded, err)
	}
	v.session.mu.Lock()
	connected := v.session.connected
	v.session.mu.Unlock()
	v.mu.Lock()
	if epoch != 0 && v.epoch != epoch {
		err := v.bindingErrorLocked(epoch)
		v.mu.Unlock()
		return CommandResult{}, err
	}
	var err error
	switch {
	case !connected:
		err = errors.New("Intiface connection is stale")
	case !v.selection.selected:
		err = errVibratorNotSelected
	case command.StreamID != v.stream.id:
		err = fmt.Errorf("the vibrator stream %q has no points", command.StreamID)
	}
	if err == nil {
		if start.IsZero() {
			v.stream.origin.Start(v.clock(), command.StartTimeMillis, vibratorPreroll)
		} else {
			v.stream.origin.StartAt(start)
		}
		v.invalidateOutputLocked()
		v.runGeneration++
		v.stream.playing = true
		v.stream.coverage.Reset()
		v.stream.renderer.Restart(float64(command.StartTimeMillis))
		v.stream.state = companion.StateCovered
		v.testUntil = time.Time{}
		v.testDeadline.Store(0)
		v.stats.lastError = ""
		v.playingFlag.Store(true)
		v.stalled.Store(false)
		v.lastPace.Store(v.clock().UnixNano())
		v.addEventLocked("play", 0, nil)
	}
	v.mu.Unlock()
	return v.record(recorded, err)
}

// Stop ends the stream and silences the device: a zero level for its motors,
// then StopDeviceCmd. Pause arrives here too. A Stop that cannot be
// confirmed fails the session, because the server then stops its devices.
func (v *IntifaceVibrator) Stop(ctx context.Context, command StopCommand) (CommandResult, error) {
	return v.stopBound(ctx, command, 0)
}
func (v *IntifaceVibrator) stopBound(ctx context.Context, command StopCommand, epoch uint64) (CommandResult, error) {
	v.lifecycleMu.Lock()
	defer v.lifecycleMu.Unlock()
	v.mu.Lock()
	if epoch != 0 && v.epoch != epoch {
		v.mu.Unlock()
		return CommandResult{OK: true, Status: "connection_retired"}, nil
	}
	v.invalidateLocked("idle")
	v.addEventLocked("stop", 0, nil)
	selection := v.selectionSnapshotLocked()
	v.mu.Unlock()
	recorded := Command{Kind: CommandKindStop, Stop: &command}
	if !selection.selected {
		return v.record(recorded, nil)
	}
	return v.record(recorded, v.silence(ctx, selection))
}

// SetStrokeWindow is accepted and ignored: the stroke window is a stroker's
// physical envelope, and the vibrator follows the semantic frame.
func (v *IntifaceVibrator) SetStrokeWindow(_ context.Context, command StrokeWindowCommand) (CommandResult, error) {
	return v.record(Command{Kind: CommandKindStrokeWindow, StrokeWindow: &command}, nil)
}

// MotionTimingCapabilities declares only a buffered lead covering the
// timing offset and lookahead. The vibrator samples the frame itself, so it
// never coarsens a stroker's sampling with a point interval.
func (v *IntifaceVibrator) MotionTimingCapabilities() MotionTimingCapabilities {
	return MotionTimingCapabilities{MinimumBufferedLead: vibratorMinimumLead, MinimumMediaBufferedLead: vibratorMediaLead}
}

// HasBoundedStarvationGrace reports that IntifaceVibrator silences output on
// "starving" and transitions to terminal "starved" after vibratorStarveAfter.
func (*IntifaceVibrator) HasBoundedStarvationGrace() bool {
	return true
}

// PlaybackStartTime reports the local time of stream millisecond 0.
func (v *IntifaceVibrator) PlaybackStartTime() time.Time {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.stream.origin.Anchor()
}

// AlignPlaybackStart re-anchors a playing stream to another owner's start.
func (v *IntifaceVibrator) AlignPlaybackStart(start time.Time) {
	v.alignPlaybackStart(start, 0)
}

func (v *IntifaceVibrator) alignPlaybackStart(start time.Time, epoch uint64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if (epoch == 0 || v.epoch == epoch) && v.stream.playing && !start.IsZero() {
		v.stream.origin.StartAt(start)
	}
}

// Diagnostics returns the safe transport snapshot the engine reads for
// playback health.
func (v *IntifaceVibrator) Diagnostics() TransportDiagnostics {
	v.session.mu.Lock()
	connected := v.session.connected
	v.session.mu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	v.expireAbsenceLocked(v.clock())
	diagnostics := v.diag
	diagnostics.Name = vibratorTransportName
	diagnostics.Connected = connected && v.selection.selected
	diagnostics.PlaybackState = v.playbackStateLocked()
	if v.stats.lastError != "" {
		diagnostics.LastError = v.stats.lastError
	}
	return diagnostics
}

func (v *IntifaceVibrator) record(command Command, err error) (CommandResult, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.clock()
	v.diag.CommandCount++
	command.ID = fmt.Sprintf("vibrator-%06d", v.diag.CommandCount)
	command.IssuedAt = now.UTC().Format(time.RFC3339Nano)
	result := CommandResult{
		CommandID:   command.ID,
		Kind:        command.Kind,
		Transport:   vibratorTransportName,
		OK:          err == nil,
		Status:      v.stream.state,
		CompletedAt: now.UTC().Format(time.RFC3339Nano),
	}
	if err != nil {
		result.Error = err.Error()
		v.diag.LastError = err.Error()
	}
	v.diag.LastCommand = &command
	v.diag.LastResult = &result
	return result, err
}

// paceLoop renders one level per tick, or sooner when a lowered intensity or
// a test needs it. It ticks at the base cadence whatever the device: a slower
// device spaces its sends instead, so the watchdog and the ping always see a
// live pacer.
func (v *IntifaceVibrator) paceLoop(ctx context.Context) {
	defer v.session.wg.Done()
	ticker := time.NewTicker(v.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-v.wake:
		}
		v.paceOnce(ctx)
	}
}

// sendSpacingLocked is the shortest time between two nonzero levels: the
// selected device's advisory timing gap plus a margin, or none.
func (v *IntifaceVibrator) sendSpacingLocked() time.Duration {
	return intifaceSelection{timingGap: v.selection.timingGap}.minimumPointInterval()
}

func (v *IntifaceVibrator) paceOnce(ctx context.Context) {
	now := v.clock()
	v.lastPace.Store(now.UnixNano())
	v.mu.Lock()
	send, ok := v.composeLocked(now)
	v.mu.Unlock()
	if ok {
		v.send(ctx, send)
	}
}

// watchdog stops the device when playback runs on a stalled pacer. It reads
// atomics before Stop, so a pacer stuck holding the vibrator lock cannot
// prevent the hardware Stop. Post-Stop bookkeeping takes the owner lock.
func (v *IntifaceVibrator) watchdog(ctx context.Context) {
	defer v.session.wg.Done()
	ticker := time.NewTicker(vibratorWatchdogTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		v.stopStalledOutput(ctx)
	}
}

func (v *IntifaceVibrator) stopStalledOutput(ctx context.Context) {
	v.lifecycleMu.Lock()
	defer v.lifecycleMu.Unlock()
	if v.paceAlive(v.clock()) || v.stalled.Load() {
		return
	}
	// Admission reads this flag under the writer lock, including for an
	// already-composed command. A new Play/selection waits for this Stop.
	v.stalled.Store(true)
	stopCtx, cancel := context.WithTimeout(ctx, vibratorStopTimeout)
	err := v.session.requestOK(stopCtx, "StopDeviceCmd", map[string]any{"DeviceIndex": v.watchedIndex.Load()})
	cancel()
	if err != nil && ctx.Err() == nil {
		v.session.setSessionFailure(fmt.Errorf("Intiface vibrator watchdog Stop could not be confirmed: %w", err))
	} else if err == nil {
		v.mu.Lock()
		v.addEventLocked("watchdog_stop", 0, nil)
		v.level = 0
		for index := range v.selection.motors {
			v.selection.motors[index].written = 0
		}
		v.mu.Unlock()
	}
}

// vibratorRun binds one engine to one selection of the vibrator.
type vibratorRun struct {
	owner *IntifaceVibrator
	epoch uint64
}

func (v *IntifaceVibrator) bindingErrorLocked(epoch uint64) error {
	if epoch != 0 && v.removedEpoch == epoch {
		return ErrVibratorDisconnected
	}
	return errVibratorStale
}

func (r *vibratorRun) current() bool {
	r.owner.mu.Lock()
	defer r.owner.mu.Unlock()
	return r.owner.epoch == r.epoch
}

func (r *vibratorRun) AppendPoints(ctx context.Context, command AppendPointsCommand) (CommandResult, error) {
	return r.owner.appendPoints(ctx, command, r.epoch)
}

func (r *vibratorRun) Play(ctx context.Context, command PlayCommand) (CommandResult, error) {
	return r.owner.playBound(ctx, command, time.Time{}, r.epoch)
}

func (r *vibratorRun) PlayAligned(ctx context.Context, command PlayCommand, start time.Time) (CommandResult, error) {
	return r.owner.playBound(ctx, command, start, r.epoch)
}

// Stop on a retired binding is a no-op: the device it named was already
// stopped when it was released, reselected or lost.
func (r *vibratorRun) Stop(ctx context.Context, command StopCommand) (CommandResult, error) {
	if !r.current() {
		return CommandResult{OK: true, Status: "connection_retired"}, nil
	}
	return r.owner.stopBound(ctx, command, r.epoch)
}

func (r *vibratorRun) SetStrokeWindow(ctx context.Context, command StrokeWindowCommand) (CommandResult, error) {
	return r.owner.SetStrokeWindow(ctx, command)
}

func (r *vibratorRun) Diagnostics() TransportDiagnostics {
	diagnostics := r.owner.Diagnostics()
	r.owner.mu.Lock()
	defer r.owner.mu.Unlock()
	if r.owner.epoch == r.epoch && r.owner.waitingLocked() {
		diagnostics.VibratorDisconnected = true
		diagnostics.LastError = ErrVibratorDisconnected.Error()
	}
	if r.owner.epoch != r.epoch {
		diagnostics.Connected = false
		diagnostics.PlaybackState = "stale"
		err := r.owner.bindingErrorLocked(r.epoch)
		diagnostics.VibratorDisconnected = errors.Is(err, ErrVibratorDisconnected)
		diagnostics.LastError = err.Error()
	}
	return diagnostics
}

func (r *vibratorRun) MotionTimingCapabilities() MotionTimingCapabilities {
	return r.owner.MotionTimingCapabilities()
}

func (*vibratorRun) HasBoundedStarvationGrace() bool {
	return true
}

// TakesVibration reports that this run plays the vibration channel.
func (*vibratorRun) TakesVibration() bool {
	return true
}

func (r *vibratorRun) PlaybackStartTime() time.Time {
	r.owner.mu.Lock()
	defer r.owner.mu.Unlock()
	if r.owner.epoch != r.epoch {
		return time.Time{}
	}
	return r.owner.stream.origin.Anchor()
}

func (r *vibratorRun) AlignPlaybackStart(start time.Time) {
	r.owner.alignPlaybackStart(start, r.epoch)
}

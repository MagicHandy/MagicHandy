package transport

import (
	"context"
	"errors"
	"time"
)

// ErrTempoUnavailable means no active device in this run plays tempo.
var ErrTempoUnavailable = errors.New("no device in this run plays tempo; include the VacuGlide in playback")

// ErrAirRejected is a refused semantic air request, without a transport failure.
var ErrAirRejected = errors.New("air adjustment was not admitted")

// TempoOutput is implemented by owners that play the engine's tempo channel:
// strokers that make their own strokes (ADR 0071).
type TempoOutput interface {
	TakesTempo() bool
}

// VibrationOutput is implemented by owners that play vibration. A run that
// plays vibration alone needs one: any other device would read the positions
// it carries as strokes and start to move.
type VibrationOutput interface {
	TakesVibration() bool
}

// ErrVibratorDisconnected means the selected vibrator was removed while
// bound to this run. A deliberate reselection is a different condition.
var ErrVibratorDisconnected = errors.New("the vibrator disconnected during playback")

// ErrVibrationUnavailable means no active scalar recipient remains in this run.
// It is not a failure of the healthy linear participants.
var ErrVibrationUnavailable = errors.New("no active vibrator remains in this run")

// CommandKind identifies the physical transport command family.
type CommandKind string

const (
	// CommandKindConnectionCheck checks Cloud REST/HSP availability without moving the device.
	CommandKindConnectionCheck CommandKind = "connection_check"
	// CommandKindHSPState reads Cloud REST HSP state without moving the device.
	CommandKindHSPState CommandKind = "hsp_state"
	// CommandKindHSPEvents reads Cloud REST HSP state events without moving the device.
	CommandKindHSPEvents CommandKind = "hsp_events"
	// CommandKindSliderState reads the current physical slider position without moving the device.
	CommandKindSliderState CommandKind = "slider_state"
	// CommandKindStrokeWindowState reads the current physical stroke window without moving the device.
	CommandKindStrokeWindowState CommandKind = "stroke_window_state"
	// CommandKindHSPSetup prepares an HSP stream before timed points are sent.
	CommandKindHSPSetup CommandKind = "hsp_setup"
	// CommandKindStop stops active transport playback.
	CommandKindStop CommandKind = "stop"
	// CommandKindStrokeWindow applies a physical stroke envelope.
	CommandKindStrokeWindow CommandKind = "stroke_window"
	// CommandKindPointsAdd appends timed points to a stream.
	CommandKindPointsAdd CommandKind = "points_add"
	// CommandKindPointsPlay starts or resumes a timed-point stream.
	CommandKindPointsPlay CommandKind = "points_play"
)

// Transport is the deterministic boundary used by motion code to command
// playback without knowing the concrete dispatch owner.
type Transport interface {
	DiagnosticsProvider

	Stop(context.Context, StopCommand) (CommandResult, error)
	SetStrokeWindow(context.Context, StrokeWindowCommand) (CommandResult, error)
	AppendPoints(context.Context, AppendPointsCommand) (CommandResult, error)
	Play(context.Context, PlayCommand) (CommandResult, error)
}

// DiagnosticsProvider exposes a safe transport diagnostics snapshot.
type DiagnosticsProvider interface {
	Diagnostics() TransportDiagnostics
}

// MotionTimingCapabilities describes transport timing limits that the shared
// engine must honor before producing its transport-neutral frame.
type MotionTimingCapabilities struct {
	MinimumPointInterval time.Duration
	// MinimumBufferedLead is the minimum accepted timed-point coverage a
	// buffered owner needs ahead of playback. The engine prebuffers to this
	// duration before Play and maintains it while the stream is active.
	MinimumBufferedLead time.Duration
	// RefillArrivalMargin is the interactive coverage the owner wants left at
	// append arrival. The scheduler budgets polling and delivery time before
	// that deadline. It does not extend edit batches or fixed-media queues.
	RefillArrivalMargin time.Duration
	// MinimumMediaBufferedLead is the longer accepted coverage required for a
	// clock-locked media stream. Interactive targets retain
	// MinimumBufferedLead so retargets do not inherit media-sized latency.
	MinimumMediaBufferedLead time.Duration
	// ResumesAfterStarvation reports that the device holds its position when
	// its accepted points run out and continues from the same stream time
	// once the next refill is accepted (HSP pause_on_starving). The engine may
	// then re-anchor its clock and keep an interactive run going instead of
	// stopping it (ADR 0077). The owner must also implement
	// PlaybackClockReader.
	ResumesAfterStarvation bool
}

// PlaybackClockReading is the device's own stream playhead.
type PlaybackClockReading struct {
	StreamMillis  int64
	PlaybackState string
}

// PlaybackClockReader reads the device's current stream playhead without
// sending motion. The engine uses it to re-anchor its clock after the device
// paused on starvation.
type PlaybackClockReader interface {
	ReadPlaybackClock(ctx context.Context) (PlaybackClockReading, CommandResult, error)
}

// MotionTimingCapabilitiesProvider exposes optional device timing constraints.
type MotionTimingCapabilitiesProvider interface {
	MotionTimingCapabilities() MotionTimingCapabilities
}

// MotionSamplingCapabilities describes owner encoding limits that affect how
// the shared engine reduces a semantic frame and verifies startup endpoints.
// The owner still performs the actual encoding at dispatch.
type MotionSamplingCapabilities struct {
	PositionResolutionPercent   float64
	ResolutionAfterStrokeWindow bool
	MaximumPointsPerAppend      int
	// PreferredPointInterval reduces optional points on generated curves for
	// owners that respond poorly to frequent position updates. It is a fitting
	// preference, not a limit: authored reversals still use MinimumPointInterval.
	// Zero preserves the ordinary fit. Imported media does not use this preference.
	PreferredPointInterval time.Duration
	// PreferSparseGeneratedMotion requests fewer optional curve points on
	// buffered firmware. The engine chooses bounded, scale-aware precision;
	// authored media and motion limits are unaffected. Multi-device fan-out
	// retains its existing fit until separately accepted on physical devices.
	PreferSparseGeneratedMotion bool
}

// MotionSamplingCapabilitiesProvider exposes optional output-resolution
// constraints without moving curve processing into a transport owner.
type MotionSamplingCapabilitiesProvider interface {
	MotionSamplingCapabilities() MotionSamplingCapabilities
}

// PlaybackStartTimeProvider reports when transport playback actually began.
// Owners that perform a pre-roll use this to align the shared engine clock.
type PlaybackStartTimeProvider interface {
	PlaybackStartTime() time.Time
}

// MotionStartupState is the physical device state needed to anchor the first
// timed point without an implicit reposition. Stroke bounds use full physical
// travel; PositionWithinStrokePercent is relative to those active bounds and
// may extrapolate below 0 or above 100 when the slider is parked outside them.
// The absolute fields share one device coordinate system and are authoritative
// for reconstructing full-travel position, independent of semantic direction.
type MotionStartupState struct {
	// AbsoluteInMillimetres identifies calibrated linear units suitable for
	// display. Other owners can use their native units for startup alignment.
	AbsoluteInMillimetres       bool
	PositionWithinStrokePercent float64
	PositionAbsolute            float64
	SpeedAbsolute               float64
	StrokeMinPercent            float64
	StrokeMaxPercent            float64
	StrokeMinAbsolute           float64
	StrokeMaxAbsolute           float64
}

// MotionStartupStateResults preserves both read outcomes for motion traces.
type MotionStartupStateResults struct {
	Slider CommandResult
	Stroke CommandResult
}

// MotionStartupStateProvider exposes an optional read-only startup snapshot.
// The shared engine, not the owner, decides whether and how to create a timed
// lead-in from this state.
type MotionStartupStateProvider interface {
	ReadMotionStartupState(context.Context) (MotionStartupState, MotionStartupStateResults, error)
}

// MotionStartupParticipantsProvider exposes individual owners only for the
// engine's existing startup sequence; ordinary playback uses the linked owner.
type MotionStartupParticipantsProvider interface {
	MotionStartupParticipants() []LinkedParticipant
}

// TimedPoint is a single transport-neutral timed point. Position is expressed as 0..100.
type TimedPoint struct {
	PositionPercent float64 `json:"position_percent"`
	TimeMillis      int64   `json:"time_ms"`
}

// StopCommand requests transport stop.
type StopCommand struct {
	// Fault marks recovery/failed startup: electrical outputs also zero strength.
	Fault  bool   `json:"fault,omitempty"`
	Reason string `json:"reason"`
}

// StrokeWindowCommand applies the physical stroke envelope at transport level.
type StrokeWindowCommand struct {
	MinPercent       int  `json:"min_percent"`
	MaxPercent       int  `json:"max_percent"`
	ReverseDirection bool `json:"reverse_direction,omitempty"`
}

// AppendPointsCommand appends timed points to a stream.
type AppendPointsCommand struct {
	StreamID string       `json:"stream_id"`
	Points   []TimedPoint `json:"points"`
	// Vibration carries engine-sampled relative drive; owners without that
	// output ignore it. An empty linear frame updates only this output.
	Vibration     *VibrationFrame `json:"vibration,omitempty"`
	VibrationOnly bool            `json:"vibration_only,omitempty"`
	// Tempo carries engine-sampled tempo for owners that make their own
	// strokes (ADR 0071); other owners ignore it. A frame without points
	// updates only the tempo owners.
	Tempo     *TempoFrame `json:"tempo,omitempty"`
	TempoOnly bool        `json:"tempo_only,omitempty"`
	// Air is a one-time relative adjustment on the same admitted stream.
	// It is never inferred from positions or replayed with an envelope refill.
	Air *AirAdjustment `json:"air,omitempty"`
	// SpeedPercent is the plan's commanded pace, 1..100, when it has one. A
	// vibrator reads it as The Handy's intensity until a model chooses its
	// level (ADR 0061); other owners ignore it.
	SpeedPercent int `json:"speed_percent,omitempty"`
}

// VibrationFrame replaces a short, covered envelope on the shared stream clock.
// Revision changes fence any level prepared from an older semantic envelope.
type VibrationFrame struct {
	Revision uint64 `json:"revision"`
	Follow   bool   `json:"follow,omitempty"`
	// A follow frame's range in percent of Max; zero max follows at the
	// owner's level.
	FollowMinPercent float64      `json:"follow_min_percent,omitempty"`
	FollowMaxPercent float64      `json:"follow_max_percent,omitempty"`
	Points           []TimedLevel `json:"points,omitempty"`
}

// TempoFrame is engine-sampled tempo in percent of the person's Tempo range:
// 0 stops the motor and 1..100 span the range. It replaces what the owner
// holds from its first point onward.
type TempoFrame struct {
	Revision uint64       `json:"revision"`
	Points   []TimedLevel `json:"points"`
}

// AirAdjustment is an engine-admitted relative step, fenced against replay.
type AirAdjustment struct {
	Revision uint64 `json:"revision"`
	Steps    int    `json:"steps"`
}

// TimedLevel is engine-sampled vibration drive in percent of Max, 0..100.
type TimedLevel struct {
	TimeMillis   int64   `json:"time_ms"`
	LevelPercent float64 `json:"level_percent"`
}

// PlayCommand starts or resumes playback of a timed-point stream.
type PlayCommand struct {
	// Resume continues the same logical session on a fresh stream. Relative
	// actuator limits survive Pause/Resume; a new Play starts a new budget.
	Resume           bool   `json:"resume,omitempty"`
	StreamID         string `json:"stream_id"`
	VibrationOnly    bool   `json:"vibration_only,omitempty"`
	TempoOnly        bool   `json:"tempo_only,omitempty"`
	StartTimeMillis  int64  `json:"start_time_ms"`
	ServerTimeMillis int64  `json:"server_time_ms,omitempty"`
}

// HSPSetupCommand prepares the active HSP stream on API v3 transports.
type HSPSetupCommand struct {
	StreamID uint32 `json:"stream_id"`
}

// Command is the safe serialized transport command shape used for diagnostics.
type Command struct {
	ID           string               `json:"id"`
	Kind         CommandKind          `json:"kind"`
	IssuedAt     string               `json:"issued_at"`
	Stop         *StopCommand         `json:"stop,omitempty"`
	StrokeWindow *StrokeWindowCommand `json:"stroke_window,omitempty"`
	HSPSetup     *HSPSetupCommand     `json:"hsp_setup,omitempty"`
	PointsAdd    *AppendPointsCommand `json:"points_add,omitempty"`
	PointsPlay   *PlayCommand         `json:"points_play,omitempty"`
}

// CommandResult captures safe transport command outcome details.
type CommandResult struct {
	CommandID     string      `json:"command_id"`
	Kind          CommandKind `json:"kind"`
	Transport     string      `json:"transport"`
	OK            bool        `json:"ok"`
	Status        string      `json:"status"`
	LatencyMillis int64       `json:"latency_ms"`
	Error         string      `json:"error,omitempty"`
	CompletedAt   string      `json:"completed_at"`
}

// Confirms reports an acknowledgment for the command the owner was asked to perform.
func (r CommandResult) Confirms(kind CommandKind) bool { return r.Kind == kind && r.OK }

// ConfirmsStop reports whether the owner acknowledged the requested Stop.
func (r CommandResult) ConfirmsStop() bool { return r.Confirms(CommandKindStop) }

// TransportDiagnostics is a safe snapshot of transport command and playback state.
//
//revive:disable-next-line:exported -- Phase 3 explicitly names this contract.
type TransportDiagnostics struct {
	// VibratorDisconnected identifies a confirmed device removal
	// for this binding. A generic stale session is insufficient.
	VibratorDisconnected bool           `json:"-"`
	Name                 string         `json:"name"`
	Connected            bool           `json:"connected"`
	PlaybackState        string         `json:"playback_state"`
	CommandCount         int            `json:"command_count"`
	LastLatencyMillis    int64          `json:"last_latency_ms"`
	LastCommand          *Command       `json:"last_command,omitempty"`
	LastResult           *CommandResult `json:"last_result,omitempty"`
	LastError            string         `json:"last_error,omitempty"`
}

// SafeCommand returns a diagnostics-safe copy of command.
func SafeCommand(command Command) Command {
	command = cloneCommand(command)
	if command.Stop != nil && command.Stop.Reason != "" {
		command.Stop.Reason = "redacted"
	}
	return command
}

// SafeCommandResult returns a diagnostics-safe copy of result.
func SafeCommandResult(result CommandResult) CommandResult {
	if result.Error != "" {
		result.Error = "redacted"
	}
	return result
}

// PlaybackStateAway is a companion whose device dropped its link during a run
// and may return to it. Its owner keeps the run's clock and frames, sends
// nothing, and gives up after a bounded wait (ADR 0081).
const PlaybackStateAway = "away"

// LinkedRunControl changes a live linked run at a person's request while the
// devices they did not touch keep playing.
type LinkedRunControl interface {
	// LeaveRun takes one companion out of the run at once and returns the
	// function that stops it. Marking never waits for a device, so a caller
	// holding the engine's admission can release it before stopping, and an
	// Emergency Stop is never queued behind one slow companion. It reports
	// false, having changed nothing, when the run cannot go on without that
	// device: it is the run clock, the last one playing, or still starting.
	LeaveRun(id string) (stop func(context.Context) error, kept bool)
	// SetContinueHealthy applies a changed failure policy to the run.
	SetContinueHealthy(continueHealthy bool)
}

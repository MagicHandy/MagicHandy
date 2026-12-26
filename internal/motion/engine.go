package motion

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

const (
	defaultChunkSize        = 8
	defaultDispatchInterval = 200 * time.Millisecond
	defaultSampleInterval   = 125 * time.Millisecond
	defaultStreamPrefix     = "motion"

	latencySampleLimit      = 8
	leadSafetyPaddingMillis = int64(250)
	minLeadMillis           = int64(500)
	maxLeadMillis           = int64(2000)
	defaultStopTimeout      = 15 * time.Second
	targetDispatchTimeout   = 10 * time.Second
)

type loopRecoveryContextKey struct{}

var errRunInvalidated = errors.New("motion run was invalidated")

// TargetSuperseded reports that a guarded edit lost admission to the requested run.
func TargetSuperseded(err error) bool {
	return errors.Is(err, errRunInvalidated) || errors.Is(err, ErrEdgeUnavailable)
}

// EngineOptions configures a motion engine instance.
type EngineOptions struct {
	Transport        transport.Transport
	Traces           *diagnostics.TraceRing
	Now              func() time.Time
	ChunkSize        int
	DispatchInterval time.Duration
	SampleInterval   time.Duration
	StreamIDPrefix   string
	// ArchiveTrace is notified after a completed Stop and after all engine and
	// transport locks are released. firstSequence identifies this run inside
	// the shared sanitized trace ring. Archival failure must never fail Stop.
	ArchiveTrace func(reason string, firstSequence uint64)
	// ArchiveFault is notified once the engine has ended a run on its own and
	// released its locks, with the same trace sequence contract as ArchiveTrace.
	ArchiveFault func(fault Fault, firstSequence uint64)
}

// Engine owns one active semantic motion loop.
type Engine struct {
	vibration           *vibrationPlan
	vibrationResolution VibrationResolution
	vibrationHistory    []VibrationRecord
	vibrationRevision   uint64
	vibrationTail       int64
	tempo               *tempoPlan
	tempoRevision       uint64
	tempoTail           int64
	tempoOutput         bool
	linearStartPending  bool
	stillHold           bool
	stillHoldPending    bool
	edgeFrameAccepted   bool
	edgeHandoffMillis   int64
	mu                  sync.Mutex
	commandMu           sync.Mutex
	targetMu            sync.Mutex

	transport        transport.Transport
	traces           *diagnostics.TraceRing
	now              func() time.Time
	chunkSize        int
	dispatchInterval time.Duration
	sampleInterval   time.Duration
	streamIDPrefix   string
	archiveTrace     func(reason string, firstSequence uint64)
	archiveFault     func(fault Fault, firstSequence uint64)

	// Starvation recovery (ADR 0077). starvingSince marks an open episode;
	// starvationEpisodes holds recent episode starts for the recurrence bound.
	resumesAfterStarvation bool
	starvingSince          time.Time
	starvationEpisodes     []time.Time
	fault                  *Fault

	running                        bool
	starting                       bool
	completing                     bool
	paused                         bool
	pausedPhase                    float64
	frozenPhase                    float64
	pausedTarget                   MotionTarget
	pausedTempo                    *tempoPlan
	pausedTempoMillis              int64
	runMillisAccum                 int64
	generation                     uint64
	runEpoch                       uint64
	stopGeneration                 uint64
	stopBarriers                   uint64
	streamID                       string
	plan                           MotionPlan
	settings                       config.MotionSettings
	startedAt                      time.Time
	nextSampleMillis               int64
	lastSample                     *MotionSample
	currentSample                  *MotionSample
	strokeCommands                 []transport.TimedPoint
	displayStrokeWindow            transport.StrokeWindowCommand
	directionChangeTail            int64
	directionChangePending         bool
	strokeCalibrationMM            map[string][2]float64
	lastResult                     *transport.CommandResult
	lastError                      string
	startupRecovery                *StartupRecoveryState
	startupResetCancel             context.CancelFunc
	latencyMillis                  []int64
	pendingEdit                    *editHandoff
	transition                     *planTransition
	preservePlanKnots              bool
	minimumPointIntervalMillis     int64
	preferredPointIntervalMillis   int64
	preferSparseGeneratedMotion    bool
	minimumBufferedLeadMillis      int64
	refillArrivalMarginMillis      int64
	minimumMediaBufferedLeadMillis int64
	positionResolutionPercent      float64
	resolutionAfterStrokeWindow    bool
	maximumChunkPoints             int
	startupWait                    func(context.Context, time.Duration) error
	runCtx                         context.Context
	cancel                         context.CancelFunc
	done                           chan struct{}
	traceStartSequence             uint64
}

// ActiveMotionState is a safe snapshot of the current motion loop.
// CurrentSample follows the playback clock; LastSample is the accepted
// transport-buffer tail and may be ahead of playback.
type ActiveMotionState struct {
	EdgeAllowed                bool   `json:"edge_allowed,omitempty"`
	EdgePhase                  string `json:"edge_phase,omitempty"`
	StillHold                  bool   `json:"still_hold,omitempty"`
	stillHoldPending           bool
	PreviousFlowSpeedPercent   int                            `json:"-"`
	LinkedSession              *transport.LinkedSessionStatus `json:"linked_session,omitempty"`
	Running                    bool                           `json:"running"`
	Starting                   bool                           `json:"starting"`
	Completing                 bool                           `json:"completing"`
	Paused                     bool                           `json:"paused"`
	RunningMillis              int64                          `json:"running_ms"`
	Generation                 uint64                         `json:"generation"`
	StreamID                   string                         `json:"stream_id,omitempty"`
	PlanID                     string                         `json:"plan_id,omitempty"`
	Target                     MotionTarget                   `json:"target"`
	Settings                   config.MotionSettings          `json:"settings"`
	StartedAt                  string                         `json:"started_at,omitempty"`
	Phase                      float64                        `json:"phase"`
	NextSampleMillis           int64                          `json:"next_sample_ms"`
	RecentCommandLatencyMillis int64                          `json:"recent_command_latency_ms"`
	CurrentSample              *MotionSample                  `json:"current_sample,omitempty"`
	StrokePlayback             *StrokePlayback                `json:"stroke_playback,omitempty"`
	StrokeDirectionTransition  bool                           `json:"stroke_direction_transition,omitempty"`
	StrokeCalibrationMM        map[string][2]float64          `json:"stroke_calibration_mm,omitempty"`
	LastSample                 *MotionSample                  `json:"last_sample,omitempty"`
	LastResult                 *transport.CommandResult       `json:"last_result,omitempty"`
	LastError                  string                         `json:"last_error,omitempty"`
	// Fault names why the engine ended its last run on its own (ADR 0077).
	Fault           *Fault                `json:"fault,omitempty"`
	StartupRecovery *StartupRecoveryState `json:"startup_recovery,omitempty"`
	// Pace is the compact backend-authoritative Creative output readout. It is
	// safe for the motion SSE because it contains no curve points or payloads.
	Pace *PaceSummary `json:"pace,omitempty"`
	// Tempo is the tempo channel's compact readout (ADR 0071).
	Tempo *TempoReadout `json:"tempo,omitempty"`
	// Perceptual is backend planning context. It stays out of the 8 Hz motion
	// SSE snapshot; Autopilot records the compact values in decision traces.
	Perceptual PerceptualSummary `json:"-"`
	// Freestyle locates the playhead in a running Freestyle window for the
	// mode manager. It is planning context and stays out of client snapshots.
	Freestyle *FreestyleProgress `json:"-"`
}

// NewEngine creates a motion engine bound to one transport dispatcher.
func NewEngine(options EngineOptions) (*Engine, error) {
	if options.Transport == nil {
		return nil, errors.New("motion transport is required")
	}
	engine := &Engine{
		transport:          options.Transport,
		traces:             options.Traces,
		now:                options.Now,
		chunkSize:          options.ChunkSize,
		dispatchInterval:   options.DispatchInterval,
		sampleInterval:     options.SampleInterval,
		streamIDPrefix:     options.StreamIDPrefix,
		archiveTrace:       options.ArchiveTrace,
		archiveFault:       options.ArchiveFault,
		preservePlanKnots:  true,
		maximumChunkPoints: maximumAdaptiveChunkPoints,
		startupWait:        waitForMotionStartup,
	}
	engine.applyDefaults()
	if provider, ok := options.Transport.(transport.MotionTimingCapabilitiesProvider); ok {
		capabilities := provider.MotionTimingCapabilities()
		if capabilities.MinimumPointInterval > engine.sampleInterval {
			engine.sampleInterval = capabilities.MinimumPointInterval
		}
		if capabilities.MinimumPointInterval > 0 {
			// Fit the curve with a minimum output interval; a positive floor
			// must not silently replace it with the default 125ms probe grid.
			engine.minimumPointIntervalMillis = int64((capabilities.MinimumPointInterval + time.Millisecond - 1) / time.Millisecond)
		}
		if capabilities.MinimumBufferedLead > 0 {
			engine.minimumBufferedLeadMillis = max(int64(1), capabilities.MinimumBufferedLead.Milliseconds())
		}
		engine.refillArrivalMarginMillis = capabilities.RefillArrivalMargin.Milliseconds()
		_, reads := options.Transport.(transport.PlaybackClockReader)
		engine.resumesAfterStarvation = capabilities.ResumesAfterStarvation && reads
		if capabilities.MinimumMediaBufferedLead > 0 {
			engine.minimumMediaBufferedLeadMillis = max(
				int64(1),
				capabilities.MinimumMediaBufferedLead.Milliseconds(),
			)
		}
	}
	if provider, ok := options.Transport.(transport.MotionSamplingCapabilitiesProvider); ok {
		engine.applySamplingCapabilities(provider.MotionSamplingCapabilities())
	}
	return engine, nil
}

func (e *Engine) applySamplingCapabilities(capabilities transport.MotionSamplingCapabilities) {
	e.preferSparseGeneratedMotion = capabilities.PreferSparseGeneratedMotion
	if capabilities.PreferredPointInterval > 0 {
		e.preferredPointIntervalMillis = int64((capabilities.PreferredPointInterval + time.Millisecond - 1) / time.Millisecond)
	}
	if capabilities.PositionResolutionPercent > 0 && capabilities.PositionResolutionPercent <= 100 {
		e.positionResolutionPercent = capabilities.PositionResolutionPercent
		e.resolutionAfterStrokeWindow = capabilities.ResolutionAfterStrokeWindow
	}
	if capabilities.MaximumPointsPerAppend >= 2 && capabilities.MaximumPointsPerAppend < e.maximumChunkPoints {
		e.maximumChunkPoints = capabilities.MaximumPointsPerAppend
	}
}

// Start begins continuous motion against the configured transport.
func (e *Engine) Start(ctx context.Context, target MotionTarget, settings config.MotionSettings) (ActiveMotionState, error) {
	return e.StartAtGeneration(ctx, target, settings, e.AdmissionGeneration())
}

// AdmissionGeneration snapshots the Stop epoch used to reject work admitted
// before a concurrent Emergency Stop.
func (e *Engine) AdmissionGeneration() uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stopGeneration
}

// StartAtGeneration starts only when no Stop has occurred since admission.
func (e *Engine) StartAtGeneration(ctx context.Context, target MotionTarget, settings config.MotionSettings, admission uint64) (ActiveMotionState, error) {
	return e.startAtGeneration(ctx, target, settings, admission, false)
}

func (e *Engine) startAtGeneration(ctx context.Context, target MotionTarget, settings config.MotionSettings, admission uint64, promoting bool) (ActiveMotionState, error) {
	// Create the loop cancel handle up front and publish it atomically with
	// running=true (in begin). The startup transport commands also run on
	// loopCtx, so a concurrent Stop/Pause cancels not just the future loop but
	// the in-flight setup: Stop's cancel() aborts a blocked setStrokeWindow/
	// dispatchNextChunk and makes a not-yet-sent play() fail instead of
	// starting motion the user just stopped. startupCtx also follows request
	// cancellation until startup completes. The loop itself must outlive the
	// completed request, so loopCtx drops request cancellation but keeps values.
	loopCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	startupCtx, cancelStartup := context.WithCancel(loopCtx)
	stopRequestCancellation := context.AfterFunc(ctx, cancelStartup)
	defer func() {
		stopRequestCancellation()
		cancelStartup()
	}()
	runEpoch, err := e.begin(ctx, loopCtx, target, settings, cancel, admission, promoting)
	if err != nil {
		cancel()
		return e.Snapshot(), err
	}
	if err := e.prepareMotionStartup(startupCtx, runEpoch, "start"); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("start", "start_positioning_failed", err), err)
		return e.Snapshot(), err
	}
	if err := e.dispatchNextChunk(startupCtx, runEpoch, "start_points"); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("start", "start_points_failed", err), err)
		return e.Snapshot(), err
	}
	if err := e.prebufferBeforePlay(startupCtx, runEpoch, "start_prebuffer_points"); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("start", "start_prebuffer_failed", err), err)
		return e.Snapshot(), err
	}
	if err := e.play(startupCtx, runEpoch, false); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("start", "start_play_failed", err), err)
		return e.Snapshot(), err
	}
	if err := ctx.Err(); err != nil {
		e.abortStartup(startupCtx, runEpoch, "start_request_cancelled", err)
		return e.Snapshot(), err
	}
	e.alignPlaybackStart(runEpoch)

	if !e.startLoop(loopCtx, runEpoch) {
		return e.Snapshot(), errRunInvalidated
	}
	return e.Snapshot(), nil
}

// ApplyTarget retargets active motion without stopping the active stream.
func (e *Engine) ApplyTarget(ctx context.Context, target MotionTarget, reason string) (ActiveMotionState, error) {
	return e.applyTarget(ctx, target, reason, "")
}

// ApplyTargetIfCurrent rejects a late semantic update after Stop/replacement,
// including one waiting behind another target operation. It never starts motion.
func (e *Engine) ApplyTargetIfCurrent(ctx context.Context, target MotionTarget, reason string, planID string) (ActiveMotionState, error) {
	return e.applyTarget(ctx, target, reason, planID)
}

func (e *Engine) applyTarget(ctx context.Context, target MotionTarget, reason string, planID string) (ActiveMotionState, error) {
	e.targetMu.Lock()
	defer e.targetMu.Unlock()

	if reason == "" {
		reason = "target_applied"
	}
	runEpoch, err := e.activeRunEpoch(planID)
	if err != nil {
		return e.Snapshot(), err
	}
	if err := ctx.Err(); err != nil {
		return e.Snapshot(), err
	}
	e.mu.Lock()
	promote := (e.plan.Target.VibrationOnly || e.plan.Target.TempoOnly) && !target.VibrationOnly && !target.TempoOnly
	if promote && reason == "edge_hold" {
		e.mu.Unlock()
		return e.Snapshot(), ErrEdgeUnavailable
	}
	settings, admission, envelope := e.settings, e.stopGeneration, e.plan.Target.Vibration
	if promote {
		e.linearStartPending = true
	}
	e.mu.Unlock()
	if promote {
		defer func() { e.mu.Lock(); e.linearStartPending = false; e.mu.Unlock() }()
		if target.Vibration == nil {
			target.Vibration = envelope
		}
		if target.Vibration != nil {
			if err := target.Vibration.Validate(); err != nil {
				return e.Snapshot(), err
			}
		}
		candidate := NewMotionPlan("linear_start_validation", target, settings, 0, 0, e.now())
		if err := candidate.compilationError(); err != nil {
			return e.Snapshot(), err
		}
		// Starting a previously idle slider requires its ordinary positioning
		// and Play path, regardless of whether chat, library or Autopilot asks.
		if _, err := e.Stop(ctx, "start_linear_playback"); err != nil {
			return e.Snapshot(), err
		}
		return e.startAtGeneration(ctx, target, settings, admission+1, true)
	}
	return e.applyRunningTarget(ctx, runEpoch, target, reason)
}

func (e *Engine) applyRunningTarget(ctx context.Context, runEpoch uint64, target MotionTarget, reason string) (ActiveMotionState, error) {
	// Replenishing the current run and sending an admitted replacement are
	// engine work. Superseding a chat/planner request must not abort an upload
	// that may already be accepted, forcing recovery Stop. Each wire command
	// still follows the run context, so Stop/Pause cancels it immediately;
	// the timeout also bounds a stalled transport. Check the caller again
	// before committing the replacement, so canceled queued edits never apply.
	dispatchCtx, cancelDispatch := context.WithTimeout(context.WithoutCancel(ctx), targetDispatchTimeout)
	defer cancelDispatch()
	edgeEntry := target.Source == "edge" && reason == "edge_hold"
	var err error
	if edgeEntry {
		err = e.ensurePlaybackHealthy(dispatchCtx, runEpoch, reason)
	} else {
		err = e.ensureLeadBuffer(dispatchCtx, runEpoch, "retarget_lead_points")
	}
	if err != nil {
		return e.Snapshot(), err
	}
	if err := dispatchCtx.Err(); err != nil {
		return e.Snapshot(), err
	}
	if err := e.retarget(ctx, runEpoch, target, reason); err != nil {
		return e.Snapshot(), err
	}
	err = e.dispatchInteractiveEdit(dispatchCtx, runEpoch, "retarget_points")
	if edgeEntry && err == nil {
		// Top up with the newly admitted gentle trajectory. Already delivered
		// or in-flight frames remain owned by the transport.
		err = e.ensureLeadBuffer(dispatchCtx, runEpoch, "edge_lead_points")
	}
	return e.Snapshot(), err
}

// RefreshSettings applies active speed, stroke-window, and direction updates.
func (e *Engine) RefreshSettings(ctx context.Context, settings config.MotionSettings, reason string) (ActiveMotionState, error) {
	e.targetMu.Lock()
	defer e.targetMu.Unlock()

	if reason == "" {
		reason = "settings_refresh"
	}
	runEpoch, active := e.runEpochIfActive()
	if !active {
		e.mu.Lock()
		if !e.running {
			e.settings = normalizeMotionSettings(settings)
			e.mu.Unlock()
			return e.Snapshot(), nil
		}
		e.mu.Unlock()
		return e.Snapshot(), errRunInvalidated
	}
	if err := e.ensureLeadBuffer(ctx, runEpoch, "settings_lead_points"); err != nil {
		return e.Snapshot(), err
	}
	stillActive, err := e.refreshSettings(runEpoch, settings, reason)
	if err != nil {
		return e.Snapshot(), err
	}
	if !stillActive {
		return e.Snapshot(), nil
	}
	if err := e.setStrokeWindow(ctx, runEpoch, "settings_stroke_window", true); err != nil {
		return e.Snapshot(), err
	}
	err = e.dispatchInteractiveEdit(ctx, runEpoch, "settings_points")
	return e.Snapshot(), err
}

// Pause stops dispatch and the device while freezing the plan phase, so
// Resume can continue the same pattern where it left off. It is not the
// safety path: Stop clears everything, Pause deliberately retains state.
func (e *Engine) Pause(ctx context.Context, reason string) (ActiveMotionState, error) {
	return e.pause(ctx, reason, "")
}

// HoldStill pauses exactly the running plan on which the user pressed Edge.
func (e *Engine) HoldStill(ctx context.Context, planID string) (ActiveMotionState, error) {
	if planID == "" {
		return e.Snapshot(), errRunInvalidated
	}
	return e.pause(ctx, "edge_still", planID)
}

func (e *Engine) pause(ctx context.Context, reason, planID string) (ActiveMotionState, error) {
	if reason == "" {
		reason = "pause"
	}
	e.mu.Lock()
	if planID != "" && (ctx.Err() != nil || e.plan.ID != planID || !e.running || e.starting || e.completing || e.plan.Target.VibrationOnly) {
		e.mu.Unlock()
		return e.Snapshot(), errRunInvalidated
	}
	if e.paused && !e.running {
		e.mu.Unlock()
		return e.Snapshot(), nil
	}
	if !e.running {
		e.mu.Unlock()
		return e.Snapshot(), errors.New("motion is not running")
	}
	played := e.estimatedPlaybackMillisLocked(e.now())
	e.pausedPhase = e.plan.PhaseAt(played)
	e.frozenPhase = e.pausedPhase
	e.pausedTarget = e.plan.Target
	e.pausedTempo, e.pausedTempoMillis = e.tempo, played
	e.runMillisAccum += played
	pauseAdmission := e.stopGeneration
	e.stillHoldPending = planID != ""
	e.stopBarriers++
	cancel, done, _ := e.stopLoopLocked()
	e.mu.Unlock()

	cancel()
	waitForLoop(done)

	e.commandMu.Lock()
	stopCtx, stopCancel := detachedStopContext(ctx)
	stopCommand := transport.StopCommand{Reason: reason}
	result, err := e.transport.Stop(stopCtx, stopCommand)
	stopCancel()
	if planID != "" && err == nil && !result.ConfirmsStop() {
		err = errors.New("device did not acknowledge Hold still")
	}
	e.recordTransportResult(reason, nil, transport.Command{Kind: transport.CommandKindStop, Stop: &stopCommand}, result, err)
	e.finishStopped(result, err)

	// The loop is dead either way, so the engine is paused even if the
	// transport stop errored; the error stays visible in the snapshot.
	e.mu.Lock()
	e.stillHoldPending = false
	if e.stopGeneration == pauseAdmission {
		e.paused = true
		e.stillHold = planID != "" && err == nil
		e.traceStateLocked("paused", phaseAnnotation(true))
	} else if planID != "" && err == nil {
		err = errRunInvalidated
	}
	e.endStopBarrierLocked()
	e.mu.Unlock()
	e.commandMu.Unlock()
	return e.Snapshot(), err
}

// Resume continues paused motion with the same target and preserved phase on
// a fresh stream.
func (e *Engine) Resume(ctx context.Context, reason string) (ActiveMotionState, error) {
	return e.resume(ctx, reason, nil, e.AdmissionGeneration())
}

// ResumeAtGeneration admits the saved envelope and paused plan only if Stop
// has not invalidated the request while it waited for a settings write.
func (e *Engine) ResumeAtGeneration(ctx context.Context, reason string, settings config.MotionSettings, admission uint64) (ActiveMotionState, error) {
	return e.resume(ctx, reason, &settings, admission)
}

func (e *Engine) resume(ctx context.Context, reason string, settings *config.MotionSettings, admission uint64) (ActiveMotionState, error) {
	if reason == "" {
		reason = "resume"
	}
	// Resume uses the same split startup/run contexts as Start: request and Stop
	// cancellation both abort setup, while a completed request does not kill the
	// active dispatch loop.
	loopCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	startupCtx, cancelStartup := context.WithCancel(loopCtx)
	stopRequestCancellation := context.AfterFunc(ctx, cancelStartup)
	defer func() {
		stopRequestCancellation()
		cancelStartup()
	}()
	if err := ctx.Err(); err != nil {
		cancel()
		return e.Snapshot(), err
	}
	runEpoch, resumeAdmission, err := e.beginResume(loopCtx, reason, cancel, settings, admission)
	if err != nil {
		cancel()
		return e.Snapshot(), err
	}
	if err := e.prepareMotionStartup(startupCtx, runEpoch, "resume"); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("resume", "resume_positioning_failed", err), err)
		e.restorePaused(runEpoch, resumeAdmission)
		return e.Snapshot(), err
	}
	if err := e.dispatchNextChunk(startupCtx, runEpoch, "resume_points"); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("resume", "resume_points_failed", err), err)
		e.restorePaused(runEpoch, resumeAdmission)
		return e.Snapshot(), err
	}
	if err := e.prebufferBeforePlay(startupCtx, runEpoch, "resume_prebuffer_points"); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("resume", "resume_prebuffer_failed", err), err)
		e.restorePaused(runEpoch, resumeAdmission)
		return e.Snapshot(), err
	}
	if err := e.play(startupCtx, runEpoch, true); err != nil {
		e.abortStartup(startupCtx, runEpoch, startupAbortReason("resume", "resume_play_failed", err), err)
		e.restorePaused(runEpoch, resumeAdmission)
		return e.Snapshot(), err
	}
	if err := ctx.Err(); err != nil {
		e.abortStartup(startupCtx, runEpoch, "resume_request_cancelled", err)
		e.restorePaused(runEpoch, resumeAdmission)
		return e.Snapshot(), err
	}
	e.alignPlaybackStart(runEpoch)

	if !e.startLoop(loopCtx, runEpoch) {
		return e.Snapshot(), errRunInvalidated
	}
	return e.Snapshot(), nil
}

func startupAbortReason(prefix, fallback string, cause error) string {
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return prefix + "_request_cancelled"
	}
	return fallback
}

func (e *Engine) beginResume(loopCtx context.Context, reason string, cancel context.CancelFunc, settings *config.MotionSettings, admission uint64) (uint64, uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopGeneration != admission {
		return 0, 0, errRunInvalidated
	}
	if e.running || e.completing || e.stopBarriers > 0 {
		return 0, 0, errors.New("motion is running or stopping")
	}
	if !e.paused {
		return 0, 0, errors.New("motion is not paused")
	}
	if err := validateTargetOutput(e.pausedTarget, e.transport); err != nil {
		return 0, 0, err
	}

	e.runEpoch++
	e.runCtx = loopCtx
	e.cancel = cancel
	e.done = nil
	e.generation++
	e.streamID = fmt.Sprintf("%s-%06d", e.streamIDPrefix, e.generation)
	e.startedAt = e.now()
	e.nextSampleMillis = 0
	e.resetStrokeObservationLocked()
	e.pendingEdit = nil
	e.lastResult = nil
	e.lastError = ""
	e.latencyMillis = nil
	e.transition = nil
	e.resetRunFaultsLocked()
	e.frozenPhase = e.pausedPhase
	if settings != nil {
		e.settings = normalizeMotionSettings(*settings)
	}
	e.lastSample = nil
	plan := NewMotionPlan(e.planIDLocked(), e.pausedTarget, e.settings, e.pausedPhase, 0, e.startedAt)
	if err := plan.compilationError(); err != nil {
		e.runCtx = nil
		e.cancel = nil
		e.done = nil
		e.lastError = err.Error()
		return 0, 0, err
	}
	plan.fitStrokeInterval(e.minimumPointIntervalMillis)
	plan.PhasePreserved = true
	e.plan = plan
	e.vibration = nil
	e.vibrationTail = 0
	if plan.Target.Vibration != nil {
		e.setVibrationLocked(*plan.Target.Vibration, 0)
	}
	if err := e.installTempoLocked(&e.plan.Target); err != nil {
		e.runCtx = nil
		e.cancel = nil
		e.done = nil
		e.lastError = err.Error()
		return 0, 0, err
	}
	if e.pausedTempo != nil && !e.pausedTempo.follow() {
		continued := *e.pausedTempo
		continued.fromMillis -= e.pausedTempoMillis
		continued.revision, continued.resumeFade = e.tempoRevision, true
		e.tempo = &continued
	}
	e.captureCurrentSampleLocked(0)
	e.paused = false
	e.starting = true
	e.running = true
	e.traceStateLocked(reason, phaseAnnotation(true))
	return e.runEpoch, e.stopGeneration, nil
}

// restorePaused re-marks the engine paused after a failed resume so the
// frozen phase and target survive for a retry.
func (e *Engine) restorePaused(runEpoch uint64, stopAdmission uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.runEpoch == runEpoch && e.stopGeneration == stopAdmission && !e.running && e.stopBarriers == 0 {
		e.strokeCalibrationMM = nil
		e.paused = true
	}
}

// Stop cancels active motion and sends an explicit transport stop. It also
// clears any paused state: after Stop there is nothing to resume and the
// run clock resets.
func (e *Engine) Stop(ctx context.Context, reason string) (ActiveMotionState, error) {
	if reason == "" {
		reason = "stop"
	}
	e.mu.Lock()
	e.stopGeneration++
	if e.startupResetCancel != nil {
		e.startupResetCancel()
	}
	e.stopBarriers++
	cancel, done, active := e.stopLoopLocked()
	if !active {
		e.paused = false
		e.runMillisAccum = 0
	}
	e.mu.Unlock()
	if active {
		cancel()
		waitForLoop(done)
	}

	// Every Stop activation reaches the transport, including repeated idle
	// and paused stops. commandMu makes this the final mutating wire command
	// for the invalidated run.
	e.commandMu.Lock()
	stopCtx, stopCancel := detachedStopContext(ctx)
	stopCommand := transport.StopCommand{Reason: reason}
	result, err := e.transport.Stop(stopCtx, stopCommand)
	stopCancel()
	e.recordTransportResult(reason, nil, transport.Command{Kind: transport.CommandKindStop, Stop: &stopCommand}, result, err)
	e.finishStopped(result, err)
	e.mu.Lock()
	e.paused = false
	e.runMillisAccum = 0
	firstTraceSequence := e.traceStartSequence
	e.traceStartSequence = 0
	e.endStopBarrierLocked()
	e.mu.Unlock()
	e.commandMu.Unlock()
	state := e.Snapshot()
	if e.archiveTrace != nil && firstTraceSequence > 0 {
		e.archiveTrace(reason, firstTraceSequence)
	}
	return state, err
}

// Snapshot returns the current active motion state.
func (e *Engine) Snapshot() ActiveMotionState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked(e.plan.Target)
}

// Observation returns the browser projection without retaining or copying resolved content.
func (e *Engine) Observation() ActiveMotionState {
	e.mu.Lock()
	defer e.mu.Unlock()
	target := e.plan.Target
	target.Pattern, target.Program, target.Media, target.prepared = nil, nil, nil, nil
	state := e.snapshotLocked(target)
	e.addStrokePlaybackLocked(&state)
	return state
}

func (e *Engine) begin(ctx context.Context, loopCtx context.Context, target MotionTarget, settings config.MotionSettings, cancel context.CancelFunc, admission uint64, promoting bool) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if e.stopGeneration != admission {
		return 0, errors.New("motion start was invalidated by Stop")
	}
	if e.linearStartPending && !promoting {
		return 0, errors.New("linear playback is being prepared")
	}
	if e.running || e.completing || e.stopBarriers > 0 {
		return 0, errors.New("motion is running or stopping")
	}

	if target.Vibration != nil {
		if err := target.Vibration.Validate(); err != nil {
			return 0, err
		}
	}
	if err := validateTargetOutput(target, e.transport); err != nil {
		return 0, err
	}
	e.runEpoch++
	e.generation++
	e.streamID = fmt.Sprintf("%s-%06d", e.streamIDPrefix, e.generation)
	e.settings = normalizeMotionSettings(settings)
	e.startedAt = e.now()
	e.nextSampleMillis = 0
	e.resetStrokeObservationLocked()
	e.pendingEdit = nil
	e.lastSample = nil
	e.currentSample = nil
	e.lastResult = nil
	e.lastError = ""
	e.latencyMillis = nil
	e.transition = nil
	e.resetRunFaultsLocked()
	e.paused = false
	e.completing = false
	e.starting = true
	e.pausedTempo = nil
	e.frozenPhase = 0
	e.runMillisAccum = 0
	// The loop cancel is live before running is published, so any concurrent
	// Stop/Pause can cancel it. The done channel is installed later, when the
	// loop goroutine actually launches (startLoop); until then it is nil, and
	// waitForLoop tolerates nil.
	e.cancel = cancel
	e.runCtx = loopCtx
	e.done = nil
	plan := NewMotionPlan(e.planIDLocked(), target, e.settings, 0, 0, e.startedAt)
	if err := plan.compilationError(); err != nil {
		e.runCtx = nil
		e.cancel = nil
		e.done = nil
		e.starting = false
		e.lastError = err.Error()
		return 0, err
	}
	plan.fitStrokeInterval(e.minimumPointIntervalMillis)
	e.plan = plan
	e.vibration = nil
	e.vibrationTail = 0
	if target.Vibration != nil {
		e.setVibrationLocked(*target.Vibration, 0)
	}
	// Validated above, so installing cannot fail here.
	_ = e.installTempoLocked(&e.plan.Target)
	if e.traces != nil {
		e.traceStartSequence = e.traces.LatestSequence() + 1
	}
	e.captureCurrentSampleLocked(0)
	e.running = true
	e.traceStateLocked("target_applied", "phase_preserved=false")
	return e.runEpoch, nil
}

func (e *Engine) retarget(ctx context.Context, runEpoch uint64, target MotionTarget, reason string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	// A later control can cancel this proposal while it waits for the plan
	// lock. Check here so its next snapshot sees every already-committed edit.
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := e.validateRunLocked(runEpoch); err != nil {
		return err
	}

	now := e.now()
	handoff := e.nextSampleMillis
	estimatedMillis := e.estimatedPlaybackMillisLocked(now)
	leadMillis := handoff - estimatedMillis
	if leadMillis < 0 {
		leadMillis = 0
	}
	recentLatency := e.recentCommandLatencyMillisLocked()
	desired := e.plan.Target
	if target.Vibration == nil {
		target.Vibration = desired.Vibration
	}
	if target.Vibration != nil {
		if err := target.Vibration.Validate(); err != nil {
			return err
		}
	}
	target.VibrationOnly = desired.VibrationOnly
	if target.Tempo == nil {
		target.Tempo = desired.Tempo
	}
	target.TempoOnly = desired.TempoOnly
	if target.Tempo != nil && e.tempoOutput {
		if err := validateRunTempo(*target.Tempo, target.TempoOnly); err != nil {
			return err
		}
	}
	previousSettings := e.settings
	previous, previousTransition := e.editPathLocked(estimatedMillis)
	current := sampleMotionPath(previous, previousTransition, estimatedMillis)
	handoffPosition := sampleMotionPath(previous, previousTransition, handoff).PositionPercent
	handoffDirection := motionPathDirection(previous, previousTransition, handoff)
	handoffVelocity := (sampleMotionPath(previous, previousTransition, handoff+25).PositionPercent -
		sampleMotionPath(previous, previousTransition, handoff-25).PositionPercent) * 20
	e.generation++
	next := previous.retargetFromState(
		e.planIDLocked(), target, e.settings, handoff,
		handoffPosition, handoffDirection, handoffVelocity, now,
	)
	if err := next.compilationError(); err != nil {
		e.lastError = err.Error()
		return err
	}
	bridgeInserted := e.installEditLocked(previous, previousTransition, &next, handoff, estimatedMillis)
	if target.Source == "edge" {
		e.awaitEdgeFrameLocked(handoff)
	}
	if target.Vibration != nil && (e.vibration == nil || e.vibration.spec != *target.Vibration) {
		e.setVibrationLocked(*target.Vibration, estimatedMillis)
	}
	if e.tempoOutput && target.Tempo != nil && (e.tempo == nil || !e.tempo.spec.Equal(*target.Tempo)) {
		e.setTempoLocked(*target.Tempo, estimatedMillis, e.tempoLevelLocked(estimatedMillis))
	}
	e.traceRetargetLocked(reason, previous, previousSettings, next, e.settings, current, handoff, leadMillis, recentLatency, bridgeInserted, "")
	return nil
}

func (e *Engine) refreshSettings(runEpoch uint64, settings config.MotionSettings, reason string) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.validateRunLocked(runEpoch); err != nil {
		return false, err
	}

	settings = normalizeMotionSettings(settings)
	now := e.now()
	handoff := e.nextSampleMillis
	estimatedMillis := e.estimatedPlaybackMillisLocked(now)
	leadMillis := handoff - estimatedMillis
	if leadMillis < 0 {
		leadMillis = 0
	}
	recentLatency := e.recentCommandLatencyMillisLocked()
	previousSettings := e.settings
	previous, previousTransition := e.editPathLocked(estimatedMillis)
	current := sampleMotionPath(previous, previousTransition, estimatedMillis)
	target := NormalizeTarget(e.plan.Target, settings)
	e.generation++
	next := previous.Retarget(e.planIDLocked(), target, settings, handoff, now)
	if err := next.compilationError(); err != nil {
		e.lastError = err.Error()
		return false, err
	}
	e.settings = settings
	next.PhasePreserved = true
	bridgeInserted := e.installEditLocked(previous, previousTransition, &next, handoff, estimatedMillis)
	e.traceRetargetLocked(reason, previous, previousSettings, next, e.settings, current, handoff, leadMillis, recentLatency, bridgeInserted, "")
	return true, nil
}

// awaitEdgeFrameLocked waits for an acknowledged frame that reaches the
// first Edge stroke. A join can wait for the current stroke or an earlier
// join, so that can be later than the handoff.
func (e *Engine) awaitEdgeFrameLocked(handoff int64) {
	start := handoff
	if e.transition != nil && e.transition.stroke != nil {
		start = max(start, e.transition.strokeStartMillis)
	}
	e.edgeFrameAccepted, e.edgeHandoffMillis = false, start
}

// startLoop launches the dispatch goroutine on the context whose cancel was
// installed by begin/beginResume. If a concurrent Stop/Pause flipped running
// false during setup, that stop already cancelled loopCtx and cleared the
// handles, so there is nothing to launch.
func (e *Engine) startLoop(loopCtx context.Context, runEpoch uint64) bool {
	done := make(chan struct{})
	e.mu.Lock()
	if e.validateRunLocked(runEpoch) != nil {
		e.mu.Unlock()
		return false
	}
	e.starting = false
	e.done = done
	e.mu.Unlock()

	go func() {
		defer close(done)
		e.runLoop(loopCtx, runEpoch)
	}()
	return true
}

func (e *Engine) runLoop(ctx context.Context, runEpoch uint64) {
	ctx = context.WithValue(ctx, loopRecoveryContextKey{}, true)
	ticker := time.NewTicker(e.dispatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if e.completeProgramIfNeeded(ctx, runEpoch) {
				return
			}
			if !e.continueAfterDispatch(runEpoch, e.dispatchIfLeadNeeded(ctx, runEpoch, "append_points")) {
				return
			}
			if !e.continueAfterDispatch(runEpoch, e.dispatchVibrationIfNeeded(ctx, runEpoch)) {
				return
			}
			if !e.continueAfterDispatch(runEpoch, e.dispatchTempoIfNeeded(ctx, runEpoch)) {
				return
			}
		}
	}
}

// completeProgramIfNeeded ends finite content through the engine-owned stop
// path. Repeating patterns never enter this branch.
func (e *Engine) completeProgramIfNeeded(ctx context.Context, runEpoch uint64) bool {
	e.mu.Lock()
	playbackMillis := e.estimatedPlaybackMillisLocked(e.now())
	if e.validateRunLocked(runEpoch) != nil || e.plan.Loop || !e.plan.CompleteAt(playbackMillis) {
		e.mu.Unlock()
		return false
	}
	e.captureCurrentSampleLocked(playbackMillis)
	e.running = false
	e.starting = false
	e.completing = true
	e.stopBarriers++
	cancel := e.cancel
	e.cancel = nil
	e.runCtx = nil
	e.frozenPhase = 1
	e.runMillisAccum = 0
	e.traceStateLocked("program_completed", "finite_content=true")
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	e.commandMu.Lock()
	stopCommand := transport.StopCommand{Reason: "program_completed"}
	stopCtx, stopCancel := detachedStopContext(ctx)
	result, err := e.transport.Stop(stopCtx, stopCommand)
	stopCancel()
	e.recordTransportResult("program_completed", nil, transport.Command{Kind: transport.CommandKindStop, Stop: &stopCommand}, result, err)
	e.finishStopped(result, err)
	e.mu.Lock()
	e.completing = false
	e.cancel = nil
	e.runCtx = nil
	e.done = nil
	e.endStopBarrierLocked()
	e.mu.Unlock()
	e.commandMu.Unlock()
	return true
}

func (e *Engine) stopLoopLocked() (context.CancelFunc, <-chan struct{}, bool) {
	if e.completing {
		return func() {}, e.done, true
	}
	if !e.running {
		// Recovery clears running before the loop goroutine finishes stopping
		// and archiving its fault. Keep waiting on done until the loop exits.
		if e.done != nil {
			return func() {}, e.done, true
		}
		return func() {}, nil, false
	}
	playbackMillis := e.estimatedPlaybackMillisLocked(e.now())
	e.frozenPhase = e.plan.PhaseAt(playbackMillis)
	e.captureCurrentSampleLocked(playbackMillis)
	e.running = false
	e.starting = false
	cancel := e.cancel
	done := e.done
	e.cancel = nil
	e.runCtx = nil
	e.done = nil
	if cancel == nil {
		cancel = func() {}
	}
	return cancel, done, true
}

func (e *Engine) endStopBarrierLocked() {
	if e.stopBarriers > 0 {
		e.stopBarriers--
	}
}

func (e *Engine) ensureLeadBuffer(ctx context.Context, runEpoch uint64, reason string) error {
	for range 64 {
		if err := e.ensurePlaybackHealthy(ctx, runEpoch, reason); err != nil {
			return err
		}
		needsLead := false
		var requiredTail int64
		var dispatchTail int64
		e.mu.Lock()
		if e.validateRunLocked(runEpoch) == nil {
			requiredTail = e.estimatedPlaybackMillisLocked(e.now()) + e.leadMillisLocked()
			needsLead = e.bufferedTailMillisLocked() < requiredTail
			if needsLead && e.plan.Target.Media != nil {
				dispatchTail = requiredTail
			}
		} else {
			e.mu.Unlock()
			return errRunInvalidated
		}
		e.mu.Unlock()
		if !needsLead {
			return nil
		}
		if err := e.dispatchThrough(ctx, runEpoch, reason, dispatchTail); err != nil {
			return err
		}
	}
	return errors.New("motion retarget could not build enough lead buffer")
}

func (e *Engine) ensurePlaybackHealthy(ctx context.Context, runEpoch uint64, reason string) error {
	e.mu.Lock()
	if err := e.validateRunLocked(runEpoch); err != nil {
		e.mu.Unlock()
		return err
	}
	starting := e.starting
	resumable := e.resumesThroughStarvationLocked()
	e.mu.Unlock()
	diagnostics := e.transport.Diagnostics()
	state := strings.ToLower(strings.TrimSpace(diagnostics.PlaybackState))
	if starting && (state == "not_initialized" || state == "stopped") {
		return nil
	}
	if resumable && playbackStateIsStarvation(state) {
		return e.continueThroughStarvation(ctx, runEpoch, reason, diagnostics.PlaybackState)
	}
	if !playbackStateNeedsRecovery(state) {
		if resumable {
			e.endStarvationEpisode(runEpoch)
		}
		return nil
	}
	message := fmt.Sprintf("motion recovery stopped active stream after playback state %q during %s", diagnostics.PlaybackState, reason)
	if diagnostics.LastError != "" && diagnostics.LastError != "redacted" {
		message += ": " + diagnostics.LastError
	}
	kind := playbackFaultKind(state)
	if diagnostics.VibratorDisconnected {
		kind = FaultVibratorDisconnected
	}
	return e.stopForRecovery(ctx, runEpoch, "recovery_"+reason, kind, message)
}

// stopForRecovery halts the active stream when playback goes unhealthy. It is
// reachable from the dispatch loop goroutine itself (runLoop ->
// dispatchIfLeadNeeded -> ensurePlaybackHealthy), so loop-originated recovery
// must not wait on the loop's own done channel. Request-originated recovery can
// wait to drain an in-flight append before sending the safety stop. kind is one
// of the Fault constants and names the cause for the UI.
func (e *Engine) stopForRecovery(ctx context.Context, runEpoch uint64, reason, kind, message string) error {
	recovery, err := e.prepareRecovery(runEpoch, kind, message)
	if err != nil {
		return err
	}
	return e.finishRecovery(ctx, reason, message, recovery)
}

type recoveryState struct {
	cancel context.CancelFunc
	done   <-chan struct{}
}

func (e *Engine) prepareRecovery(runEpoch uint64, kind, message string) (recoveryState, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.validateRunLocked(runEpoch) != nil {
		return recoveryState{}, errRunInvalidated
	}
	e.stopBarriers++
	recovery := recoveryState{cancel: e.cancel, done: e.done}
	now := e.now()
	playbackMillis := e.estimatedPlaybackMillisLocked(now)
	e.frozenPhase = e.plan.PhaseAt(playbackMillis)
	e.captureCurrentSampleLocked(playbackMillis)
	e.fault = &Fault{Kind: kind, At: now.UTC().Format(time.RFC3339Nano), RunMillis: e.runMillisAccum + playbackMillis}
	e.running = false
	e.starting = false
	e.cancel = nil
	e.runCtx = nil
	e.lastError = message
	return recovery, nil
}

func (e *Engine) finishRecovery(ctx context.Context, reason string, message string, recovery recoveryState) error {
	if recovery.cancel != nil {
		recovery.cancel()
		if !recoveryFromLoop(ctx) {
			waitForLoop(recovery.done)
		}
	}
	// Cancelling the loop above also cancels ctx when recovery is reached from
	// the dispatch loop. The safety stop must still go out, so send it on a
	// context detached from that cancellation (a cancelled ctx would abort the
	// stop on the real Cloud/Bluetooth transports).
	stopCtx, stopCancel := detachedStopContext(ctx)
	e.commandMu.Lock()
	stopCommand := transport.StopCommand{Reason: reason, Fault: true}
	result, err := e.transport.Stop(stopCtx, stopCommand)
	stopCancel()
	e.recordTransportResultWithAnnotation(reason, nil, transport.Command{
		Kind: transport.CommandKindStop,
		Stop: &stopCommand,
	}, result, err, "recovery="+message)
	cause := errors.Join(errors.New(message), err)
	e.finishStopped(result, cause)
	e.mu.Lock()
	e.endStopBarrierLocked()
	var fault *Fault
	if e.fault != nil {
		copied := *e.fault
		fault = &copied
	}
	firstTraceSequence := e.traceStartSequence
	e.mu.Unlock()
	e.commandMu.Unlock()
	if e.archiveFault != nil && fault != nil && firstTraceSequence > 0 {
		e.archiveFault(*fault, firstTraceSequence)
	}
	return cause
}

// resetRunFaultsLocked forgets the previous run's startup recovery, fault and
// starvation history when a new run or resume begins.
func (e *Engine) resetRunFaultsLocked() {
	e.startupRecovery = nil
	e.starvingSince = time.Time{}
	e.starvationEpisodes = nil
	e.fault = nil
}

func recoveryFromLoop(ctx context.Context) bool {
	fromLoop, _ := ctx.Value(loopRecoveryContextKey{}).(bool)
	return fromLoop
}

func detachedStopContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return context.WithTimeout(context.Background(), defaultStopTimeout)
	}
	base := context.WithoutCancel(ctx)
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) > 0 {
		return context.WithDeadline(base, deadline)
	}
	return context.WithTimeout(base, defaultStopTimeout)
}

func (e *Engine) estimatedPlaybackMillisLocked(now time.Time) int64 {
	if e.startedAt.IsZero() {
		return 0
	}
	elapsed := now.Sub(e.startedAt).Milliseconds()
	if elapsed < 0 {
		return 0
	}
	return elapsed
}

func (e *Engine) captureCurrentSampleLocked(streamMillis int64) {
	if e.plan.ID == "" {
		e.currentSample = nil
		return
	}
	sample := sampleMotionPath(e.plan, e.transition, streamMillis)
	e.currentSample = &sample
}

func (e *Engine) alignPlaybackStart(runEpoch uint64) {
	provider, ok := e.transport.(transport.PlaybackStartTimeProvider)
	if !ok {
		return
	}
	startedAt := provider.PlaybackStartTime()
	if startedAt.IsZero() {
		return
	}
	e.mu.Lock()
	if e.validateRunLocked(runEpoch) == nil {
		e.startedAt = startedAt
	}
	e.mu.Unlock()
}

func (e *Engine) leadMillisLocked() int64 {
	// The dispatch loop may notice a low buffer as much as one tick late, and
	// the append still has to cross the owner before the new points are usable.
	// Keep the safety padding as accepted-buffer margin after accounting for
	// both costs rather than spending almost all of it on the polling interval.
	lead := e.recentCommandLatencyMillisLocked() + leadSafetyPaddingMillis + e.dispatchInterval.Milliseconds()
	if lead < minLeadMillis {
		lead = minLeadMillis
	}
	if lead > maxLeadMillis {
		lead = maxLeadMillis
	}
	if minimum := e.selectedMinimumBufferedLeadMillisLocked(); lead < minimum {
		lead = minimum
	}
	return lead
}

func (e *Engine) selectedMinimumBufferedLeadMillisLocked() int64 {
	if e.plan.Target.Media != nil && e.minimumMediaBufferedLeadMillis > 0 {
		return e.minimumMediaBufferedLeadMillis
	}
	return e.minimumBufferedLeadMillis
}

func (e *Engine) bufferedTailMillisLocked() int64 {
	if e.lastSample == nil {
		return 0
	}
	return e.lastSample.TimeMillis
}

func (e *Engine) recentCommandLatencyMillisLocked() int64 {
	var recent int64
	for _, latency := range e.latencyMillis {
		if latency > recent {
			recent = latency
		}
	}
	return recent
}

func waitForLoop(done <-chan struct{}) {
	if done != nil {
		<-done
	}
}

// A linked run reports the devices that still play, so "away" reaches the
// engine only when the absent vibrator is all it has. Nothing goes on without
// it, and waiting would let it start again by itself (ADR 0081).
func playbackStateNeedsRecovery(state string) bool {
	state = strings.ToLower(strings.TrimSpace(state))
	switch state {
	case transport.PlaybackStateAway, "not_initialized", "stopped", "paused", "starved", "starving", "rejected", "stale", "hsp_paused_on_starving", "hsp_starving", "hsp_state_paused", "hsp_state_starving":
		return true
	default:
		return false
	}
}

func (e *Engine) applyDefaults() {
	if e.now == nil {
		e.now = time.Now
	}
	if e.chunkSize <= 0 {
		e.chunkSize = defaultChunkSize
	}
	if e.dispatchInterval <= 0 {
		e.dispatchInterval = defaultDispatchInterval
	}
	if e.sampleInterval <= 0 {
		e.sampleInterval = defaultSampleInterval
	} else if e.sampleInterval < time.Millisecond {
		e.sampleInterval = time.Millisecond
	}
	if e.streamIDPrefix == "" {
		e.streamIDPrefix = defaultStreamPrefix
	}
}

package modes

import (
	"context"
	"errors"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// EdgeInput describes the mechanical state after an immediate holding override.
// Only the normal mode loop may schedule its automatic return.
type EdgeInput struct {
	Autonomous     bool                    `json:"-"`
	PaceSession    string                  `json:"-"`
	PaceFeedback   []motion.EdgePaceSample `json:"-"`
	NextNote       *EdgeNote               `json:"-"`
	ScopedFeedback bool                    `json:"-"`
	ChatSessionID  string                  `json:"-"`
	AfterSeq       int64                   `json:"-"`
	PressedAt      time.Time               `json:"-"`
	TempoOnly      bool                    `json:"tempo_only,omitempty"`
	PreviousSpeed  int                     `json:"previous_speed_percent"`
	HoldingSpeed   int                     `json:"holding_speed_percent"`
	SpeedMin       int                     `json:"speed_min_percent"`
	SpeedMax       int                     `json:"resume_speed_max_percent"`
	RangeMin       int                     `json:"holding_range_min_percent"`
	RangeMax       int                     `json:"holding_range_max_percent"`
}

// EdgeDecision chooses a bounded duration and return, never raw device commands.
type EdgeDecision struct {
	HoldSeconds int    `json:"hold_seconds"`
	ResumeSpeed int    `json:"resume_speed_percent"`
	ResumeStyle string `json:"resume_style"`
}

// Validate rejects incomplete or unsafe model decisions.
func (d EdgeDecision) Validate(input EdgeInput) error {
	if d.HoldSeconds < 8 || d.HoldSeconds > 180 || d.ResumeSpeed < input.SpeedMin || d.ResumeSpeed > input.SpeedMax || (d.ResumeStyle != "previous" && d.ResumeStyle != "gentle") {
		return errors.New("holding plan is outside its permitted duration, pace or return style")
	}
	return nil
}

// EdgeStatus is the backend-owned holding control snapshot.
type EdgeStatus struct {
	ID              string    `json:"id,omitempty"`
	HoldingPace     int       `json:"holding_pace,omitempty"`
	PreviousPace    int       `json:"previous_pace,omitempty"`
	MinimumPace     int       `json:"min_pace,omitempty"`
	MaximumPace     int       `json:"max_pace,omitempty"`
	TempoOnly       bool      `json:"tempo_only,omitempty"`
	ChatSessionID   string    `json:"-"`
	PressedAt       time.Time `json:"-"`
	Active          bool      `json:"active"`
	Phase           string    `json:"phase"`
	Automatic       bool      `json:"automatic"`
	ResumeAt        string    `json:"resume_at,omitempty"`
	ResumeInSeconds int       `json:"resume_in_seconds,omitempty"`
	Message         string    `json:"message,omitempty"`
}

type edgeState struct {
	buttonCancel   context.CancelFunc
	buttonActivity uint64
	remaining      time.Duration
	turnID         uint64
	editing        bool
	status         EdgeStatus
	previous       motion.MotionTarget
	holding        motion.MotionTarget
	planID         string
	input          EdgeInput
	decision       *EdgeDecision
	resumeAt       time.Time
	applied        bool
	keepalive      bool
	chatVersion    uint64
}

type guardedEdgeEngine interface {
	Engine
	ApplyTargetIfCurrent(context.Context, motion.MotionTarget, string, string) (motion.ActiveMotionState, error)
}

// ActivateEdge does no model work and never starts a stopped or paused device.
// The plan-ID guard and engine Stop generation protect the physical handoff.
func (m *Manager) ActivateEdge(ctx context.Context) (Status, error) {
	return m.ActivateChatEdge(ctx, "", 0)
}

// ActivateChatEdge binds observations to the conversation active at the press.
func (m *Manager) ActivateChatEdge(ctx context.Context, sessionID string, afterSeq int64) (Status, error) {
	return m.ActivateScopedEdge(ctx, sessionID, afterSeq, false)
}

// ActivateScopedEdge consumes an explicit next-press note only after a fresh
// hold has been accepted. Repeated presses only latch the existing hold.
func (m *Manager) ActivateScopedEdge(ctx context.Context, sessionID string, afterSeq int64, scoped bool) (Status, error) {
	m.userControlMu.Lock()
	defer m.userControlMu.Unlock()
	return m.activateEdgeLocked(ctx, sessionID, afterSeq, scoped, nil)
}

// EnterEdgeFromChat performs the button action against the motion that the
// answering model saw, without interrupting its own accepted reply.
func (m *Manager) EnterEdgeFromChat(ctx context.Context, t *EdgeTurn, seq int64, scoped bool) (Status, error) {
	if t.Autonomous() {
		// A mode switch holds this lock while it drains the calling loop.
		if !m.userControlMu.TryLock() {
			return m.Status(), ErrEdgeChanged
		}
	} else {
		m.userControlMu.Lock()
	}
	defer m.userControlMu.Unlock()
	m.mu.Lock()
	valid := m.validEdgeTurnLocked(t) && t.State == "ordinary" && m.edge == nil
	m.mu.Unlock()
	if !valid {
		return m.Status(), ErrEdgeChanged
	}
	return m.activateEdgeLocked(ctx, t.session, seq, scoped, t)
}

func (m *Manager) activateEdgeLocked(ctx context.Context, sessionID string, afterSeq int64, scoped bool, turn *EdgeTurn) (Status, error) {
	if err := ctx.Err(); err != nil {
		return m.Status(), err
	}
	m.reconcileEdge()
	engine, ok := m.options.Current().(guardedEdgeEngine)
	if !ok {
		return m.Status(), errors.New("start motion before using Edge")
	}
	before := engine.Snapshot()
	if turn != nil && before.PlanID != turn.PlanID {
		return m.Status(), ErrEdgeChanged
	}
	if !before.AllowsMovingHold() {
		return m.Status(), motion.ErrEdgeUnavailable
	}
	if repeated, err := m.latchActiveEdge(ctx, before.PlanID); repeated {
		if err == nil && m.options.EdgeAdmitted != nil {
			m.options.EdgeAdmitted()
		}
		return m.Status(), err
	}
	// Pressed during a brief change, Edge returns to what that change
	// interrupted, not to the accent.
	before.Target = m.interruptedTarget(before.Target)
	autonomous := turn.Autonomous()
	holding, input, err := m.holdingEntry(ctx, before, sessionID, scoped && !autonomous)
	if autonomous {
		input.Autonomous = true
		input.ScopedFeedback = true
	}
	if err != nil {
		return m.Status(), err
	}
	e, generation, err := m.reserveMovingHold(ctx, before.Target, holding, input, sessionID, afterSeq, turn)
	if err != nil {
		return m.Status(), err
	}
	if turn == nil && m.options.EdgeAdmitted != nil {
		m.options.EdgeAdmitted()
	}
	state, err := engine.ApplyTargetIfCurrent(ctx, holding, "edge_hold", before.PlanID)
	if err != nil {
		state = engine.Snapshot()
	}
	if err == nil && m.options.EdgeApplied != nil {
		m.options.EdgeApplied(ctx, e.input)
	}
	m.mu.Lock()
	if m.edge == e {
		m.finishEdgeApplyLocked(ctx, e, before.PlanID, generation, state, err)
	}
	m.mu.Unlock()
	return m.Status(), err
}

func (m *Manager) reserveMovingHold(ctx context.Context, previous, holding motion.MotionTarget, input EdgeInput, sessionID string, afterSeq int64, turn *EdgeTurn) (*edgeState, uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if m.user.paused || (turn != nil && !m.validEdgeTurnLocked(turn)) {
		return nil, 0, errors.New("a hold or pause is already active")
	}
	m.loop.generation++
	generation := m.loop.generation
	m.recordAutonomousEdgeStepLocked(turn)
	if !turn.Autonomous() {
		m.cancelOperationLocked()
	}
	keepalive := m.chat.keepalive
	m.chat.pending, m.chat.keepalive = false, false
	m.chat.version++
	m.motion.pending, m.motion.swayPoints, m.motion.comeback = nil, nil, nil
	m.motion.deadline, m.motion.planAt = time.Time{}, time.Time{}
	m.speech.deadline, m.speech.waitingID = time.Time{}, ""
	automatic := m.loop.mode == ModeAutopilot && m.options.DecideEdge != nil
	e := &edgeState{status: EdgeStatus{Active: true, Phase: "applying", Automatic: automatic}, previous: cloneTarget(previous), holding: holding, keepalive: keepalive, chatVersion: m.chat.version}
	e.input = input
	e.input.ChatSessionID, e.input.AfterSeq, e.input.PressedAt = sessionID, afterSeq, m.options.Now()
	e.status.ChatSessionID, e.status.PressedAt = sessionID, e.input.PressedAt
	e.status.ID = e.input.PressedAt.UTC().Format(time.RFC3339Nano)
	e.status.HoldingPace, e.status.PreviousPace = input.HoldingSpeed, input.PreviousSpeed
	e.status.MinimumPace, e.status.MaximumPace, e.status.TempoOnly = input.SpeedMin, input.SpeedMax, input.TempoOnly
	m.edge = e
	m.events.decisionSource = "edge_hold"
	return e, generation, nil
}

func (m *Manager) holdingEntry(ctx context.Context, before motion.ActiveMotionState, session string, scoped bool) (motion.MotionTarget, EdgeInput, error) {
	settings := m.options.Settings()
	holding, err := motion.HoldingTarget(before, settings)
	if err != nil {
		return holding, EdgeInput{}, err
	}
	in := edgeInput(before, holding, settings.SpeedMinPercent, settings.SpeedMaxPercent)
	in.ScopedFeedback = scoped
	entry := in.HoldingSpeed
	if m.options.EdgePaceHistory != nil {
		in.PaceSession, in.PaceFeedback = m.options.EdgePaceHistory(ctx, session, in.TempoOnly)
		entry = motion.SuggestedEdgeEntry(entry, in.PaceFeedback)
	}
	if scoped {
		in.NextNote = m.EdgeNote(session)
	}
	if n := in.NextNote; n != nil && n.EntryPace > 0 {
		entry = n.EntryPace
	}
	if entry != in.HoldingSpeed {
		holding, err = motion.FitHoldingEntry(holding, max(in.SpeedMin, min(in.SpeedMax, entry)), settings, before.Perceptual)
		if err == nil {
			in.HoldingSpeed = holding.SpeedPercent
			if holding.TempoOnly {
				in.HoldingSpeed = holding.Tempo.LevelPercent
			} else if holding.Flow != nil {
				// A quicker entry can choose a wider band.
				in.RangeMin, in.RangeMax = holding.Flow.MinPercent, holding.Flow.MaxPercent
			}
		}
	}
	return holding, in, err
}

func (m *Manager) finishEdgeApplyLocked(ctx context.Context, e *edgeState, previousPlan string, generation uint64, state motion.ActiveMotionState, err error) {
	if err != nil {
		if state.Running && state.Target.Source == "edge" && state.PlanID != previousPlan {
			e.applied, e.planID = true, state.PlanID
			m.suspendEdgeLocked("Holding until you choose Return.")
			return
		}
		m.edge = nil
		if m.loop.generation != generation || m.chat.version != e.chatVersion {
			return
		}
		if !state.Running && !state.Paused {
			m.user.stopped = true
			m.chat.target, m.chat.keepalive = nil, false
		} else if state.Running && state.PlanID == previousPlan && !m.user.stopped {
			if motion.TargetSuperseded(err) || (ctx.Err() != nil && errors.Is(err, ctx.Err())) {
				m.chat.keepalive = e.keepalive
			} else {
				// Unconfirmed delivery cannot authorize a later recovery Start.
				m.user.stopped = true
				m.chat.target, m.chat.keepalive = nil, false
			}
		}
		return
	}
	e.applied, e.planID = true, state.PlanID
	m.edgeSession = e.input.ChatSessionID
	if e.input.NextNote != nil {
		m.nextEdgeNote = nil
	}
	e.status.ID = state.PlanID
	e.status.Phase = "holding"
	if m.loop.generation != generation {
		m.suspendEdgeLocked("The session changed. Resume when ready.")
	} else if e.status.Automatic {
		e.status.Phase = "planning"
	}
}

// A second press on the same running hold revokes its automatic Return.
func (m *Manager) latchActiveEdge(ctx context.Context, planID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.edge == nil || !m.edge.status.Active {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if m.user.paused || m.edge.planID != planID {
		return true, motion.ErrEdgeUnavailable
	}
	m.loop.generation++
	m.cancelOperationLocked()
	m.suspendEdgeLocked("Holding until you choose Return.")
	return true, nil
}

// suspendEdgeLocked preserves the gentle motion but revokes automatic return
// whenever a newer user intent or configuration invalidates its assumptions.
func (m *Manager) suspendEdgeLocked(message string) {
	if m.edge == nil {
		return
	}
	m.cancelEdgeButtonLocked()
	m.edge.status.Automatic = false
	m.edge.turnID, m.edge.remaining = 0, 0
	m.edge.status.Phase, m.edge.status.Message = "holding", message
	m.edge.resumeAt, m.edge.status.ResumeAt = time.Time{}, ""
}

// tickEdge consumes the ordinary scheduler tick while the override is active.
// No recovery Start is permitted after a transport failure in a holding session.
func (m *Manager) tickEdge(ctx context.Context) bool {
	m.reconcileEdge()
	m.mu.Lock()
	e := m.edge
	if e == nil {
		m.mu.Unlock()
		return false
	}
	generation := m.loop.generation
	m.mu.Unlock()
	engine := m.options.Current()
	if engine == nil {
		m.mu.Lock()
		if m.edge == e {
			m.edge = nil
			m.user.stopped = true
			m.chat.keepalive = false
		}
		m.mu.Unlock()
		return true
	}
	state := engine.Snapshot()
	m.mu.Lock()
	if m.edge != e {
		m.mu.Unlock()
		return true
	}
	if !e.applied || e.editing || e.status.Phase == "clarifying" || state.Paused || m.user.paused || m.chat.pending || m.chat.activity {
		m.mu.Unlock()
		return true
	}
	automatic, decision, resumeAt := e.status.Automatic, e.decision, e.resumeAt
	m.mu.Unlock()
	if !automatic {
		return true
	}
	if decision == nil {
		m.planEdgeReturn(ctx, e, generation)
		return true
	}
	if !m.options.Now().Before(resumeAt) {
		_, _ = m.resumeEdge(ctx, e, generation, true)
	}
	return true
}

func (m *Manager) planEdgeReturn(ctx context.Context, e *edgeState, generation uint64) {
	operation, finish, ok := m.beginModeOperation(ctx, ModeAutopilot, generation, 0, true)
	if !ok {
		return
	}
	defer finish()
	bounded, cancel := context.WithTimeout(operation, 25*time.Second)
	defer cancel()
	// A button can cancel the first proposal and retune the same hold while
	// inference is outstanding. Keep the entry observation immutable and use
	// the latest accepted target and same-chat feedback for the replacement.
	m.mu.Lock()
	input := e.input
	input.HoldingSpeed, input.PreviousSpeed = e.status.HoldingPace, e.status.PreviousPace
	input.SpeedMin, input.SpeedMax = e.status.MinimumPace, e.status.MaximumPace
	retuned := e.planID != e.status.ID
	m.mu.Unlock()
	if retuned && input.PaceSession != "" && m.options.EdgePaceHistory != nil {
		_, recent := m.options.EdgePaceHistory(bounded, input.PaceSession, input.TempoOnly)
		if len(recent) > 0 {
			input.PaceFeedback = recent
		}
	}
	plan, err := m.options.DecideEdge(bounded, input)
	if err == nil {
		err = plan.Validate(input)
	}
	accepted := false
	m.mu.Lock()
	if m.edge == e && m.loop.generation == generation && operation.Err() == nil && e.status.Automatic {
		if err != nil {
			m.suspendEdgeLocked("Autopilot could not plan the return. Resume when ready.")
		} else {
			e.decision = &plan
			e.resumeAt = m.options.Now().Add(time.Duration(plan.HoldSeconds) * time.Second)
			e.status.Phase, e.status.ResumeAt = "holding", e.resumeAt.UTC().Format(time.RFC3339Nano)
			accepted = true
		}
	}
	m.mu.Unlock()
	if accepted {
		if m.options.EdgePlanned != nil {
			m.options.EdgePlanned(operation, input, plan)
		}
		m.trace(ModeAutopilot, "edge_return_planned", &diagnostics.MotionTracePlanner{Mode: ModeAutopilot, Event: "edge_return_planned", SpeedPercent: plan.ResumeSpeed, DurationMillis: int64(plan.HoldSeconds) * 1000}, plan.ResumeStyle)
	} else if err != nil && operation.Err() == nil {
		m.trace(ModeAutopilot, "edge_return_unavailable", nil, "gentle hold retained; manual return required")
	}
}

// ResumeEdge returns to the saved motion without starting a stopped device.
func (m *Manager) ResumeEdge(ctx context.Context) (Status, error) {
	return m.ResumeEdgeFor(ctx, "")
}

// ResumeEdgeFor returns only the hold identified by the displayed control.
func (m *Manager) ResumeEdgeFor(ctx context.Context, id string) (Status, error) {
	m.userControlMu.Lock()
	defer m.userControlMu.Unlock()
	m.mu.Lock()
	e, generation := m.edge, m.loop.generation
	valid := e != nil && e.applied && !m.user.paused && (id == "" || id == e.status.ID) && ctx.Err() == nil
	m.mu.Unlock()
	if !valid {
		return m.Status(), ErrEdgeChanged
	}
	if m.options.EdgeAdmitted != nil {
		m.options.EdgeAdmitted()
	}
	return m.resumeEdgeLocked(ctx, e, generation, false)
}

func (m *Manager) resumeEdge(ctx context.Context, expected *edgeState, generation uint64, automatic bool) (Status, error) {
	if automatic {
		if !m.userControlMu.TryLock() {
			return m.Status(), nil
		}
	} else {
		m.userControlMu.Lock()
	}
	defer m.userControlMu.Unlock()
	return m.resumeEdgeLocked(ctx, expected, generation, automatic)
}

func (m *Manager) resumeEdgeLocked(ctx context.Context, expected *edgeState, generation uint64, automatic bool) (Status, error) {
	m.mu.Lock()
	if expected == nil || m.edge != expected || generation != m.loop.generation || !expected.applied || m.user.paused || (automatic && !expected.status.Automatic) {
		m.mu.Unlock()
		return m.Status(), errors.New("the holding session changed; use the current controls")
	}
	e := m.edge
	target := edgeReturnTarget(e, automatic)
	m.loop.generation++
	resumeGeneration := m.loop.generation
	m.cancelOperationLocked()
	operation, cancel := context.WithCancel(ctx)
	m.loop.operationID++
	operationID := m.loop.operationID
	m.loop.operationCancel = cancel
	planID := e.planID
	m.suspendEdgeLocked("")
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		if m.loop.operationID == operationID {
			m.loop.operationCancel = nil
		}
		m.mu.Unlock()
	}()
	engine, ok := m.options.Current().(guardedEdgeEngine)
	if !ok {
		return m.Status(), errors.New("motion is no longer available")
	}
	state, err := engine.ApplyTargetIfCurrent(operation, target, "edge_resume", planID)
	m.mu.Lock()
	returned := m.edge == e && err == nil
	if m.edge == e {
		if err == nil {
			m.edge = nil
			if m.loop.generation == resumeGeneration {
				m.adoptEdgeReturnLocked(e, state)
			}
		} else {
			m.suspendEdgeLocked("The return could not be applied. Motion was not restarted.")
		}
	}
	m.mu.Unlock()
	if returned {
		event := "edge_returned_manually"
		if automatic {
			event = "edge_returned_automatically"
		}
		pace := target.SpeedPercent
		if target.TempoOnly && target.Tempo != nil {
			pace = target.Tempo.LevelPercent
		}
		m.trace(ModeAutopilot, event, &diagnostics.MotionTracePlanner{Mode: ModeAutopilot, Event: event, SpeedPercent: pace, DurationMillis: m.options.Now().Sub(e.input.PressedAt).Milliseconds()}, "")
	}
	return m.Status(), err
}

func edgeReturnTarget(e *edgeState, automatic bool) motion.MotionTarget {
	target := cloneTarget(e.previous)
	if target.TempoOnly {
		if automatic && e.decision.ResumeStyle == "gentle" {
			target = cloneTarget(e.holding)
			target.Tempo = &motion.TempoSpec{Mode: motion.TempoModeSteady, LevelPercent: e.decision.ResumeSpeed}
		}
		if automatic {
			target.Source, target.Label = ModeAutopilot, "Autopilot"
		}
		return target
	}
	if automatic {
		if e.decision.ResumeStyle == "gentle" {
			target = cloneTarget(e.holding)
		}
		// Steps and specialised scores carry their own pace. Do not pretend a
		// scalar edit slows them: use the known gentle curve for this return.
		if target.Flow != nil && (len(target.Flow.Steps) > 0 || target.Flow.Freestyle != nil || target.Flow.Strokes != nil) {
			target = cloneTarget(e.holding)
		}
		target.SpeedPercent = e.decision.ResumeSpeed
		target.Source, target.Label = ModeAutopilot, "Autopilot"
	}
	return target
}

func edgeInput(before motion.ActiveMotionState, holding motion.MotionTarget, speedMin, speedMax int) EdgeInput {
	if holding.TempoOnly {
		previous := max(1, min(100, int(before.Tempo.LevelPercent)))
		return EdgeInput{TempoOnly: true, PreviousSpeed: previous, HoldingSpeed: holding.Tempo.LevelPercent, SpeedMin: 1, SpeedMax: previous}
	}
	return EdgeInput{PreviousSpeed: before.Target.SpeedPercent, HoldingSpeed: holding.SpeedPercent,
		SpeedMin: speedMin, SpeedMax: min(before.Target.SpeedPercent, speedMax),
		RangeMin: holding.Flow.MinPercent, RangeMax: holding.Flow.MaxPercent}
}

func (m *Manager) adoptEdgeReturnLocked(e *edgeState, state motion.ActiveMotionState) {
	copied := cloneTarget(state.Target)
	segment, pattern, adoptable := segmentFromMotionTarget(copied, 0)
	m.chat.target, m.chat.keepalive = &copied, adoptable && e.keepalive
	m.motion.segment, m.motion.pattern = segment, pattern
	now := m.options.Now()
	duration := m.sampleMotionDelayLocked(TimingNormal)
	m.motion.segment.DurationMillis = duration.Milliseconds()
	m.motion.deadline, m.motion.planAt = now.Add(duration), m.planAtLocked(now, duration)
	m.motion.pending, m.motion.swayPoints = nil, nil
	m.motion.nextRetry = time.Time{}
	m.history.previousSpeed, m.history.speedChangedAt = e.holding.SpeedPercent, now
	perceptual := clonePerceptualSummary(state.Perceptual)
	m.rememberSpeedLocked(copied.SpeedPercent, now, false, perceptual)
	m.observeAutopilotPhraseLocked(now, segmentChoice{segment: m.motion.segment, appliedPerceptual: perceptual, source: "edge_return"})
	m.rememberPositionBandLocked(perceptual)
	m.scheduleSpeechLocked(now, TimingNormal)
	m.events.decisionSource = "edge_return"
}

// Manual holds have no scheduler loop. Reconcile observations as well as ticks
// so their UI cannot claim a hold after a disconnect or an external target.
func (m *Manager) reconcileEdge() {
	m.mu.Lock()
	expected := m.edge
	if expected == nil || !expected.applied || expected.editing || m.user.paused {
		m.mu.Unlock()
		return
	}
	// A status read can overlap installation or replacement of a plan.
	// Only reconcile an engine snapshot taken for this same applied hold.
	planID, generation := expected.planID, m.loop.generation
	m.mu.Unlock()
	engine := m.options.Current()
	var state motion.ActiveMotionState
	if engine != nil {
		state = engine.Snapshot()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.edge
	if e != expected || e.editing || e.planID != planID || m.loop.generation != generation || m.user.paused || state.Paused {
		return
	}
	if !state.Running {
		m.edge, m.chat.target, m.chat.keepalive = nil, nil, false
		m.edgeSession, m.nextEdgeNote = "", nil
		m.user.stopped = true
		m.cancelOperationLocked()
		return
	}
	if state.PlanID == e.planID {
		return
	}
	if state.Target.Source == "edge" {
		e.planID, e.holding = state.PlanID, cloneTarget(state.Target)
		e.status.HoldingPace = state.Target.SpeedPercent
		if state.Target.TempoOnly && state.Target.Tempo != nil {
			e.status.HoldingPace = state.Target.Tempo.LevelPercent
		} else if limits := state.Settings; limits.SpeedMinPercent > 0 && limits.SpeedMaxPercent >= limits.SpeedMinPercent {
			// The saved return recipe is still available if the limits widen
			// again. Display its destination within the current engine envelope.
			e.status.MinimumPace = limits.SpeedMinPercent
			e.status.MaximumPace = max(limits.SpeedMinPercent, min(limits.SpeedMaxPercent, e.input.PreviousSpeed))
			e.status.PreviousPace = e.status.MaximumPace
		}
		m.suspendEdgeLocked("Hold updated. Choose Return when ready.")
	} else {
		m.edge = nil
		// A chat handoff has its own final adoption and history update. A
		// status observation between apply and notify must not adopt it twice.
		if !m.chat.pending {
			m.adoptEdgeReturnLocked(e, state)
		}
	}
}

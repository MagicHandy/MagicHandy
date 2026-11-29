package modes

import (
	"context"
	"errors"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// ErrEdgeChanged means newer intent has replaced the hold being acted on.
var ErrEdgeChanged = errors.New("the Edge hold changed; use the current controls")

// KeepEdge latches the named moving hold until manual Return.
func (m *Manager) KeepEdge(ctx context.Context, id string) (Status, error) {
	m.userControlMu.Lock()
	defer m.userControlMu.Unlock()
	m.mu.Lock()
	e := m.edge
	if e == nil || !e.applied || id == "" || e.status.ID != id {
		m.mu.Unlock()
		return m.Status(), ErrEdgeChanged
	}
	plan := e.planID
	m.mu.Unlock()
	_, err := m.latchActiveEdge(ctx, plan)
	if err == nil && m.options.EdgeAdmitted != nil {
		m.options.EdgeAdmitted()
	}
	return m.Status(), err
}

// EdgeNote is private to the chat and the current outing. Seq fences Clear
// against a newer note. Notes are never included in mode diagnostics.
type EdgeNote struct {
	Session   string `json:"-"`
	Seq       int64  `json:"seq"`
	Text      string `json:"text"`
	EntryPace int    `json:"-"`
}

// EdgeNote returns the current chat's one-use feedback, if present.
func (m *Manager) EdgeNote(session string) *EdgeNote {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.nextEdgeNote; n != nil && n.Session == session && session != "" {
		note := *n
		return &note
	}
	return nil
}

// ClearEdgeNote removes the same note the caller saw before pressing Clear.
func (m *Manager) ClearEdgeNote(session string, seq int64) bool {
	m.userControlMu.Lock()
	defer m.userControlMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.nextEdgeNote; n != nil && n.Session == session && n.Seq == seq {
		m.nextEdgeNote = nil
		return true
	}
	return false
}

// EdgeTurn binds a single model answer to a specific control generation.
// Only the mechanical fields can be sent to the model.
type EdgeTurn struct {
	EntryOnly  bool   `json:"-"`
	NoteSeq    int64  `json:"-"`
	NoteText   string `json:"-"`
	State      string `json:"state"`
	Pace       int    `json:"holding_pace,omitempty"`
	Previous   int    `json:"previous_pace,omitempty"`
	Minimum    int    `json:"minimum_pace,omitempty"`
	Maximum    int    `json:"maximum_pace,omitempty"`
	Automatic  bool   `json:"automatic_return"`
	Remaining  int    `json:"seconds_remaining,omitempty"`
	TempoOnly  bool   `json:"motor_tempo,omitempty"`
	session    string
	activity   uint64
	generation uint64
	edge       *edgeState
	PlanID     string `json:"-"`
}

func (m *Manager) edgeTurnLocked(session string, state motion.ActiveMotionState, id uint64, now time.Time) *EdgeTurn {
	e := m.edge
	if session == "" {
		return nil
	}
	t := &EdgeTurn{session: session, activity: id, generation: m.loop.generation, edge: e, State: "ordinary", PlanID: state.PlanID}
	if n := m.nextEdgeNote; n != nil && n.Session == session {
		t.NoteSeq, t.NoteText = n.Seq, n.Text
	}
	if state.StillHold {
		t.State = "still"
	} else if !state.AllowsMovingHold() {
		t.State = "unavailable"
	}
	if e == nil {
		if !state.Running && !state.Paused {
			m.edgeSession, m.nextEdgeNote = "", nil
			t.NoteSeq, t.NoteText = 0, ""
		}
		t.EntryOnly = t.State == "unavailable" || t.State == "ordinary" && m.edgeSession != session && t.NoteSeq == 0
		return t
	}
	if !e.applied || e.editing {
		t.State = "transition"
		return t
	}
	t.Pace, t.Previous, t.Minimum, t.Maximum = e.status.HoldingPace, e.status.PreviousPace, e.status.MinimumPace, e.status.MaximumPace
	t.TempoOnly = e.input.TempoOnly
	if t.State == "still" || t.State == "unavailable" {
		return t
	}
	t.PlanID = e.planID
	t.State, t.Automatic = "moving", e.status.Automatic
	if !e.resumeAt.IsZero() {
		e.remaining = max(time.Duration(0), e.resumeAt.Sub(now))
		e.resumeAt, e.status.ResumeAt = time.Time{}, ""
	}
	t.Remaining = int((e.remaining + time.Second - 1) / time.Second)
	e.turnID, e.status.Phase, e.status.Message = id, "answering", ""
	return t
}

// restoreEdgeClockLocked resumes only an already-armed plan. A deadline that
// had elapsed before the question cannot trigger a belated acceleration.
func (m *Manager) restoreEdgeClockLocked(e *edgeState) {
	e.turnID = 0
	e.status.Phase, e.status.Message = "holding", ""
	if !e.status.Automatic {
		return
	}
	if e.decision == nil {
		e.status.Phase = "planning"
		return
	}
	if !e.resumeAt.IsZero() {
		return
	}
	if e.remaining <= 0 {
		m.suspendEdgeLocked("Choose Return when ready.")
		return
	}
	e.resumeAt = m.options.Now().Add(e.remaining)
	e.status.ResumeAt = e.resumeAt.UTC().Format(time.RFC3339Nano)
	e.remaining = 0
}

// ApplyEdgeChat validates the original activity while holding the same control
// lock as the buttons. Stop bypasses that lock and invalidates both generation
// and engine admission. Ordinary replacement still goes through chat dispatch.
func (m *Manager) ApplyEdgeChat(ctx context.Context, t *EdgeTurn, choice string, pace int, note *EdgeNote, ordinary func() error) error {
	m.userControlMu.Lock()
	defer m.userControlMu.Unlock()
	m.reconcileEdge()
	m.mu.Lock()
	e := m.edge
	if !m.validEdgeTurnLocked(t) || ctx.Err() != nil {
		m.mu.Unlock()
		return ErrEdgeChanged
	}
	if choice == "clear_note" {
		if n := m.nextEdgeNote; n != nil && n.Session == t.session && n.Seq == t.NoteSeq {
			m.nextEdgeNote = nil
		}
		if t.State == "moving" {
			m.restoreEdgeClockLocked(e)
		}
		m.mu.Unlock()
		return nil
	}
	if choice == "keep" || choice == "clarify" || choice == "stay" {
		if t.State == "moving" {
			switch choice {
			case "clarify":
				e.turnID = 0
				e.status.Phase = "clarifying"
			case "stay":
				m.suspendEdgeLocked("Holding until you choose Return.")
			default:
				m.restoreEdgeClockLocked(e)
			}
		}
		m.storeEdgeNoteLocked(t, note)
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()
	err := m.dispatchEdgeTurn(ctx, t, choice, pace, ordinary)
	m.mu.Lock()
	if err == nil && ctx.Err() == nil && m.chat.activityID == t.activity && m.chat.activity {
		m.storeEdgeNoteLocked(t, note)
	}
	m.mu.Unlock()
	return err
}

func (m *Manager) validEdgeTurnLocked(t *EdgeTurn) bool {
	if t == nil || m.chat.activityID != t.activity || !m.chat.activity || m.loop.generation != t.generation || m.edge != t.edge {
		return false
	}
	if t.State != "moving" {
		return true
	}
	return m.edge != nil && m.edge.turnID == t.activity && !m.user.paused && !m.edge.editing
}

func (m *Manager) dispatchEdgeTurn(ctx context.Context, t *EdgeTurn, choice string, pace int, ordinary func() error) error {
	switch {
	case choice == "tune" && t.State == "moving":
		return m.tuneEdgeLocked(ctx, t.edge, pace, false)
	case choice == "return_previous" && t.State == "moving":
		_, err := m.resumeEdgeLocked(ctx, t.edge, t.generation, false)
		return err
	case (choice == "stop" || choice == "replace" && t.State == "moving" || choice == "ordinary" && t.State == "ordinary") && ordinary != nil:
		return ordinary()
	default:
		return errors.New("the requested action is unavailable in this Edge state")
	}
}

func (m *Manager) storeEdgeNoteLocked(t *EdgeTurn, note *EdgeNote) {
	if note != nil && note.Session == t.session && note.Seq > 0 && note.Text != "" {
		saved := *note
		m.nextEdgeNote = &saved
	}
}

// RememberEdgeNote records accompanying future feedback after a successful
// entry, pause or resume, only while that same chat activity still owns it.
func (m *Manager) RememberEdgeNote(t *EdgeTurn, note *EdgeNote) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.chat.activity && m.chat.activityID == t.activity {
		m.storeEdgeNoteLocked(t, note)
	}
}

// AdjustEdge accepts one button press on the specific displayed hold. The
// previous target and any armed return belong to that hold throughout.
func (m *Manager) AdjustEdge(ctx context.Context, id string, delta int) (Status, error) {
	m.userControlMu.Lock()
	defer m.userControlMu.Unlock()
	m.mu.Lock()
	e := m.edge
	if e == nil || id == "" || e.status.ID != id || !e.applied || m.user.paused || (delta != -5 && delta != 5) {
		m.mu.Unlock()
		return m.Status(), ErrEdgeChanged
	}
	pace := max(e.status.MinimumPace, min(e.status.MaximumPace, e.status.HoldingPace+delta))
	m.mu.Unlock()
	err := m.tuneEdgeLocked(ctx, e, pace, true)
	return m.Status(), err
}

func (m *Manager) tuneEdgeLocked(ctx context.Context, e *edgeState, pace int, manual bool) error {
	engine, ok := m.options.Current().(guardedEdgeEngine)
	if !ok || ctx.Err() != nil {
		return ErrEdgeChanged
	}
	m.mu.Lock()
	if m.edge != e || m.user.paused || e.editing || !e.applied || pace < e.status.MinimumPace || pace > e.status.MaximumPace {
		m.mu.Unlock()
		return ErrEdgeChanged
	}
	current, plan := cloneTarget(e.holding), e.planID
	previousPace := e.status.HoldingPace
	e.editing = true
	m.loop.generation++
	m.cancelOperationLocked()
	generation := m.loop.generation
	e.turnID = 0
	m.mu.Unlock()
	if manual && m.options.EdgeAdmitted != nil {
		m.options.EdgeAdmitted()
	}
	state, err := m.applyHoldPace(ctx, engine, current, plan, previousPace, pace)
	m.mu.Lock()
	defer m.mu.Unlock()
	e.editing = false
	if m.edge != e || m.loop.generation != generation {
		return ErrEdgeChanged
	}
	if err != nil {
		m.suspendEdgeLocked("The hold could not be adjusted. Choose Return when ready.")
		return err
	}
	e.planID, e.holding = state.PlanID, cloneTarget(state.Target)
	e.status.HoldingPace = pace
	m.restoreEdgeClockLocked(e)
	return nil
}

func (m *Manager) applyHoldPace(ctx context.Context, engine guardedEdgeEngine, hold motion.MotionTarget, plan string, old, pace int) (motion.ActiveMotionState, error) {
	if old == pace {
		state := engine.Snapshot()
		if state.PlanID != plan || !state.AllowsMovingHold() {
			return state, ErrEdgeChanged
		}
		return state, nil
	}
	target, err := motion.TuneHoldingPace(hold, pace, m.options.Settings())
	if err != nil {
		return motion.ActiveMotionState{}, err
	}
	return engine.ApplyTargetIfCurrent(ctx, target, "edge_adjust", plan)
}

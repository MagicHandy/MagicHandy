package modes

import (
	"context"
	"fmt"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// A planner can ask for a change that ends by itself (ADR 0082): a quick
// accent, a burst or a dip that climbs back. The motion it interrupted then
// returns for the rest of the stretch. A second decision could never do this,
// because an external model needs several seconds to answer. The return is part
// of the decision already admitted, so it makes no model call, keeps the
// stretch's deadline, and yields to everything a person does.

// comebackTail is the least time the interrupted motion gets back before the
// next decision, so that a return can be felt as one.
const comebackTail = 2 * time.Second

// comeback is what a brief change returns to, and when.
type comeback struct {
	at      time.Time
	target  motion.MotionTarget
	segment Segment
	pattern *motion.PatternDefinition
	// The interrupted phrase keeps its age: an accent does not make it new.
	phraseSince time.Time
	decisions   int
}

// comebackFor keeps the motion a brief change is about to interrupt. It
// returns nil when nothing would come back.
func (m *Manager) comebackFor(engine Engine, choice segmentChoice) *comeback {
	if choice.returnAfter <= 0 || choice.source != "model" || choice.segment.Flow == nil {
		return nil
	}
	state := engine.Snapshot()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !state.Running || state.Target.Flow == nil || m.motion.segment.Flow == nil ||
		m.motion.segment.SpeedPercent == choice.segment.SpeedPercent && sameFlowPhrase(state.Target.Flow, choice.segment.Flow) {
		return nil
	}
	return &comeback{target: cloneTarget(state.Target), segment: m.motion.segment, pattern: m.motion.pattern,
		phraseSince: m.history.phraseChangedAt, decisions: m.history.decisionsAtCurrentPhrase}
}

// armComebackLocked schedules the return inside a stretch armed now and
// reports that stretch's length. Callers hold m.mu.
func (m *Manager) armComebackLocked(now time.Time, choice *segmentChoice, duration time.Duration) time.Duration {
	m.motion.comeback = choice.comeback
	if m.motion.comeback == nil {
		return duration
	}
	m.ensureCadenceRNGsLocked()
	brief := time.Duration(float64(choice.returnAfter) * (1 + autoTimingJitter*(2*m.motion.cadenceRNG.Float64()-1)))
	brief = min(max(brief, config.AutopilotReturnMinSeconds*time.Second), config.AutopilotReturnMaxSeconds*time.Second)
	m.motion.comeback.at = now.Add(brief)
	return max(duration, brief+comebackTail)
}

// bringComebackForwardLocked ends a brief change now, before a decision that
// was moved forward reads the current motion. Callers hold m.mu.
func (m *Manager) bringComebackForwardLocked(now time.Time) {
	if m.motion.comeback != nil && m.motion.comeback.at.After(now) {
		m.motion.comeback.at = now
	}
}

// interruptedTarget is the motion a control should treat as current: what a
// brief change interrupted while one plays, otherwise target itself.
func (m *Manager) interruptedTarget(target motion.MotionTarget) motion.MotionTarget {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.motion.comeback == nil {
		return target
	}
	return cloneTarget(m.motion.comeback.target)
}

func (m *Manager) applyComeback(ctx context.Context, engine Engine, generation uint64) {
	operationCtx, finish, ok := m.beginStartOperation(ctx, ModeAutopilot, generation, 0)
	if !ok {
		return
	}
	defer finish()
	m.mu.Lock()
	back := m.motion.comeback
	m.mu.Unlock()
	if back == nil {
		return
	}
	state, err := engine.ApplyTarget(operationCtx, back.target, "autopilot_return")
	now := m.options.Now()
	m.mu.Lock()
	if m.motion.comeback != back || m.loop.mode != ModeAutopilot || m.loop.generation != generation {
		// Superseded while it was being applied. A chat turn that leaves motion
		// alone keeps the comeback, and it is tried again afterwards.
		m.mu.Unlock()
		return
	}
	m.motion.comeback = nil
	if err != nil {
		// The brief change is an ordinary bounded score, so it may play on.
		// Decide what follows now rather than at the end of the stretch.
		m.motion.pending = nil
		m.motion.deadline, m.motion.planAt = now, now
		m.mu.Unlock()
		m.trace(ModeAutopilot, "autopilot_return_failed", nil, err.Error())
		return
	}
	perceptual := clonePerceptualSummary(state.Perceptual)
	if m.motion.segment.SpeedPercent != back.segment.SpeedPercent {
		m.history.previousSpeed = m.motion.segment.SpeedPercent
		m.history.speedChangedAt = now
	}
	m.replacePhraseLocked(now, back.segment, perceptual)
	m.history.phraseChangedAt, m.history.decisionsAtCurrentPhrase = back.phraseSince, back.decisions
	m.motion.segment, m.motion.pattern = back.segment, back.pattern
	m.motion.segment.DurationMillis = max(0, m.motion.deadline.Sub(now)).Milliseconds()
	m.rememberSpeedLocked(back.segment.SpeedPercent, now, false, perceptual)
	m.rememberPositionBandLocked(perceptual)
	remaining := m.motion.deadline.Sub(now)
	m.mu.Unlock()
	m.trace(ModeAutopilot, "autopilot_return", nil, fmt.Sprintf("previous motion back for %.1fs", max(0, remaining.Seconds())))
}

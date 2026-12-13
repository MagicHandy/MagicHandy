package modes

// PlanningRejection is supplied by the parser adapter. Only Reason is
// published. The correction is scoped to this run and the next motion turn.
type PlanningRejection struct {
	Reason     string
	Correction string
}

func (m *Manager) clearPlanningFailuresLocked() {
	m.events.planningFailures = 0
	m.events.rejection = PlanningRejection{}
}

// Only a current motion-planning result changes this counter. A spoken
// check-in or result already invalidated by chat/Stop is not evidence that
// autonomous motion planning recovered (or failed).
func (m *Manager) recordPlanningOutcome(choice segmentChoice, generation uint64) {
	m.mu.Lock()
	if m.loop.mode != ModeAutopilot || m.loop.generation != generation || m.chat.pending || m.user.stopped {
		m.mu.Unlock()
		return
	}
	if !choice.failed {
		m.clearPlanningFailuresLocked()
		m.mu.Unlock()
		return
	}
	m.events.planningFailures = min(m.events.planningFailures+1, 255)
	m.events.rejection = choice.rejection
	attempts := m.events.planningFailures
	m.mu.Unlock()
	if m.options.PlanningFailed != nil {
		m.options.PlanningFailed(choice.rejection.Reason, attempts, choice.decisionLatency)
	}
}

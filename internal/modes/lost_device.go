package modes

import "github.com/mapledaemon/MagicHandy/internal/motion"

// A mode restarts motion by itself after most faults, because the devices it
// needs only come back when a person reconnects them. A vibrator is different:
// it prepares itself when its Bluetooth link returns (ADR 0081), minutes or an
// hour later. Retrying until then would set every device moving again with
// nobody asking, although the run was stopped for exactly that loss. So a mode
// ends with the run that lost its vibrator, and a person starts the next one.
func (m *Manager) endsWithLostVibrator(mode string, fault *motion.Fault) bool {
	if fault == nil || fault.Kind != motion.FaultVibratorDisconnected {
		return false
	}
	m.mu.Lock()
	generation := m.loop.generation
	// A fault from before this mode began was answered by the person's start.
	ends := m.loop.mode == mode && m.loop.answeredFault != *fault
	m.mu.Unlock()
	if ends {
		// Stopping waits for the mode loop, so it cannot run on that loop.
		go m.stopLoopAtGeneration(mode, generation, "vibrator_disconnected")
	}
	return ends
}

// lastFault is why the engine's latest run ended by itself, or zero.
func (m *Manager) lastFault() motion.Fault {
	if engine := m.options.Current(); engine != nil {
		if fault := engine.Snapshot().Fault; fault != nil {
			return *fault
		}
	}
	return motion.Fault{}
}

package motion

import (
	"context"

	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// LeaveLinkedRun takes one companion out of an established run at a person's
// request and returns the function that stops it. It reports false, having
// changed nothing, when the run cannot go on without that device or is still
// starting or finishing; the caller then stops it. The engine keeps its clock,
// plan and dispatch loop.
func (e *Engine) LeaveLinkedRun(device string) (func(context.Context) error, bool) {
	control, linked := e.transport.(transport.LinkedRunControl)
	if !linked {
		return nil, false
	}
	state := e.Observation()
	if state.Starting || state.Completing || !state.Running && !state.Paused {
		return nil, false
	}
	return control.LeaveRun(device)
}

// SetLinkedFailurePolicy applies a changed failure policy without a new run.
func (e *Engine) SetLinkedFailurePolicy(continueHealthy bool) {
	if control, linked := e.transport.(transport.LinkedRunControl); linked {
		control.SetContinueHealthy(continueHealthy)
	}
}

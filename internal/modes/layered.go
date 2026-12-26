package modes

import (
	"reflect"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// A new seeded realization develops the same requested phrase; it still gets
// applied as fresh content by the ordinary engine target/transition path.
func sameFlowPhrase(left, right *motion.FlowSpec) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	l, r := motion.CloneFlowSpec(left), motion.CloneFlowSpec(right)
	l.Seed, r.Seed, l.SpeedPercent, r.SpeedPercent = 1, 1, 1, 1
	return reflect.DeepEqual(l, r)
}

// easedFlowPhrase reports whether next plays the same strokes with only its
// directional accent eased, besides speed and seed. Chat answers a request for
// more travel that way when the setting has little room left, so it is a pace
// nudge. A stronger, reversed or new accent is a change of texture.
func easedFlowPhrase(previous, next *motion.FlowSpec) bool {
	if previous == nil || next == nil || previous.DirectionalPace == nil {
		return false
	}
	before, after := directionLead(previous), directionLead(next)
	if before == 0 || before*after < 0 || max(after, -after) > max(before, -before) {
		return false
	}
	p, n := motion.CloneFlowSpec(previous), motion.CloneFlowSpec(next)
	p.DirectionalPace, n.DirectionalPace = nil, nil
	return sameFlowPhrase(p, n)
}

// directionLead is how many points faster a score travels up than down.
func directionLead(spec *motion.FlowSpec) int {
	if spec.DirectionalPace == nil {
		return 0
	}
	return spec.DirectionalPace.UpRatePercent - spec.DirectionalPace.DownRatePercent
}

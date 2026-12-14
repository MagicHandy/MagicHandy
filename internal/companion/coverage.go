package companion

import "time"

// Coverage states. While uncovered, a companion enters StateStarving and
// transitions to terminal StateStarved after its bounded grace period. An owner
// that immediately silences physical output (currently IntifaceVibrator) may
// opt into that grace window in a linked session; owners still declare enough
// buffered lead that normal runs remain in StateCovered.
const (
	StateCovered  = "playing"
	StateStarving = "starving"
	StateStarved  = "starved"
)

// Coverage turns a frame that ran out into a reported starvation: output is
// silent at once, and after the grace period the owner stops and reports
// starved, the same stop-and-report rule the Intiface pacer follows.
type Coverage struct {
	grace          time.Duration
	uncoveredSince time.Time
}

// NewCoverage returns a tracker that reports starved after grace.
func NewCoverage(grace time.Duration) Coverage {
	return Coverage{grace: grace}
}

// Observe records whether the frame covered this tick and returns the state.
func (c *Coverage) Observe(now time.Time, covered bool) string {
	if covered {
		c.uncoveredSince = time.Time{}
		return StateCovered
	}
	if c.uncoveredSince.IsZero() {
		c.uncoveredSince = now
	}
	if now.Sub(c.uncoveredSince) >= c.grace {
		return StateStarved
	}
	return StateStarving
}

// Expired reports whether an open uncovered interval has already reached or
// passed the bounded grace period at now.
func (c *Coverage) Expired(now time.Time) bool {
	return !c.uncoveredSince.IsZero() && now.Sub(c.uncoveredSince) >= c.grace
}

// Reset forgets any uncovered interval, for a new or resumed stream.
func (c *Coverage) Reset() {
	c.uncoveredSince = time.Time{}
}

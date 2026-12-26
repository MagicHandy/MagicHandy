package modes

import (
	"context"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func (f *fakeEngine) endWith(kind, at string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running, f.fault = false, &motion.Fault{Kind: kind, At: at}
}

// Modes restart motion after most faults. A vibrator comes back by itself, so
// restarting after its loss would set every device moving again whenever that
// happens, with nobody asking.
func TestModeEndsWithTheRunThatLostItsVibrator(t *testing.T) {
	for _, mode := range []string{ModeAutopilot, ModeFreestyle, ModeChat} {
		t.Run(mode, func(t *testing.T) {
			engine, clock := &fakeEngine{}, &fakeClock{now: time.Unix(1000, 0)}
			manager := newTestManager(t, engine, clock, diagnostics.NewTraceRing(64))
			manager.options.Decide = func(context.Context, DecisionInput) (Decision, error) {
				return Decision{Segment: Segment{Flow: comebackFlow(0), SpeedPercent: 40}, NextCheck: time.Minute}, nil
			}
			begins := func(want int) {
				t.Helper()
				waitFor(t, 2*time.Second, func() bool { starts, _ := engine.counts(); return starts == want && engine.Snapshot().Running })
			}

			// The person starts a mode after an earlier loss. That start answers it.
			engine.endWith(motion.FaultVibratorDisconnected, "before")
			if _, err := manager.Start(t.Context(), mode); err != nil {
				t.Fatal(err)
			}
			if mode == ModeChat {
				manager.NotifyChatTarget(manager.PrepareChatTarget(), motion.MotionTarget{Source: "chat", PatternID: motion.PatternPulse, SpeedPercent: 30})
			}
			begins(1)

			engine.endWith(motion.FaultStarved, "later")
			begins(2)

			engine.endWith(motion.FaultVibratorDisconnected, "latest")
			waitFor(t, 2*time.Second, func() bool { return !manager.Status().Active })
			clock.Advance(time.Hour)
			time.Sleep(30 * time.Millisecond)
			if starts, _ := engine.counts(); starts != 2 || engine.Snapshot().Running {
				t.Fatalf("motion started again by itself: %d starts", starts)
			}
		})
	}
}

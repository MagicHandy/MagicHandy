package motion

import (
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

// Where the narrow band would turn faster than the motion being relieved,
// Edge keeps that cadence in a narrower band than the full stroke. A quicker
// remembered entry keeps its pace by choosing its band again.
func TestEdgeKeepsTheRelievedCadence(t *testing.T) {
	limits := config.DefaultSettings().Motion
	for _, speed := range []int{25, 30, 35, 40, 45} {
		target, err := FlowTarget(layeredSpeedFixture("full", speed), limits)
		if err != nil {
			t.Fatal(err)
		}
		prior := NewMotionPlan("before", target, limits, 0, 0, time.Time{}).Perceptual
		hold, err := HoldingTarget(ActiveMotionState{Target: target, Perceptual: prior}, limits)
		if err != nil {
			t.Fatal(speed, err)
		}
		width := hold.Flow.MaxPercent - hold.Flow.MinPercent
		if width <= 50 || width >= 100 {
			t.Fatalf("%d%%: band %d–%d is not between the narrow band and the full stroke", speed, hold.Flow.MinPercent, hold.Flow.MaxPercent)
		}
		turns, peak := holdingRatios(NewMotionPlan("hold", hold, limits, 0, 0, time.Time{}).Perceptual, prior)
		if turns > holdingFitTolerance || peak > holdingFitTolerance || turns < .95 {
			t.Fatalf("%d%%: hold turns %.3f× and peaks %.3f× the relieved motion", speed, turns, peak)
		}
		pace := hold.SpeedPercent + 4
		quicker, err := FitHoldingEntry(hold, pace, limits, prior)
		if err != nil {
			t.Fatal(speed, err)
		}
		if quicker.SpeedPercent != pace {
			t.Fatalf("%d%%: entry at %d%% was slowed to %d%%", speed, pace, quicker.SpeedPercent)
		}
		turns, peak = holdingRatios(NewMotionPlan("quicker", quicker, limits, 0, 0, time.Time{}).Perceptual, prior)
		if turns > holdingFitTolerance || peak > holdingFitTolerance || quicker.Flow.MinPercent < 0 || quicker.Flow.MaxPercent > 100 ||
			quicker.Flow.MaxPercent-quicker.Flow.MinPercent < width {
			t.Fatalf("%d%%: quicker entry band %d–%d turns %.3f× and peaks %.3f×", speed, quicker.Flow.MinPercent, quicker.Flow.MaxPercent, turns, peak)
		}
	}
}

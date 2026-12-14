package httpapi

import (
	"testing"
	"time"
)

func TestSoloVibratorNoWriteAfterAutopilotStop(t *testing.T) {
	s, _ := soloPlanningServer(t, goodSoloPlan, goodSoloPlan)
	connectVibrator(t, s)
	v, _ := s.currentVibrator()
	if code, _ := vibratorRequest(t, s, "/api/modes/start", soloStart, true); code != 200 {
		t.Fatal(code)
	}
	waitSolo(t, func() bool { return v.Status().LevelPercent > 0 })
	if _, err := s.emergencyStop(t.Context(), "done"); err != nil {
		t.Fatal(err)
	}
	events, dropped := v.Events()
	boundary := dropped + uint64(len(events))
	time.Sleep(350 * time.Millisecond)
	after, lost := v.Events()
	if lost > boundary {
		t.Fatal("missing events after Stop")
	}
	for i, event := range after {
		if lost+uint64(i) >= boundary && event.Kind == "scalar_written" {
			t.Errorf("late scalar command %d: %v", event.Command, event.Levels)
		}
	}
	if s.modes.Status().Active || !v.Status().Suspended || v.Status().LevelPercent != 0 {
		t.Error("Stop failed to suspend output")
	}
}

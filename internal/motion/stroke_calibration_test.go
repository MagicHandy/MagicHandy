package motion

import (
	"math"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func drawingCalibrationOwner(low, high float64, millimetres bool) *startupStateTransport {
	// The previous 20–80% window must be extrapolated to full physical travel.
	width := high - low
	state := transport.MotionStartupState{
		AbsoluteInMillimetres: millimetres, PositionAbsolute: low, PositionWithinStrokePercent: -100. / 3,
		StrokeMinPercent: 20, StrokeMaxPercent: 80, StrokeMinAbsolute: low + .2*width, StrokeMaxAbsolute: low + .8*width,
	}
	return &startupStateTransport{Fake: transport.NewFake(), states: []transport.MotionStartupState{state}}
}

func startCalibrationEngine(t *testing.T, owner transport.Transport) *Engine {
	t.Helper()
	e := newTestEngine(t, owner, nil, time.Hour)
	now := time.Now()
	e.now = func() time.Time { return now }
	settings := config.DefaultSettings().Motion
	settings.StrokeMinPercent, settings.StrokeMaxPercent = 0, 100
	if _, err := e.Start(t.Context(), MotionTarget{PatternID: PatternStroke, SpeedPercent: 20}, settings); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = e.Stop(t.Context(), "test_cleanup") })
	return e
}

func assertStrokeCalibration(t *testing.T, view ActiveMotionState, id string, low, high float64) {
	t.Helper()
	bounds, ok := view.StrokeCalibrationMM[id]
	if !ok || math.Abs(bounds[0]-low) > .000001 || math.Abs(bounds[1]-high) > .000001 {
		t.Fatalf("%s calibration = %v, want %g to %g mm", id, bounds, low, high)
	}
}

func TestStrokeCalibrationUsesFreshPerDeviceMillimetres(t *testing.T) {
	a := drawingCalibrationOwner(5, 119.66, true)
	b := drawingCalibrationOwner(1, 101, true)
	unmarked := drawingCalibrationOwner(0, 255, false)
	linked := transport.NewLinkedSession([]transport.LinkedParticipant{
		{ID: "handy", Label: "First", Transport: a},
		{ID: "handy-second", Label: "Second", Transport: b},
		{ID: "other", Label: "Native units", Transport: unmarked},
	}, true)
	e := startCalibrationEngine(t, linked)
	view := e.Observation()
	if len(view.StrokeCalibrationMM) != 2 || e.Snapshot().StrokeCalibrationMM != nil {
		t.Fatal("a non-millimetre owner or the model snapshot received browser calibration", view.StrokeCalibrationMM)
	}
	assertStrokeCalibration(t, view, "handy", 5, 119.66)
	assertStrokeCalibration(t, view, "handy-second", 1, 101)
	first := view.StrokeCalibrationMM["handy"]
	if got := first[0] + .8692*(first[1]-first[0]); math.Abs(got-104.67) > .02 {
		t.Fatalf("86.92%% mapped to %g mm", got)
	}
	delete(view.StrokeCalibrationMM, "handy")
	assertStrokeCalibration(t, e.Observation(), "handy", 5, 119.66)
	if a.ReadCount() != 1 || b.ReadCount() != 1 || unmarked.ReadCount() != 1 {
		t.Fatal("rendering requested extra startup reads")
	}
}

func TestSingleOwnerStrokeCalibrationClearsAcrossResume(t *testing.T) {
	owner := drawingCalibrationOwner(5, 119.66, true)
	e := startCalibrationEngine(t, owner)
	assertStrokeCalibration(t, e.Observation(), "primary", 5, 119.66)
	if _, err := e.Pause(t.Context(), "test_pause"); err != nil {
		t.Fatal(err)
	}
	assertStrokeCalibration(t, e.Observation(), "primary", 5, 119.66)
	owner.mu.Lock()
	owner.states[0].AbsoluteInMillimetres = false
	owner.mu.Unlock()
	if _, err := e.Resume(t.Context(), "test_resume"); err != nil {
		t.Fatal(err)
	}
	if e.Observation().StrokeCalibrationMM != nil || owner.ReadCount() != 2 {
		t.Fatal("resume reused the previous geometry or polled the owner again")
	}
}

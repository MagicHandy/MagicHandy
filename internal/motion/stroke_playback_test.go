package motion

import (
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func TestBrowserStrokeFollowsAcceptedKnotsAndFreezesAtTheirTail(t *testing.T) {
	start := time.Unix(1, 0)
	now := start.Add(100 * time.Millisecond)
	e := &Engine{running: true, runEpoch: 3, startedAt: start, now: func() time.Time { return now }}
	e.rememberStrokeCommands(3, []transport.TimedPoint{
		{TimeMillis: 0, PositionPercent: 10}, {TimeMillis: 80, PositionPercent: 90},
		{TimeMillis: 160, PositionPercent: 10}, {TimeMillis: 1000, PositionPercent: 50},
	})
	e.rememberStrokeCommands(2, []transport.TimedPoint{{TimeMillis: 100, PositionPercent: 100}})
	observe := func(at int64, running bool) ActiveMotionState {
		s := ActiveMotionState{Running: running, CurrentSample: &MotionSample{TimeMillis: at, PositionPercent: 2}}
		e.addStrokePlaybackLocked(&s)
		return s
	}
	state := observe(100, true)
	view := state.StrokePlayback
	if state.CurrentSample.PositionPercent != 70 || view == nil || view.AtMillis != 100 || len(view.Points) != 4 ||
		view.Points[1] != [2]float64{80, 90} || view.Points[2] != [2]float64{160, 10} || view.Points[3][0] != 475 {
		t.Fatalf("wrong projection of accepted reversal: %+v, %+v", state.CurrentSample, view)
	}
	if held := observe(100, false); held.StrokePlayback != nil || held.CurrentSample.PositionPercent != 70 {
		t.Fatal("pause did not use the frozen point")
	}
	if starved := observe(1050, true); starved.StrokePlayback != nil || starved.CurrentSample.PositionPercent != 50 {
		t.Fatal("browser extrapolated beyond the accepted tail")
	}
	now = start.Add(-80 * time.Millisecond)
	if ahead := observe(0, true); ahead.StrokePlayback.AtMillis != -80 {
		t.Fatal("scheduled Play lost its remaining delay")
	}
}

func TestDenseStrokeProjectionIsBoundedAndPreservesHandoff(t *testing.T) {
	start := time.Unix(1, 0)
	e := &Engine{running: true, startedAt: start, now: func() time.Time { return start.Add(200 * time.Millisecond) }}
	points := make([]transport.TimedPoint, 800)
	for i := range points {
		points[i] = transport.TimedPoint{TimeMillis: int64(i), PositionPercent: float64(i % 100)}
	}
	e.rememberStrokeCommands(0, points)
	e.rememberStrokeCommands(0, []transport.TimedPoint{{TimeMillis: 450, PositionPercent: 50}, {TimeMillis: 500, PositionPercent: 70}})
	state := ActiveMotionState{Running: true, CurrentSample: &MotionSample{TimeMillis: 200}}
	e.addStrokePlaybackLocked(&state)
	got := state.StrokePlayback.Points
	if len(got) != maxStrokeViewPoints || got[0][0] != 80 || got[len(got)-1] != [2]float64{500, 70} {
		t.Fatalf("unbounded or stale view %v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i][0] <= got[i-1][0] {
			t.Fatal("non-increasing projection timestamps")
		}
	}
}

func TestDisplayDirectionOnlyChangesForNewlyAcknowledgedPoints(t *testing.T) {
	now := time.Unix(1, 0)
	e := &Engine{running: true, startedAt: now, now: func() time.Time { return now }}
	window := transport.StrokeWindowCommand{MinPercent: 15, MaxPercent: 85}
	e.rememberDisplayWindow(0, window)
	e.rememberStrokeCommands(0, []transport.TimedPoint{{TimeMillis: 0, PositionPercent: 80}, {TimeMillis: 200, PositionPercent: 80}})
	window.ReverseDirection = true
	e.rememberDisplayWindow(0, window)
	newPoints := []transport.TimedPoint{{TimeMillis: 300, PositionPercent: 80}, {TimeMillis: 600, PositionPercent: 80}}
	e.rememberStrokeCommands(0, newPoints)
	for _, tc := range []struct {
		at      int64
		want    float64
		overlap bool
	}{{100, 20, true}, {250, 50, true}, {400, 80, false}} {
		state := ActiveMotionState{Running: true, CurrentSample: &MotionSample{TimeMillis: tc.at}}
		e.addStrokePlaybackLocked(&state)
		if state.CurrentSample.PositionPercent != tc.want || !state.Settings.ReverseDirection || state.StrokeDirectionTransition != tc.overlap {
			t.Fatalf("at %d: semantic position %v, window %+v, transition %v", tc.at, state.CurrentSample, state.Settings, state.StrokeDirectionTransition)
		}
	}
	if newPoints[0].PositionPercent != 80 {
		t.Fatal("display bookkeeping modified the transport points")
	}
}

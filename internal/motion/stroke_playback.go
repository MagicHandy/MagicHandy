package motion

import (
	"maps"
	"math"
	"sort"

	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func (e *Engine) rememberStrokeCalibrationLocked(id string, state transport.MotionStartupState, calibration startupCalibration) {
	if !state.AbsoluteInMillimetres {
		return
	}
	low, high := calibration.absoluteAt(0), calibration.absoluteAt(100)
	if math.IsInf(high, 0) || high <= low {
		return
	}
	if e.strokeCalibrationMM == nil {
		e.strokeCalibrationMM = make(map[string][2]float64)
	}
	e.strokeCalibrationMM[id] = [2]float64{low, high}
}

// A linked device owns its own millimetre scale. Removing a retired device
// from the snapshot must not mutate this run's validated calibration.
func (e *Engine) addStrokeCalibrationLocked(state *ActiveMotionState) {
	if state.Starting || (!state.Running && !state.Paused && !state.Completing) || state.Target.TempoOnly || state.Target.VibrationOnly {
		return
	}
	state.StrokeCalibrationMM = maps.Clone(e.strokeCalibrationMM)
	if linked := state.LinkedSession; linked != nil {
		for _, id := range linked.RetiredDevices {
			delete(state.StrokeCalibrationMM, id)
		}
	}
}

// StrokePlayback describes the acknowledged position command path around the
// engine's stream clock. Pairs are stream milliseconds and semantic percent.
// It is a browser observation only and never participates in dispatch.
type StrokePlayback struct {
	AtMillis int64        `json:"at_ms"`
	Points   [][2]float64 `json:"points"`
}

const (
	strokeTrailMillis     = 120
	strokeAheadMillis     = 375 // three ordinary motion observations
	maxStrokeViewPoints   = 40
	maxQueuedStrokePoints = 8192 // up to 64 prebuffer appends of 128 points
)

func (e *Engine) resetStrokeObservationLocked() {
	e.strokeCommands = e.strokeCommands[:0]
	e.strokeCalibrationMM = nil
	e.displayStrokeWindow = transport.StrokeWindowCommand{}
	e.directionChangeTail, e.directionChangePending = -1, false
	e.edgeFrameAccepted, e.edgeHandoffMillis = false, 0
}

func (e *Engine) rememberDisplayWindow(epoch uint64, window transport.StrokeWindowCommand) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running || e.runEpoch != epoch {
		return
	}
	if e.displayStrokeWindow.MaxPercent > e.displayStrokeWindow.MinPercent && window.ReverseDirection != e.displayStrokeWindow.ReverseDirection && len(e.strokeCommands) > 0 {
		e.directionChangeTail = e.strokeCommands[len(e.strokeCommands)-1].TimeMillis
		e.directionChangePending = true
	}
	e.displayStrokeWindow = window
}

func (e *Engine) rememberStrokeCommands(epoch uint64, points []transport.TimedPoint) {
	if len(points) == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running || e.runEpoch != epoch {
		return
	}
	at := int64(0)
	if !e.starting {
		at = e.estimatedPlaybackMillisLocked(e.now())
	}
	queued := e.strokeCommands
	// Replace any overlapping suffix at a handoff and keep the predecessor
	// of the visible interval for interpolation across sparse commands.
	end := sort.Search(len(queued), func(i int) bool { return queued[i].TimeMillis >= points[0].TimeMillis })
	start := max(0, sort.Search(end, func(i int) bool { return queued[i].TimeMillis >= at-strokeTrailMillis })-1)
	kept := copy(queued, queued[start:end])
	queued = append(queued[:kept], points...)
	// Handy and Intiface encode direction when points are appended. Capture
	// that orientation in the private display copy, including across a handoff.
	if e.displayStrokeWindow.ReverseDirection {
		for i := kept; i < len(queued); i++ {
			queued[i].PositionPercent = 100 - queued[i].PositionPercent
		}
	}
	if e.directionChangePending {
		e.directionChangeTail = max(e.directionChangeTail, points[0].TimeMillis)
		e.directionChangePending = false
	}
	if len(queued) > maxQueuedStrokePoints {
		kept = copy(queued, queued[len(queued)-maxQueuedStrokePoints:])
		queued = queued[:kept]
	}
	e.strokeCommands = queued
}

func strokePositionAt(points []transport.TimedPoint, at int64) float64 {
	i := sort.Search(len(points), func(i int) bool { return points[i].TimeMillis >= at })
	if i == len(points) {
		return points[i-1].PositionPercent
	}
	right := points[i]
	if i == 0 || right.TimeMillis == at {
		return right.PositionPercent
	}
	left := points[i-1]
	fraction := float64(at-left.TimeMillis) / float64(right.TimeMillis-left.TimeMillis)
	return left.PositionPercent + (right.PositionPercent-left.PositionPercent)*fraction
}

func (e *Engine) addStrokePlaybackLocked(state *ActiveMotionState) {
	e.addStrokeCalibrationLocked(state)
	points := e.strokeCommands
	if len(points) == 0 || state.Starting || state.Target.VibrationOnly || state.Target.TempoOnly {
		state.CurrentSample = nil
		return
	}
	if state.CurrentSample == nil {
		return
	}
	at := state.CurrentSample.TimeMillis
	if at < points[0].TimeMillis {
		state.CurrentSample = nil
		return
	}
	// Keep the public coordinates relative to the acknowledged window even
	// while a new range or direction is being sent. Older points retain the
	// orientation their transport accepted. The Ultra maps direction later,
	// when issuing a GoTo, and its UI withholds position during this overlap.
	if window := e.displayStrokeWindow; window.MaxPercent > window.MinPercent {
		state.Settings.StrokeMinPercent, state.Settings.StrokeMaxPercent = window.MinPercent, window.MaxPercent
		state.Settings.ReverseDirection = window.ReverseDirection
	}
	state.StrokeDirectionTransition = e.directionChangeTail > 0 && at <= e.directionChangeTail
	semantic := func(oriented float64) float64 {
		if state.Settings.ReverseDirection {
			return 100 - oriented
		}
		return oriented
	}
	state.CurrentSample.PositionPercent = semantic(strokePositionAt(points, at))
	if !state.Running || state.Completing || at >= points[len(points)-1].TimeMillis {
		return
	}
	// A timed Play can be acknowledged before its start instant. Preserve the
	// remaining delay instead of animating early from the clamped zero sample.
	clock := at
	if at == 0 {
		clock = min(at, e.now().Sub(e.startedAt).Milliseconds())
	}
	start := max(points[0].TimeMillis, at-strokeTrailMillis)
	end := min(points[len(points)-1].TimeMillis, at+strokeAheadMillis)
	left := sort.Search(len(points), func(i int) bool { return points[i].TimeMillis > start })
	right := sort.Search(len(points), func(i int) bool { return points[i].TimeMillis >= end })
	view := &StrokePlayback{AtMillis: clock, Points: make([][2]float64, 0, min(maxStrokeViewPoints, right-left+2))}
	add := func(t int64, position float64) {
		view.Points = append(view.Points, [2]float64{float64(t), math.Round(semantic(position)*100) / 100})
	}
	add(start, strokePositionAt(points, start))
	if right-left+2 <= maxStrokeViewPoints {
		for _, point := range points[left:right] {
			add(point.TimeMillis, point.PositionPercent)
		}
	} else {
		// Even densely authored scripts have a bounded projection. Sample their
		// accepted line segments at finer than a 60 Hz display interval.
		for i := int64(1); i < maxStrokeViewPoints-1; i++ {
			t := start + (end-start)*i/(maxStrokeViewPoints-1)
			add(t, strokePositionAt(points, t))
		}
	}
	add(end, strokePositionAt(points, end))
	state.StrokePlayback = view
}

package motion

import (
	"errors"
	"math"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// ErrEdgeUnavailable identifies output that a moving or still Edge cannot control.
var ErrEdgeUnavailable = errors.New("start live position or motor-tempo playback to use Edge")

// AllowsMovingHold reports whether Edge can retarget the active output in place.
func (s ActiveMotionState) AllowsMovingHold() bool {
	return s.Running && !s.Starting && !s.Completing && !s.Paused && !s.Target.VibrationOnly &&
		s.Target.MediaID == "" && s.Target.ProgramID == ""
}

// AllowsStillHold includes an already admitted Pause while the transport
// confirms it. The visible StillHold flag remains an acknowledged state.
func (s ActiveMotionState) AllowsStillHold() bool {
	return s.AllowsMovingHold() || s.StillHold || s.stillHoldPending
}

func (e *Engine) addEdgeSnapshotLocked(state *ActiveMotionState, playback int64) {
	state.EdgeAllowed = state.AllowsMovingHold()
	state.StillHold = e.paused && e.stillHold
	state.stillHoldPending = e.stillHoldPending
	if state.EdgeAllowed && state.Target.Source == "edge" {
		state.EdgePhase = e.holdingPhaseLocked(playback)
	}
}

// A reserved cursor is not a receipt. A late reply for the previous path
// cannot move the displayed phase into an unacknowledged hold.
func (e *Engine) acknowledgeEdgeFrame(epoch uint64, receipt transport.CommandResult, tempo *transport.TempoFrame, tail *MotionSample) {
	if !receipt.Confirms(transport.CommandKindPointsAdd) {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.edgeFrameAccepted || !e.running || e.runEpoch != epoch || e.plan.Target.Source != "edge" {
		return
	}
	if e.plan.Target.TempoOnly {
		e.edgeFrameAccepted = tempo != nil && e.tempo != nil && tempo.Revision == e.tempo.revision
	} else {
		e.edgeFrameAccepted = tail != nil && tail.TimeMillis >= e.edgeHandoffMillis
	}
}

// The playback cursor is a commanded estimate. Phase describes the current
// stream, including time still owned by previously queued motion.
func (e *Engine) holdingPhaseLocked(playback int64) string {
	if !e.edgeFrameAccepted {
		return "queued"
	}
	if e.plan.Target.TempoOnly && e.tempo != nil {
		if playback < e.tempo.fromMillis+int64(tempoBlendMillis) {
			return "slowing"
		}
	} else if join := e.transition; join != nil {
		start := join.startMillis
		if join.stroke != nil {
			start = join.strokeStartMillis
		}
		if playback < start {
			return "queued"
		}
		if playback < join.endMillis {
			return "slowing"
		}
	}
	return "holding"
}

// HoldingTarget is deliberately cheap and independent of inference. Keep the
// familiar working region and reduce pace inside saved limits. Use the normal
// rounded reversals: extra softness flattened turns into near-rests and then
// persisted as an invisible high-speed restriction in later Layered edits.
func HoldingTarget(state ActiveMotionState, settings config.MotionSettings) (MotionTarget, error) {
	if state.Target.VibrationOnly {
		return MotionTarget{}, ErrEdgeUnavailable
	}
	if state.Target.TempoOnly {
		if state.Tempo == nil || state.Tempo.LevelPercent < 1 {
			return MotionTarget{}, errors.New("start the motor before using Edge")
		}
		level := max(1, min(20, int(math.Round(state.Tempo.LevelPercent*0.4))))
		return MotionTarget{Source: "edge", Label: "Gentle hold", TempoOnly: true,
			Tempo: &TempoSpec{Mode: TempoModeSteady, LevelPercent: level}}, nil
	}
	lo, hi := 0, 100
	if state.Perceptual.PositionMaxPercent > state.Perceptual.PositionMinPercent || state.Perceptual.Pace.RequestedPercent > 0 {
		lo = max(0, int(math.Floor(state.Perceptual.PositionMinPercent)))
		hi = min(100, int(math.Ceil(state.Perceptual.PositionMaxPercent)))
	} else if state.Target.Flow != nil {
		lo, hi = state.Target.Flow.MinPercent, state.Target.Flow.MaxPercent
	}
	if hi-lo < 10 {
		return MotionTarget{}, errors.New("the current motion has no usable holding range")
	}
	// Pace controls travel per second. Halving the sweep at the saved pace
	// floor doubles the number of turns.
	speed := max(settings.SpeedMinPercent, min(settings.SpeedMaxPercent, min(20, int(math.Round(float64(state.Target.SpeedPercent)*0.4)))))
	gesture := state.Target.Flow != nil && state.Target.Flow.Gesture != nil
	return holdingAtPace(lo, hi, speed, settings, state.Perceptual, gesture)
}

// holdingAtPace chooses the band for a hold at this pace inside lo..hi.
func holdingAtPace(lo, hi, speed int, limits config.MotionSettings, prior PerceptualSummary, gesture bool) (MotionTarget, error) {
	width := hi - lo
	narrow := min(width, max(20, width/2))
	// Keep the closer braking destination when it still turns less often.
	// A gesture keeps its span because changing both grammars and widths can
	// add a reversal near a fast turn.
	estimated := prior.MeanStrokePercent > 0 && prior.CommandedMeanTravelPerSecond > 0 && !gesture
	if estimated &&
		referenceTravelRateForSpeed(speed, limits.HandyModel)*prior.MeanStrokePercent < prior.CommandedMeanTravelPerSecond*float64(narrow) {
		width = narrow
	} else if estimated && prior.CommandedPeakVelocityPerSecond > 0 {
		if target, ok := cadenceHoldingTarget(lo, hi, narrow, speed, limits, prior); ok {
			return target, nil
		}
	}
	return fitHoldingPace(holdingFlow(lo, hi, width, speed), limits, prior)
}

// holdingRange is the working region HoldingTarget holds within.
func holdingRange(prior PerceptualSummary) (int, int, bool) {
	if prior.PositionMaxPercent <= prior.PositionMinPercent {
		return 0, 0, false
	}
	lo := max(0, int(math.Floor(prior.PositionMinPercent)))
	hi := min(100, int(math.Ceil(prior.PositionMaxPercent)))
	return lo, hi, hi-lo >= 10
}

func holdingFlow(lo, hi, width, speed int) FlowSpec {
	start := lo + (hi-lo-width)/2
	flow := DefaultFlowSpec()
	flow.MinPercent, flow.MaxPercent = start, start+width
	flow.RangeFloorPercent, flow.RangeCeilingPercent = width, width
	flow.SpeedPercent, flow.PaceVariationPercent = speed, 0
	flow.AnchorPercent = 50
	return flow
}

// When the narrow band would turn faster than the motion being relieved, a
// band between it and the full span can keep that cadence at the gentle pace.
// Jumping straight to the full span roughly doubled the time between turns
// and the dwell at each end. Accept the narrowest band that neither turns
// more often nor moves faster, and is gentler in one of the two. MagicHandy
// Mobile 0.1.10 made the same correction (HoldFit).
func cadenceHoldingTarget(lo, hi, narrow, speed int, limits config.MotionSettings, prior PerceptualSummary) (MotionTarget, bool) {
	full := hi - lo
	cadence := int(math.Ceil(referenceTravelRateForSpeed(speed, limits.HandyModel) * prior.MeanStrokePercent /
		(prior.CommandedMeanTravelPerSecond * holdingFitTolerance)))
	tried := narrow
	for _, width := range []int{min(cadence, (narrow+full)/2), max(cadence, (narrow+full)/2)} {
		if width <= tried || width >= full {
			continue
		}
		tried = width
		target, err := flowTarget(holdingFlow(lo, hi, width, speed), limits, "edge")
		if err != nil {
			continue
		}
		target.Label = "Gentle hold"
		turns, peak := holdingRatios(NewMotionPlan("edge-fit", target, limits, 0, 0, time.Time{}).Perceptual, prior)
		if turns <= holdingFitTolerance && peak <= holdingFitTolerance && (turns < .995 || peak < .995) {
			return target, true
		}
	}
	return MotionTarget{}, false
}

// Allow fitting and millisecond quantization at equal pace.
const holdingFitTolerance = 1.005

func holdingRatios(actual, prior PerceptualSummary) (turns, peak float64) {
	turns = actual.CommandedMeanTravelPerSecond * prior.MeanStrokePercent / (actual.MeanStrokePercent * prior.CommandedMeanTravelPerSecond)
	return turns, actual.CommandedPeakVelocityPerSecond / prior.CommandedPeakVelocityPerSecond
}

func fitHoldingPace(flow FlowSpec, limits config.MotionSettings, prior PerceptualSummary) (MotionTarget, error) {
	for {
		target, err := flowTarget(flow, limits, "edge")
		if err != nil {
			return MotionTarget{}, err
		}
		target.Label = "Gentle hold"
		if prior.MeanStrokePercent <= 0 || prior.CommandedMeanTravelPerSecond <= 0 || prior.CommandedPeakVelocityPerSecond <= 0 {
			return target, nil
		}
		turnRatio, peakRatio := holdingRatios(NewMotionPlan("edge-fit", target, limits, 0, 0, time.Time{}).Perceptual, prior)
		ratio := max(turnRatio, peakRatio)
		if ratio <= holdingFitTolerance {
			return target, nil
		}
		if flow.SpeedPercent <= limits.SpeedMinPercent {
			return MotionTarget{}, errors.New("the saved minimum would make this hold faster; choose Pause")
		}
		rate := referenceTravelRateForSpeed(flow.SpeedPercent, limits.HandyModel) / ratio
		flow.SpeedPercent = max(limits.SpeedMinPercent, min(flow.SpeedPercent-1, int(math.Floor(equivalentSpeedPercentForTravelRate(rate, limits.HandyModel)))))
	}
}

// TuneHoldingPace changes only the requested pace of an existing hold. The
// shared engine fits the resulting movement to the device's physical limits.
func TuneHoldingPace(hold MotionTarget, pace int, limits config.MotionSettings) (MotionTarget, error) {
	if hold.Source != "edge" || hold.VibrationOnly || pace < 1 || pace > 100 {
		return MotionTarget{}, ErrEdgeUnavailable
	}
	if hold.TempoOnly && hold.Tempo != nil {
		hold.Tempo = &TempoSpec{Mode: TempoModeSteady, LevelPercent: pace}
		return hold, nil
	}
	if hold.Flow == nil || pace < limits.SpeedMinPercent || pace > limits.SpeedMaxPercent {
		return MotionTarget{}, ErrEdgeUnavailable
	}
	flow := *hold.Flow
	flow.SpeedPercent = pace
	target, err := flowTarget(flow, limits, "edge")
	target.Label = hold.Label
	return target, err
}

// FitHoldingEntry also checks reversal rate against the motion being relieved.
// The first button action must still reduce the load when a note asks for a
// quicker entry. Later explicit adjustments use the ordinary shared fitter.
func FitHoldingEntry(hold MotionTarget, pace int, limits config.MotionSettings, prior PerceptualSummary) (MotionTarget, error) {
	target, err := TuneHoldingPace(hold, pace, limits)
	if err != nil || target.TempoOnly {
		return target, err
	}
	// A narrowed band suits the pace it was chosen for. Choose again for a
	// quicker entry: a wider band can keep the relieved cadence, where the
	// same band would be slowed back to its original pace. A full-span hold,
	// including a gesture's, keeps its span.
	if lo, hi, ok := holdingRange(prior); ok && pace > hold.SpeedPercent && hold.Flow.MaxPercent-hold.Flow.MinPercent < hi-lo {
		if refit, err := holdingAtPace(lo, hi, pace, limits, prior, false); err == nil {
			refit.Label = hold.Label
			return refit, nil
		}
	}
	return fitHoldingPace(*target.Flow, limits, prior)
}

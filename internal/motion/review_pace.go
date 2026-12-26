//go:build magichandy_labs

package motion

import (
	"github.com/mapledaemon/MagicHandy/internal/config"
	"math"
	"time"
)

// PaceWindow separates calibrated travel over the first played interval
// from the fitted loop average and the quantized, buffered commands.
// All figures are simulation estimates. A hold continues at the old phase.
type PaceWindow struct {
	StartMillis                     int64
	Mean, Wire, ForwardMS, ReturnMS float64
	Turns                           int
}

// ReviewStrokeTexture is how much mean speed differs from stroke to stroke,
// as a coefficient of variation. A metronome is near zero however fast it is,
// so an evaluation that scores travel can also see whether rhythm survived.
func ReviewStrokeTexture(target MotionTarget, settings config.MotionSettings) float64 {
	knots := NewMotionPlan("texture", target, settings, 0, 0, time.Unix(0, 0)).curve.authoredKnots
	var speeds []float64
	for i := 1; i < len(knots); i++ {
		if ms := knots[i].TimeMillis - knots[i-1].TimeMillis; ms > 0 {
			speeds = append(speeds, math.Abs(knots[i].PositionPercent-knots[i-1].PositionPercent)/float64(ms))
		}
	}
	if len(speeds) < 2 {
		return 0
	}
	mean, spread := 0.0, 0.0
	for _, v := range speeds {
		mean += v / float64(len(speeds))
	}
	for _, v := range speeds {
		spread += (v - mean) * (v - mean) / float64(len(speeds))
	}
	if mean <= 0 {
		return 0
	}
	return math.Sqrt(spread) / mean
}

// ReviewPaceWindow samples the real plan clock without starting a transport.
func ReviewPaceWindow(target MotionTarget, settings config.MotionSettings, review Review, start, duration int64) PaceWindow {
	w := PaceWindow{StartMillis: start}
	if duration <= 0 || review.Error != "" || review.PeriodMillis <= 0 {
		return w
	}
	plan := NewMotionPlan("pace", target, settings, 0, 0, time.Unix(0, 0))
	prev := plan.SampleAt(start).PositionPercent
	var distance, up, down float64
	last := start
	sign := 0
	for at := start + 1; at <= start+duration; at++ {
		pos := plan.SampleAt(at).PositionPercent
		step := pos - prev
		distance += math.Abs(step)
		prev = pos
		if math.Abs(step) < 1e-9 {
			continue
		}
		dir := 1
		if step < 0 {
			dir = -1
		}
		if sign != 0 && dir != sign {
			if sign == 1 {
				up += float64(at - last)
			} else {
				down += float64(at - last)
			}
			last = at
			w.Turns++
		}
		sign = dir
	}
	if sign == 1 {
		up += float64(start + duration - last)
	} else {
		down += float64(start + duration - last)
	}
	w.ForwardMS, w.ReturnMS = up, down
	w.Mean = equivalentSpeedPercentForTravelRate(distance*1000/float64(duration), settings.HandyModel)
	if len(review.Wire) > 1 {
		distance = 0
		for i := 1; i < len(review.Wire); i++ {
			distance += math.Abs(review.Wire[i].PositionPercent - review.Wire[i-1].PositionPercent)
		}
		if ms := review.Wire[len(review.Wire)-1].TimeMillis - review.Wire[0].TimeMillis; ms > 0 {
			w.Wire = equivalentSpeedPercentForTravelRate(distance*1000/float64(ms), settings.HandyModel)
		}
	}
	return w
}

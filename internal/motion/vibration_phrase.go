package motion

import (
	"errors"
	"math"
)

// A phrase subdivides a full period. The envelope always returns to Min
// between beats, even when the next beat has a different peak.
func (s VibrationSpec) cyclic() bool { return s.Mode == "wave" || s.Mode == "pulse" }

func (s VibrationSpec) beatMillis() float64 {
	return s.PeriodSeconds * 10 * float64(100-s.RestPercent) / float64(max(1, s.Beats))
}

func (s VibrationSpec) validatePhrase() error {
	if s.PeriodSeconds < .5 || s.PeriodSeconds > 30 {
		return errors.New("vibration wave/pulse period_seconds must be 0.5..30")
	}
	if s.Beats < 0 || s.Beats > 6 || s.RestPercent < 0 || s.RestPercent > 75 || s.beatMillis() < 500-1e-8 {
		return errors.New("use 1..6 vibration beats of at least 0.5s each after 0..75 percent rest")
	}
	if s.RisePercent != 0 && (s.RisePercent < 20 || s.RisePercent > 80) {
		return errors.New("vibration rise_percent must be 20..80")
	}
	switch s.Accent {
	case "", "even":
	case "first", "build", "fade":
		if s.Beats < 2 {
			return errors.New("a vibration accent needs at least two beats")
		}
	default:
		return errors.New("unknown vibration accent")
	}
	return nil
}

func (s VibrationSpec) frameStep() int64 {
	// Keep the fastest edges on the frame at half the nominal motor tick.
	// Up to 6 s total span still fits transport.MaxVibrationFramePoints (128).
	if s.cyclic() && s.beatMillis() < 1500 {
		return 50
	}
	return 100
}

func (s VibrationSpec) phraseAt(elapsed float64) float64 {
	phase := math.Mod(elapsed, s.PeriodSeconds*1000) / s.beatMillis()
	beat := int(phase)
	if beat >= max(1, s.Beats) {
		return 0
	}
	phase -= float64(beat)
	if s.RisePercent != 0 && s.RisePercent != 50 {
		rise := float64(s.RisePercent) / 100
		if phase < rise {
			phase *= .5 / rise
		} else {
			phase = .5 + .5*(phase-rise)/(1-rise)
		}
	}
	x := (1 - math.Cos(2*math.Pi*phase)) * .5
	if s.Mode == "pulse" {
		x = smoothVibration(clampVibration((x - .25) * 2))
	}
	// Scale only the excursion above the requested floor. The strongest
	// beat always reaches the authored peak.
	switch s.Accent {
	case "first":
		if beat > 0 {
			x *= .55
		}
	case "build":
		x *= .4 + .6*float64(beat)/float64(s.Beats-1)
	case "fade":
		x *= 1 - .6*float64(beat)/float64(s.Beats-1)
	}
	return x
}

package motion

import (
	"math"
	"slices"

	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

// VibrationResolution approximates the coarsest selected motor, for scoring
// only. Max is always enforced separately by the transport at write time.
type VibrationResolution struct {
	Steps        int
	MaxPercent   int
	OffsetMillis int
}

// SetVibrationResolution updates the preview when motor selection or Max changes.
func (e *Engine) SetVibrationResolution(r VibrationResolution) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.vibrationResolution = r
}

func (r VibrationResolution) step(level float64, last int) int {
	if r.Steps <= 0 || r.MaxPercent <= 0 {
		return int(math.Round(level))
	}
	ceiling := float64(r.MaxPercent) / 100
	return vibration.Quantize(level/100*ceiling, r.Steps, last, ceiling)
}

// Score the entry of the first beat only. Jump size takes priority, then
// near-term step size, continuity of direction and avoiding extended holds.
// Never skip the opening of an accented group to match a later, louder beat.
func (r VibrationResolution) entryPhase(old vibrationPlan, next VibrationSpec, at int64) int64 {
	cursor := at - int64(r.OffsetMillis)
	last, earlier, dwell := -1, 0, 0
	for ms := cursor - 2000; ms < cursor; ms += 100 {
		q := r.step(old.LevelAt(ms), last)
		if q != last {
			dwell = 0
		}
		dwell++
		last = q
		if ms == cursor-600 {
			earlier = q
		}
	}
	floor := r.step(float64(next.MinPercent), -1)
	best := math.Inf(1)
	var offset int64
	// At most 301 candidates, independent of session length and motor count.
	advance := max(int64(10), int64(math.Ceil(next.beatMillis()/300)))
	end := next.beatMillis()
	if next.Beats > 1 || next.RestPercent != 0 {
		// A group must include the first peak. Enter on its rise so a pair
		// cannot start with a missing beat.
		rise := next.RisePercent
		if rise == 0 {
			rise = 50
		}
		end *= float64(rise) / 100
	}
	for phase := int64(0); float64(phase) < end; phase += advance {
		trial := vibrationPlan{spec: next, phaseMillis: phase}
		first := r.step(trial.LevelAt(0), -1)
		if first > max(last, floor) || math.Abs(float64(first-last))*1000 > best {
			continue
		}
		q, peak, held := first, 0., 0
		for i := 1; i <= 5; i++ {
			v := r.step(trial.LevelAt(int64(i)*100), q)
			peak = math.Max(peak, math.Abs(float64(v-q)))
			if v == last && first == last && held == i-1 {
				held++
			}
			q = v
		}
		// A tiered score keeps the first step close even on fine motors.
		score := math.Abs(float64(first-last))*1000 + 10*peak + math.Abs(float64((q-first)-(last-earlier)))
		if held == 5 {
			// Look farther only for a sustained entry, so we can distinguish the
			// beginning of a plateau from its tail without penalizing a true rest.
			for i := 6; i <= 15 && r.step(trial.LevelAt(int64(i)*100), q) == last; i++ {
				held++
			}
		}
		if held > 0 {
			score += float64(max(0, dwell+held-10)) * .2
		}
		if score < best {
			best, offset = score, phase
		}
	}
	return offset
}

// Preview a complete repetition even when Autopilot asks for its next
// choice immediately after admitting a target. Use two nominal tick offsets
// and report the lower number of distinct steps. No changes to user intent.
func (r VibrationResolution) previewLevels(plan *vibrationPlan) int {
	if !plan.spec.cyclic() || r.Steps <= 0 {
		return 0
	}
	window := int64(math.Ceil(plan.spec.PeriodSeconds * 1000))
	fewest := math.MaxInt
	for _, offset := range []int64{0, 50} {
		seen := make(map[int]struct{})
		step := -1
		for ms := offset; ms < window; ms += 100 {
			step = r.step(plan.LevelAt(plan.fromMillis+ms), step)
			seen[step] = struct{}{}
		}
		fewest = min(fewest, len(seen))
	}
	return fewest
}

// VibrationRecord describes a bounded preview of a previously applied
// envelope. It neither reports physical feedback nor carries device identity.
type VibrationRecord struct {
	PreviewLevels int           `json:"cycle_preview_levels,omitempty"`
	Spec          VibrationSpec `json:"pattern"`
	Seconds       int           `json:"played_seconds"`
	Levels        int           `json:"estimated_levels,omitempty"`
	PlateauMS     int           `json:"estimated_longest_hold_ms,omitempty"`
}

func (r VibrationResolution) summarize(plan *vibrationPlan, at int64) VibrationRecord {
	duration := max(int64(0), at-plan.fromMillis)
	row := VibrationRecord{Spec: plan.spec, PreviewLevels: r.previewLevels(plan), Seconds: int((duration + 500) / 1000)}
	if r.Steps <= 0 || plan.spec.Mode == "follow" {
		return row
	}
	seen := make(map[int]struct{})
	last, held := -1, 0
	for ms := at - min(duration, 30000); ms < at; ms += 100 {
		step := r.step(plan.LevelAt(ms), last)
		if step != last {
			held = 0
		}
		held += 100
		row.PlateauMS = max(row.PlateauMS, held)
		seen[step] = struct{}{}
		last = step
	}
	row.Levels = len(seen)
	return row
}

func (e *Engine) rememberVibrationLocked(p *vibrationPlan, at int64) {
	if at-p.fromMillis < 100 {
		return
	}
	if len(e.vibrationHistory) == 3 {
		e.vibrationHistory = e.vibrationHistory[1:]
	}
	e.vibrationHistory = append(e.vibrationHistory, e.vibrationResolution.summarize(p, at))
}

// RecentVibration returns this run's admitted patterns in order, including
// the current one. Prepared proposals never become history until applied.
func (e *Engine) RecentVibration() []VibrationRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running || e.vibration == nil {
		return nil
	}
	at := e.estimatedPlaybackMillisLocked(e.now())
	return append(slices.Clone(e.vibrationHistory), e.vibrationResolution.summarize(e.vibration, at))
}

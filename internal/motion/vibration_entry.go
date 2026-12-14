package motion

import (
	"math"
	"slices"

	"github.com/mapledaemon/MagicHandy/internal/companion"
	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

// VibrationResolution approximates the coarsest selected motor, for scoring
// only. Max is always enforced separately by the transport at write time.
type VibrationResolution struct {
	Steps        int
	MaxPercent   int
	OffsetMillis int
	// Profile is the saved follow conversion, for the follow preview only.
	Profile vibration.Profile
}

// Follow preview window: settle the quantizer first, then count steps.
const (
	followPreviewSettleMillis = 2000
	followPreviewMillis       = 8000
)

// followPreview estimates the distinct motor steps a follow range reaches
// over the coming stroke, through the transport's own renderer, range
// mapping and quantizer. A narrow range on a coarse motor can round to one
// step. Planning feedback only: the transport renders the played frames.
func (r VibrationResolution) followPreview(spec VibrationSpec, at int64, position func(int64) float64) int {
	if r.Steps <= 0 || r.MaxPercent <= 0 || spec.Mode != "follow" || spec.MaxPercent <= 0 || position == nil {
		return 0
	}
	from := max(0, at-vibration.SpeedWindowMillis-100)
	points := make([]companion.Point, 0, (at+followPreviewMillis-from)/25+1)
	for ms := from; ms <= at+followPreviewMillis; ms += 25 {
		points = append(points, companion.Point{TimeMillis: ms, Position: math.Max(0, math.Min(100, position(ms)))})
	}
	var timeline companion.Timeline
	if timeline.Append(points) != nil {
		return 0
	}
	renderer := vibration.NewRenderer(r.Profile)
	// Past the start-up fade, as during steady playback.
	renderer.Restart(float64(from - vibration.FadeMillis))
	ceiling := float64(r.MaxPercent) / 100
	low, high := float64(spec.MinPercent)/100, float64(spec.MaxPercent)/100
	seen := make(map[int]struct{})
	last := -1
	for ms := at; ms <= at+followPreviewMillis; ms += 100 {
		level := 0.0
		if drive, covered := renderer.Drive(&timeline, float64(ms)); covered && drive > 0 {
			level = ceiling * (low + drive*(high-low))
		}
		last = vibration.Quantize(level, r.Steps, last, ceiling)
		if ms >= at+followPreviewSettleMillis {
			seen[last] = struct{}{}
		}
	}
	return len(seen)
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

// Preview complete groups across nominal tick offsets. Measure the
// coarsest selected motor. This is planning feedback only. The actual
// renderer, entry phase, envelope and user's limits remain untouched.
func (r VibrationResolution) previewCycle(plan *vibrationPlan) (int, bool) {
	if !plan.spec.cyclic() || r.Steps <= 0 {
		return 0, false
	}
	spec := plan.spec
	beat := spec.beatMillis()
	accented := spec.Beats > 1 && (spec.Accent == "build" || spec.Accent == "fade" || spec.Accent == "first")
	merged := false
	window := int64(math.Ceil(plan.spec.PeriodSeconds * 1000))
	fewest := math.MaxInt
	for _, offset := range []int64{0, 25, 50, 75} {
		var peaks [6]int
		seen := make(map[int]struct{})
		step := -1
		// Carry quantizer hysteresis through the first cycle. A narrow
		// rise can cross a step once and then never fall far enough to
		// cross back. Count repeating levels only in the second cycle.
		for ms := offset; ms < 2*window; ms += 100 {
			step = r.step(plan.LevelAt(plan.fromMillis+ms), step)
			if ms < window {
				continue
			}
			seen[step] = struct{}{}
			if accented {
				// The current group can start midway through a beat.
				phase := (ms + plan.phaseMillis) % window
				if i := int(float64(phase) / beat); i >= 0 && i < spec.Beats && i < len(peaks) {
					peaks[i] = max(peaks[i], step)
				}
			}
		}
		fewest = min(fewest, len(seen))
		if accented && spec.accentCollapsed(peaks) {
			merged = true
		}
	}
	return fewest, merged
}

func (s VibrationSpec) accentCollapsed(peaks [6]int) bool {
	for i := 1; i < min(s.Beats, len(peaks)); i++ {
		switch s.Accent {
		case "build":
			if peaks[i] <= peaks[i-1] {
				return true
			}
		case "fade":
			if peaks[i] >= peaks[i-1] {
				return true
			}
		case "first":
			if peaks[i] >= peaks[0] {
				return true
			}
		}
	}
	return false
}

// VibrationRecord describes a bounded preview of a previously applied
// envelope. It neither reports physical feedback nor carries device identity.
type VibrationRecord struct {
	AccentMerged  bool          `json:"cycle_accent_may_merge,omitempty"`
	PreviewLevels int           `json:"cycle_preview_levels,omitempty"`
	Spec          VibrationSpec `json:"pattern"`
	Seconds       int           `json:"played_seconds"`
	Levels        int           `json:"estimated_levels,omitempty"`
	PlateauMS     int           `json:"estimated_longest_hold_ms,omitempty"`
	// PositivePlateauMS excludes authored rests and silence. Keep the
	// ordinary hold measure for backwards-compatible session diagnostics.
	PositivePlateauMS int `json:"estimated_positive_plateau_ms,omitempty"`
}

func (r VibrationResolution) summarize(plan *vibrationPlan, at int64) VibrationRecord {
	duration := max(int64(0), at-plan.fromMillis)
	levels, merged := r.previewCycle(plan)
	row := VibrationRecord{Spec: plan.spec, PreviewLevels: levels, AccentMerged: merged, Seconds: int((duration + 500) / 1000)}
	if r.Steps <= 0 || plan.spec.Mode == "follow" {
		return row
	}
	seen := make(map[int]struct{})
	last, held, positive := -1, 0, 0
	for ms := at - min(duration, 30000); ms < at; ms += 100 {
		step := r.step(plan.LevelAt(ms), last)
		if step != last {
			held, positive = 0, 0
		}
		if step > 0 && plan.inActiveBeat(ms) {
			positive += 100
			row.PositivePlateauMS = max(row.PositivePlateauMS, positive)
		} else {
			positive = 0
		}
		held += 100
		row.PlateauMS = max(row.PlateauMS, held)
		seen[step] = struct{}{}
		last = step
	}
	row.Levels = len(seen)
	return row
}

func (p vibrationPlan) inActiveBeat(ms int64) bool {
	if !p.spec.cyclic() {
		return false
	}
	if p.spec.RestPercent == 0 {
		return true
	}
	phase := math.Mod(float64(max(int64(0), ms-p.fromMillis)+p.phaseMillis), p.spec.PeriodSeconds*1000)
	return phase < p.spec.beatMillis()*float64(max(1, p.spec.Beats))
}

func (e *Engine) rememberVibrationLocked(p *vibrationPlan, at int64) {
	if at-p.fromMillis < 100 {
		return
	}
	if len(e.vibrationHistory) == 3 {
		e.vibrationHistory = e.vibrationHistory[1:]
	}
	e.vibrationHistory = append(e.vibrationHistory, e.summarizeVibrationLocked(p, at))
}

// summarizeVibrationLocked adds the follow preview, which needs the stroker
// path, to the envelope summary.
func (e *Engine) summarizeVibrationLocked(p *vibrationPlan, at int64) VibrationRecord {
	row := e.vibrationResolution.summarize(p, at)
	if p.spec.Mode == "follow" && e.plan.ID != "" {
		plan, transition := e.plan, e.transition
		row.PreviewLevels = e.vibrationResolution.followPreview(p.spec, at, func(ms int64) float64 {
			return sampleMotionPath(plan, transition, ms).PositionPercent
		})
	}
	return row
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
	return append(slices.Clone(e.vibrationHistory), e.summarizeVibrationLocked(e.vibration, at))
}

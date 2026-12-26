//go:build magichandy_labs

package motion

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

// Compare the same destinations across profiles, speeds and edit phases.
type fluidFixture struct {
	Name string
	Spec FlowSpec
}

func fluidFixtures(speed int) []fluidFixture {
	s := DefaultFlowSpec()
	s.SpeedPercent = speed
	s.LoopCycles = 16
	s.Seed = 731
	s.VariationMode = "drift"
	short := s
	short.MinPercent, short.MaxPercent, short.RangeFloorPercent, short.RangeCeilingPercent, short.AnchorPercent = 0, 100, 15, 26, 100
	full := layeredSpeedFixture("full", speed)
	alt := layeredTransferFixture()
	alt.SpeedPercent, alt.LoopCycles = speed, 16
	mix := alt
	mix.Layers = append([]FlowLayer(nil), alt.Layers...)
	mix.Layers = append(mix.Layers, FlowLayer{Axis: "range", AmountPercent: 70, PeriodCycles: 5, Shape: "drift"})
	g := DefaultGestureSpec()
	creative := s
	creative.Gesture = &g
	h := g
	h.FocusPercent, h.FocusWidthPercent, h.FocusRoamPercent, h.FocusMixPercent = 100, 18, 0, 100
	tip := s
	tip.Gesture = &h
	k := g
	k.FocusPercent, k.FocusRoamPercent, k.FocusMixPercent, k.VariationPercent = 0, 0, 65, 75
	k.ReboundCount, k.ReboundDecayPercent, k.FocusWidthPercent = 3, 70, 40
	echo := s
	echo.Gesture = &k
	z := g
	z.FasterDirection, z.InertiaPercent, z.ContrastPercent = "tip", 60, 50
	contrast := s
	contrast.Gesture = &z
	paired := layeredSpeedFixture("compound", speed)
	paired.DirectionalPace = &DirectionalPace{80, 100}
	mirrored := layeredSpeedFixture("compound", speed)
	mirrored.Phrase.Strokes[0] = PhraseStroke{0, 28, 2, 100}
	mirrored.DirectionalPace = &DirectionalPace{100, 80}
	// The accents hosted models choose most: a slower way back through a wave
	// of changing lengths, and counted groups that each name their own rate.
	accented := layeredSpeedFixture("full", speed)
	accented.RangeFloorPercent, accented.AnchorPercent, accented.LoopCycles = 36, 100, 16
	accented.Layers = []FlowLayer{{Axis: "range", Shape: "wave", AmountPercent: 100, PeriodCycles: 7}}
	accented.DirectionalPace = &DirectionalPace{66, 100}
	grouped := layeredSpeedFixture("compound", speed)
	grouped.Phrase.Strokes = []PhraseStroke{{70, 100, 2, 100}, {20, 60, 2, 85}, {0, 100, 1, 100}}
	grouped.DirectionalPace = &DirectionalPace{80, 100}
	plain := fullSpeedGesture()
	plain.SpeedPercent, plain.LoopCycles = speed, 16
	return []fluidFixture{{"smooth", full}, {"layered", s}, {"tip", short}, {"alternate", alt}, {"combined", mix}, {"counted", layeredSpeedFixture("compound", speed)}, {"paired", paired}, {"mirrored", mirrored}, {"accented", accented}, {"grouped", grouped}, {"simple", creative}, {"local", tip}, {"rebounds", echo}, {"contrast", contrast}, {"wide", plain}}
}

type steadyMetric struct {
	ID                                                                    string
	Duration                                                              int64
	Knots                                                                 []CurvePoint
	Jerk, RmsJerk, TurnJump, PeakTurnJump, PeakVelocity, PeakAcceleration float64
	Shoulders                                                             int
	Error                                                                 string
}

func measureCurve(plan MotionPlan, id string) steadyMetric {
	c := plan.curve
	cs := c.quintics
	r := steadyMetric{ID: id, Duration: plan.PeriodMillis, Knots: c.authoredKnots}
	f := float64(c.duration) / float64(plan.PeriodMillis) * 1000
	r.Jerk = c.maximumJerkPerMillis3() * f * f * f
	r.PeakVelocity = c.maximumVelocityPerMillis() * f
	r.PeakAcceleration = c.maximumAccelerationPerMillis2() * f * f
	for i, q := range cs {
		// Three point quadrature is exact for the squared quadratic jerk.
		for _, a := range [][2]float64{{.5 - math.Sqrt(.15), 5. / 18}, {.5, 8. / 18}, {.5 + math.Sqrt(.15), 5. / 18}} {
			j := q.jerk(a[0]) * f * f * f
			r.RmsJerk += j * j * q.duration * a[1]
		}
		if !singleCrestJoin(q, q.position(1)-q.position(0)) {
			r.Shoulders++
		}
		if q.velocity(1) == 0 || math.Abs(q.velocity(1)) < 1e-9 {
			delta := math.Abs(q.jerk(1)-cs[(i+1)%len(cs)].jerk(0)) * f * f * f
			r.TurnJump += delta * delta
			r.PeakTurnJump = math.Max(delta, r.PeakTurnJump)
		}
	}
	r.TurnJump = math.Sqrt(r.TurnJump / float64(len(c.authoredKnots)-1))
	r.RmsJerk = math.Sqrt(r.RmsJerk / float64(c.duration))
	return r
}

type wireTrial struct {
	At     int64
	End    int64
	Joined bool
	Path   [][2]float64
	Name   string
	Points [][2]float64
	Error  string
}
type moveMetric struct {
	Wire                          []wireTrial
	ID                            string
	Spliced, Shoulder             bool
	Tiny, Turns, NearStop         int
	PeakRate, PeakA, PeakJ, Ratio float64
	MS, Delay                     int64
	Samples                       [][3]float64
}

// Evaluate the analytic handoff at the selected phase. For the command
// comparison below, let each sampler reach a real append boundary first.
// Its handoff time can differ from both the analytic and the other owners.
// Preserve a failed dispatch in the export for inspection.
func fluidPath(previous, next MotionPlan, at int64, id string) moveMetric {
	requestedTarget := next.Target
	e := Engine{plan: previous}
	e.installEditLocked(previous, nil, &next, at, at-500)
	b := e.transition
	if b == nil {
		return moveMetric{ID: id}
	}
	end := b.endMillis
	r := moveMetric{ID: id, MS: end - at, Spliced: b.stroke != nil}
	if b.stroke != nil {
		r.Delay = b.strokeStartMillis - at
		r.Shoulder = !singleCrestJoin(*b.stroke, b.stroke.position(1)-b.stroke.position(0))
	}
	scanHandoff(&r, previous, next, b, at, end)
	for _, conf := range wireOwners {
		r.Wire = append(r.Wire, wireTrialFor(conf, previous, requestedTarget, at))
	}
	return r
}

// The sampler owners compared at the queued handoff.
type wireOwner struct {
	name          string
	floor, prefer int64
	resolution    float64
	sparse        bool
}

var wireOwners = []wireOwner{{"cloud", 0, 0, 1, true}, {"ble", 0, 0, 1, false}, {"generic", 50, 50, 0, false}, {"intiface", 110, 180, 0, false}}

// scanHandoff measures the analytic path around the handoff every 2 ms:
// small turns, reversals, peaks and time spent near a stop.
func scanHandoff(r *moveMetric, previous, next MotionPlan, b *planTransition, at, end int64) {
	x := func(t int64) float64 { return sampleMotionPath(next, b, t).PositionPercent }
	sign := 0
	lastTurn := 0.
	seen := false
	maxV := math.Max(previous.Perceptual.CommandedPeakVelocityPerSecond, next.Perceptual.CommandedPeakVelocityPerSecond)
	for t := at - 350; t <= end+550; t += 2 {
		pos := x(t)
		v := (x(t+1) - x(t-1)) * 500
		if (t-at)%10 == 0 {
			r.Samples = append(r.Samples, [3]float64{float64(t-at) / 1000, pos, v})
		}
		newSign := curveDirection(v)
		if newSign != 0 && sign != 0 && newSign != sign {
			if seen && t >= at && t <= end+200 && math.Abs(pos-lastTurn) < 2 {
				r.Tiny++
			}
			if t >= at && t <= end {
				r.Turns++
			}
			lastTurn, seen = pos, true
		}
		if newSign != 0 {
			sign = newSign
		}
		if t < at || t > end {
			continue
		}
		acc := math.Abs(x(t+1)-2*pos+x(t-1)) * 1e6
		jerk := math.Abs(x(t+2)-2*x(t+1)+2*x(t-1)-x(t-2)) * 5e8
		r.PeakA = math.Max(r.PeakA, acc)
		r.PeakJ = math.Max(r.PeakJ, jerk)
		r.PeakRate = math.Max(r.PeakRate, math.Abs(v))
		if math.Abs(v) < maxV*.05 {
			r.NearStop += 2
		}
	}
	r.Ratio = r.PeakRate / maxV
}

// wireTrialFor queues the same edit against one sampler owner, starting from
// that owner's own committed append boundary.
func wireTrialFor(conf wireOwner, previous MotionPlan, requestedTarget MotionTarget, at int64) wireTrial {
	w := wireTrial{Name: conf.name}
	owner := Engine{settings: config.DefaultSettings().Motion, plan: previous,
		chunkSize: defaultChunkSize, sampleInterval: defaultSampleInterval, preservePlanKnots: true, maximumChunkPoints: 100, positionResolutionPercent: conf.resolution,
		minimumPointIntervalMillis: conf.floor, preferredPointIntervalMillis: conf.prefer, preferSparseGeneratedMotion: conf.sparse}
	owner.settings.HandyModel = previous.timingModel
	owner.settings.SpeedMinPercent, owner.settings.SpeedMaxPercent = 1, 100
	owner.plan.fitStrokeInterval(conf.floor)
	prior := owner.plan
	// Build the unmodified committed append and derive its actual cutoff.
	first, err := owner.nextMotionSamplesLocked()
	for err == nil && owner.nextSampleMillis < at && owner.nextSampleMillis <= 10000 {
		first, err = owner.nextMotionSamplesLocked()
	}
	if err != nil {
		w.Error = "old: " + err.Error()
		return w
	}
	anchor := owner.nextSampleMillis
	updated := prior.Retarget("edit", requestedTarget, owner.settings, anchor, time.Unix(0, 0))
	owner.installEditLocked(prior, nil, &updated, anchor, anchor-500)
	stop := anchor + 750
	if owner.transition != nil {
		stop = owner.transition.endMillis
		w.Joined = owner.transition.stroke != nil
	}
	w.At, w.End = anchor, stop-anchor
	for t := anchor - 250; t <= stop+500; t += 10 {
		w.Path = append(w.Path, [2]float64{float64(t - anchor), sampleMotionPath(updated, owner.transition, t).PositionPercent})
	}
	appendWirePoints(&w, first, anchor, conf.resolution)
	for owner.nextSampleMillis < stop+1000 {
		chunk, err := owner.nextMotionSamplesLocked()
		if err != nil {
			w.Error = err.Error()
			break
		}
		appendWirePoints(&w, chunk, anchor, conf.resolution)
	}
	return w
}

func appendWirePoints(w *wireTrial, samples []MotionSample, anchor int64, resolution float64) {
	for _, q := range samples {
		val := q.PositionPercent
		if resolution > 0 {
			val = quantizedMotionPosition(val, resolution)
		}
		w.Points = append(w.Points, [2]float64{float64(q.TimeMillis - anchor), val})
	}
}

// TestStrokerMatrix exports commanded estimates and in-memory sampler points.
// It never constructs a transport, connects a device or starts a run.
func TestStrokerMatrix(t *testing.T) {
	root := os.Getenv("MAGICHANDY_STROKER_REVIEW_DIR")
	if root == "" {
		t.Skip("set MAGICHANDY_STROKER_REVIEW_DIR to export an inert review")
	}
	if err := os.MkdirAll(root, 0o700); err != nil { // #nosec G703 -- explicit local evaluation output
		t.Fatal(err)
	}
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	var stats []steadyMetric
	var paths []moveMetric
	var atlas []Review
	for _, model := range []string{config.HandyModelOriginal, config.HandyModel2Standard, config.HandyModel2Pro} {
		settings.HandyModel = model
		for _, speed := range []int{12, 27, 42, 75} {
			plans := map[string]MotionPlan{}
			for _, tc := range fluidFixtures(speed) {
				id := fmt.Sprintf("%s/%d/%s", model, speed, tc.Name)
				target, err := FlowTarget(tc.Spec, settings)
				if err != nil {
					t.Fatal(id, err)
				}
				plan := NewMotionPlan(id, target, settings, 0, 0, time.Unix(0, 0))
				plans[tc.Name] = plan
				if err := plan.compilationError(); err != nil {
					t.Fatal(id, err)
				}
				m := measureCurve(plan, id)
				a := speedSupportCloudReview(target, settings)
				a.ID = id
				a.Name = tc.Name
				a.Group = model
				atlas = append(atlas, a)
				m.Error = a.Error
				stats = append(stats, m)
			}
			for _, pair := range [][2]string{{"smooth", "smooth"}, {"layered", "layered"}, {"counted", "counted"}, {"paired", "paired"}, {"mirrored", "mirrored"}, {"layered", "paired"}, {"paired", "smooth"}, {"accented", "accented"}, {"grouped", "grouped"}, {"layered", "accented"}, {"accented", "grouped"}, {"grouped", "smooth"}, {"alternate", "tip"}, {"tip", "smooth"}, {"layered", "combined"}, {"simple", "simple"}, {"local", "local"}, {"simple", "rebounds"}, {"local", "wide"}, {"wide", "local"}, {"simple", "contrast"}} {
				old, after := plans[pair[0]], plans[pair[1]]
				target := after.Target
				if pair[0] == pair[1] {
					copySpec := *CloneFlowSpec(target.Flow)
					copySpec.SpeedPercent = map[int]int{12: 40, 27: 17, 42: 63, 75: 28}[speed]
					var err error
					target, err = FlowTarget(copySpec, settings)
					if err != nil {
						t.Fatal(err)
					}
				}
				for i, f := range []float64{.015, .17, .31, .43, .71, .93} {
					at := int64(float64(old.PeriodMillis) * f)
					next := old.Retarget("next", target, settings, at, time.Unix(0, 0))
					r := fluidPath(old, next, at, fmt.Sprintf("%s/%d/%s-%s/%d", model, speed, pair[0], pair[1], i))
					paths = append(paths, r)
				}
			}
		}
	}
	sort.Slice(paths, func(i, j int) bool { return paths[i].ID < paths[j].ID })
	for name, v := range map[string]any{"plans": stats, "joins": paths, "atlas": map[string]any{"entries": atlas}} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name+".json"), b, 0o600); err != nil { // #nosec G703 -- explicit local evaluation output
			t.Fatal(err)
		}
	}
}

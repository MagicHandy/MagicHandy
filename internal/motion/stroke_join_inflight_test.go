package motion

import (
	"math"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

type inFlightPlans struct {
	settings   config.MotionSettings
	a, b, c, d MotionPlan
}

func newInFlightPlans(t *testing.T) inFlightPlans {
	t.Helper()
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	plan := func(shape string, speed int) MotionPlan {
		target, err := FlowTarget(layeredSpeedFixture(shape, speed), settings)
		if err != nil {
			t.Fatal(err)
		}
		return NewMotionPlan(shape, target, settings, 0, 0, time.Unix(0, 0))
	}
	return inFlightPlans{settings: settings, a: plan("full", 25), b: plan("short", 32), c: plan("compound", 40), d: plan("full", 45)}
}

// queuedJoin finds an edit from a to b whose join waits for the current
// stroke, so a second edit can arrive before it begins.
func (p inFlightPlans) queuedJoin(t *testing.T) (int64, MotionPlan, *planTransition) {
	t.Helper()
	for start := int64(2000); start < 9000; start += 13 {
		next := p.a.Retarget("b", p.b.Target, p.settings, start, time.Unix(0, 0))
		join := layeredTurnTransition(p.a, nil, &next, start)
		if join != nil && join.stroke != nil && join.strokeStartMillis-start >= 40 {
			return start, next, join
		}
	}
	t.Fatal("no queued join in the search range")
	return 0, MotionPlan{}, nil
}

// checkJoinedPath compares the edited path with the path already committed
// before the handoff, and bounds its speed after the handoff.
func checkJoinedPath(t *testing.T, label string, before func(int64) float64, after func(int64) float64, handoff, end int64, peak float64) {
	t.Helper()
	for at := handoff - 200; at < handoff; at++ {
		if math.Abs(before(at)-after(at)) > 1e-9 {
			t.Fatalf("%s: the edit changed the committed path at %dms", label, at)
		}
	}
	for at := handoff; at <= end+300; at++ {
		if speed := math.Abs(after(at+1)-after(at-1)) * 500; speed > peak*1.05 {
			t.Fatalf("%s: %.1f%%/s at %dms exceeds the plans' peak %.1f%%/s", label, speed, at, peak)
		}
	}
}

func peakOf(plans ...MotionPlan) float64 {
	peak := 0.0
	for _, plan := range plans {
		peak = math.Max(peak, plan.Perceptual.CommandedPeakVelocityPerSecond)
	}
	return peak
}

// An edit before a queued join begins joins from the motion still playing.
// The queued join and its target never play.
func TestEditBeforeAQueuedJoinStartsFromThePlayingMotion(t *testing.T) {
	p := newInFlightPlans(t)
	first, b, queued := p.queuedJoin(t)
	handoff := first + (queued.strokeStartMillis-first)/2
	c := b.Retarget("c", p.c.Target, p.settings, handoff, time.Unix(0, 0))
	join := joinStrokePlans(b, queued, &c, handoff)
	if join == nil || join.stroke == nil {
		t.Fatal("the edit fell back to a crossfade")
	}
	if join.previousPlan.ID != p.a.ID || join.previousTransition != nil {
		t.Fatal("the edit kept the queued join that never began")
	}
	checkJoinedPath(t, "queued", func(at int64) float64 { return sampleMotionPath(b, queued, at).PositionPercent },
		func(at int64) float64 { return sampleMotionPath(c, join, at).PositionPercent }, handoff, join.endMillis, peakOf(p.a, c))
}

// An edit during a join that has begun lets it finish, then joins from its
// target. The handoff is unchanged.
func TestEditDuringAJoinLetsItFinish(t *testing.T) {
	p := newInFlightPlans(t)
	first, b, active := p.queuedJoin(t)
	handoff := active.strokeStartMillis + (active.endMillis-active.strokeStartMillis)/2
	if handoff <= first || handoff >= active.endMillis {
		t.Skip("the join is too short to interrupt")
	}
	c := b.Retarget("c", p.c.Target, p.settings, handoff, time.Unix(0, 0))
	join := joinStrokePlans(b, active, &c, handoff)
	if join == nil || join.stroke == nil {
		t.Fatal("the edit fell back to a crossfade")
	}
	if join.startMillis != handoff || join.strokeStartMillis < active.endMillis || join.previousTransition != active || join.previousPlan.ID != b.ID {
		t.Fatalf("the edit did not wait for the join under way: %+v", join)
	}
	checkJoinedPath(t, "under way", func(at int64) float64 { return sampleMotionPath(b, active, at).PositionPercent },
		func(at int64) float64 { return sampleMotionPath(c, join, at).PositionPercent }, handoff, join.endMillis, peakOf(p.a, b, c))

	// A third edit before that second join begins drops it as well.
	third := handoff + (active.endMillis-handoff)/2
	if third <= handoff {
		t.Skip("no time for a third edit")
	}
	d := c.Retarget("d", p.d.Target, p.settings, third, time.Unix(0, 0))
	last := joinStrokePlans(c, join, &d, third)
	if last == nil || last.stroke == nil {
		t.Fatal("the third edit fell back to a crossfade")
	}
	if last.previousTransition != active || last.previousPlan.ID != b.ID {
		t.Fatal("the third edit played the dropped join into its target")
	}
	checkJoinedPath(t, "third", func(at int64) float64 { return sampleMotionPath(c, join, at).PositionPercent },
		func(at int64) float64 { return sampleMotionPath(d, last, at).PositionPercent }, third, last.endMillis, peakOf(p.a, b, d))
}

// A crossfade starts on the first unsent millisecond. If the old path crosses
// a whole percent within it, no command can reach the start, and pinning it
// stopped playback.
func TestCrossfadeStartAfterTheSentTailNeedNotBeReached(t *testing.T) {
	p := newInFlightPlans(t)
	fast, err := FlowTarget(layeredSpeedFixture("full", 60), p.settings)
	if err != nil {
		t.Fatal(err)
	}
	previous := NewMotionPlan("fast", fast, p.settings, 0, 0, time.Unix(0, 0))
	released, kept := 0, 0
	for handoff := int64(2000); handoff < 4000 && (released == 0 || kept == 0); handoff++ {
		tail := previous.SampleAt(handoff - 1)
		crosses := math.Round(tail.PositionPercent) != math.Round(previous.SampleAt(handoff).PositionPercent)
		if (crosses && released > 0) || (!crosses && kept > 0) {
			continue
		}
		next := previous.Retarget("next", p.b.Target, p.settings, handoff, time.Unix(0, 0))
		engine := &Engine{plan: next, transition: newPlanTransition(previous, nil, handoff), nextSampleMillis: handoff, lastSample: &tail,
			settings: p.settings, preservePlanKnots: true, positionResolutionPercent: 1,
			sampleInterval: defaultSampleInterval, chunkSize: defaultChunkSize, maximumChunkPoints: 100}
		points, err := engine.nextMotionSamplesLocked()
		if err != nil {
			t.Fatalf("handoff %dms: %v", handoff, err)
		}
		if crosses {
			released++
			if points[0].TimeMillis == handoff {
				t.Fatal("the unreachable handoff was still sent")
			}
			// The incoming plan's own turn at the handoff has no weight yet.
			atKnot := NewMotionPlan("next", p.b.Target, p.settings, 0, handoff, time.Unix(0, 0))
			if len(atKnot.knotTimesBetween(handoff, handoff+1)) == 0 {
				t.Fatal("the incoming plan has no turn at the handoff")
			}
			engine.plan, engine.transition, engine.nextSampleMillis, engine.lastSample = atKnot, newPlanTransition(previous, nil, handoff), handoff, &tail
			if points, err = engine.nextMotionSamplesLocked(); err != nil || points[0].TimeMillis == handoff {
				t.Fatalf("handoff %dms with an incoming turn: %v", handoff, err)
			}
		} else {
			kept++
			if points[0].TimeMillis != handoff {
				t.Fatal("a reachable crossfade start lost its exact handoff")
			}
		}
	}
	if released == 0 || kept == 0 {
		t.Fatal("the search found no handoff of each kind", released, kept)
	}
}

package modes

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func comebackFlow(anchor int) *motion.FlowSpec {
	spec := motion.DefaultFlowSpec()
	spec.AnchorPercent = anchor
	return &spec
}

type comebackRun struct {
	*testing.T
	engine  *fakeEngine
	clock   *fakeClock
	decider *fakeDecider
	manager *Manager
}

// newComebackRun plays anchor 0 at 60%, then a three-second change to anchor
// 100 at 30% inside a 20-second stretch, then anchor 50.
func newComebackRun(t *testing.T) *comebackRun {
	t.Helper()
	r := &comebackRun{T: t, engine: &fakeEngine{}, clock: &fakeClock{now: time.Unix(1000, 0)}, decider: &fakeDecider{decisions: []Decision{
		{Segment: Segment{Flow: comebackFlow(0), SpeedPercent: 60}, NextCheck: 30 * time.Second},
		{Segment: Segment{Flow: comebackFlow(100), SpeedPercent: 30}, NextCheck: 20 * time.Second, ReturnAfter: 3 * time.Second},
		{Segment: Segment{Flow: comebackFlow(50), SpeedPercent: 45}, NextCheck: 100 * time.Second},
	}}}
	r.manager = newAutopilotManager(t, r.engine, r.clock, r.decider, &announceLog{})
	if _, err := r.manager.Start(context.Background(), ModeAutopilot); err != nil {
		t.Fatal(err)
	}
	waitForAutonomousStart(t, r.manager, r.engine)
	return r
}

func (r *comebackRun) playing() (int, int) {
	target := r.engine.Snapshot().Target
	return target.Flow.AnchorPercent, target.SpeedPercent
}

// advance moves the clock in quarter seconds, as the scheduler ticks.
func (r *comebackRun) advance(seconds float64) {
	for range int(seconds * 4) {
		r.clock.Advance(250 * time.Millisecond)
		time.Sleep(6 * time.Millisecond)
	}
}

func (r *comebackRun) reachAccent() {
	r.Helper()
	for range 200 {
		if anchor, _ := r.playing(); anchor == 100 {
			return
		}
		r.advance(.5)
	}
	r.Fatal("the brief change never played")
}

// A dip or accent ends by itself after a few seconds, which no second model
// answer could do in time. The stretch keeps its length, the next decision
// builds on the motion that came back, and that motion is not counted as new.
func TestBriefChangeReturnsByItself(t *testing.T) {
	r := newComebackRun(t)
	r.reachAccent()
	calls := r.decider.callCount()
	r.advance(2)
	if anchor, _ := r.playing(); anchor != 100 || r.decider.callCount() != calls {
		t.Fatalf("anchor %d after 2 s with %d more decisions, want the change still playing", anchor, r.decider.callCount()-calls)
	}
	r.advance(2)
	if anchor, speed := r.playing(); anchor != 0 || speed != 60 {
		t.Fatalf("playing anchor %d at %d%%, want the interrupted motion back", anchor, speed)
	}
	r.manager.mu.Lock()
	speed := r.manager.motion.segment.SpeedPercent
	r.manager.mu.Unlock()
	if speed != 60 {
		t.Fatalf("the schedule still describes the brief change at %d%%", speed)
	}
	r.advance(20)
	if anchor, _ := r.playing(); anchor != 50 {
		t.Fatalf("playing anchor %d after the stretch, want the next decision", anchor)
	}

	r.decider.mu.Lock()
	next := r.decider.inputs[2]
	r.decider.mu.Unlock()
	if next.CurrentFlow == nil || next.CurrentFlow.AnchorPercent != 0 || next.SecondsAtCurrentPhrase < 30 {
		t.Fatalf("the next decision saw %+v after %d s, want the returned motion with its age", next.CurrentFlow, next.SecondsAtCurrentPhrase)
	}
	if !slices.Equal(next.RecentCheckSeconds, []int{30, 20}) || !slices.Equal(next.RecentReturnSeconds, []int{0, 3}) {
		t.Fatalf("timing memory = %v, %v", next.RecentCheckSeconds, next.RecentReturnSeconds)
	}
	if len(next.RecentScores) != 1 || next.RecentScores[0].Flow.AnchorPercent != 100 || next.RecentScores[0].PlayedSeconds > 4 {
		t.Fatalf("recent scores = %+v, want only the brief change", next.RecentScores)
	}
}

// Everything a person does outranks the return.
func TestPersonOutranksAComeback(t *testing.T) {
	t.Run("new motion from chat", func(t *testing.T) {
		r := newComebackRun(t)
		r.reachAccent()
		wanted := motion.MotionTarget{Flow: comebackFlow(75), SpeedPercent: 50}
		generation := r.manager.PrepareChatTarget()
		if _, err := r.engine.ApplyTarget(t.Context(), wanted, "chat"); err != nil {
			t.Fatal(err)
		}
		if !r.manager.NotifyChatTarget(generation, wanted) {
			t.Fatal("chat target was not adopted")
		}
		r.advance(5)
		if anchor, _ := r.playing(); anchor == 0 {
			t.Fatal("the comeback replaced the motion the person asked for")
		}
	})
	t.Run("chat that leaves motion alone", func(t *testing.T) {
		r := newComebackRun(t)
		r.reachAccent()
		activity := r.manager.NotifyChatActivity()
		r.advance(6)
		if anchor, _ := r.playing(); anchor != 100 {
			t.Fatal("motion changed under a chat turn that was reading it")
		}
		r.manager.ReconsiderAfterChat()
		r.manager.NotifyChatActivityComplete(activity)
		waitFor(t, time.Second, func() bool { return slices.Contains(r.engine.appliedReasons(), "autopilot_return") })
	})
	t.Run("asked to stay exactly like this", func(t *testing.T) {
		r := newComebackRun(t)
		r.reachAccent()
		activity := r.manager.NotifyChatActivity()
		r.manager.KeepBriefChange()
		r.manager.ReconsiderAfterChat()
		r.manager.NotifyChatActivityComplete(activity)
		r.advance(5)
		if slices.Contains(r.engine.appliedReasons(), "autopilot_return") {
			t.Fatal("the motion the person asked to keep was taken away")
		}
	})
	t.Run("pause", func(t *testing.T) {
		r := newComebackRun(t)
		r.reachAccent()
		finish, admitted := r.manager.BeginUserPause()
		if !admitted {
			t.Fatal("pause refused")
		}
		r.engine.mu.Lock()
		r.engine.paused = true
		r.engine.mu.Unlock()
		finish(true)
		r.advance(10)
		if slices.Contains(r.engine.appliedReasons(), "autopilot_return") {
			t.Fatal("a paused run was retargeted")
		}
	})
	t.Run("stop", func(t *testing.T) {
		r := newComebackRun(t)
		r.reachAccent()
		r.manager.NotifyUserStop()
		r.advance(5)
		if slices.Contains(r.engine.appliedReasons(), "autopilot_return") {
			t.Fatal("a comeback played after Stop")
		}
	})
}

// A failed return leaves an ordinary score playing and asks for a decision at
// once, instead of holding the brief change to the end of the stretch.
func TestFailedComebackDecidesAgain(t *testing.T) {
	r := newComebackRun(t)
	r.reachAccent()
	calls := r.decider.callCount()
	r.engine.mu.Lock()
	r.engine.targetErr = errors.New("append failed")
	r.engine.mu.Unlock()
	r.advance(4)
	r.engine.mu.Lock()
	r.engine.targetErr = nil
	r.engine.mu.Unlock()
	waitFor(t, time.Second, func() bool { return r.decider.callCount() > calls })
}

func TestBriefChangeIsBoundedAndOptional(t *testing.T) {
	manager := newAutopilotManager(t, &fakeEngine{}, &fakeClock{now: time.Unix(0, 0)}, &fakeDecider{}, nil)
	now := time.Unix(50, 0)
	manager.mu.Lock()
	defer manager.mu.Unlock()
	for requested, bounds := range map[time.Duration][2]time.Duration{
		time.Millisecond: {config.AutopilotReturnMinSeconds * time.Second, config.AutopilotReturnMinSeconds * time.Second},
		5 * time.Second:  {4400 * time.Millisecond, 5600 * time.Millisecond},
		time.Hour:        {config.AutopilotReturnMaxSeconds * time.Second, config.AutopilotReturnMaxSeconds * time.Second},
	} {
		duration := manager.armComebackLocked(now, &segmentChoice{returnAfter: requested, comeback: &comeback{}}, 2*time.Second)
		brief := manager.motion.comeback.at.Sub(now)
		if brief < bounds[0] || brief > bounds[1] || duration < brief+comebackTail {
			t.Fatalf("asked for %s: change plays %s of a %s stretch", requested, brief, duration)
		}
	}
	if duration := manager.armComebackLocked(now, &segmentChoice{}, 7*time.Second); duration != 7*time.Second || manager.motion.comeback != nil {
		t.Fatal("an ordinary change was given an end")
	}

	engine := &fakeEngine{running: true, target: motion.MotionTarget{Flow: comebackFlow(0), SpeedPercent: 60}}
	manager.motion.segment = Segment{Flow: comebackFlow(0), SpeedPercent: 60}
	manager.mu.Unlock()
	defer manager.mu.Lock()
	same := segmentChoice{source: "model", returnAfter: 3 * time.Second, segment: Segment{Flow: comebackFlow(0), SpeedPercent: 60}}
	if manager.comebackFor(engine, same) != nil {
		t.Fatal("an unchanged score has nothing to return to")
	}
	same.segment.SpeedPercent = 40
	if manager.comebackFor(engine, same) == nil {
		t.Fatal("a brief change of pace alone lost its return")
	}
	same.source = "hold"
	if manager.comebackFor(engine, same) != nil {
		t.Fatal("a hold was given a return")
	}
}

func (f *fakeEngine) appliedReasons() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reasons...)
}

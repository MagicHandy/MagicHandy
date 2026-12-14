package transport

import (
	"context"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

func TestVibratorIndependentEnvelopeAndCoverage(t *testing.T) {
	f := newVibratorFixture(t, nil)
	run := f.selectAndArm(.4, vibration.FollowSteady)
	command := strokeCommand("independent", 10_000)
	command.Vibration = &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 0, LevelPercent: 50}, {TimeMillis: 4000, LevelPercent: 50}}}
	if _, err := run.AppendPoints(t.Context(), command); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Play(t.Context(), PlayCommand{StreamID: command.StreamID}); err != nil {
		t.Fatal(err)
	}
	f.pace(3 * time.Second)
	for _, level := range lastScalars(t, f.server) {
		if level != .2 {
			t.Fatalf("50%% of armed40%% = %v", level)
		}
	}
	// Linear coverage remains long, but independent output must stop at its own tail.
	f.pace(2 * time.Second)
	for _, level := range lastScalars(t, f.server) {
		if level != 0 {
			t.Fatal("missing scalar coverage retained output")
		}
	}
}

func TestVibratorEnvelopeRevisionFencesPreparedOutput(t *testing.T) {
	f := newVibratorFixture(t, nil)
	run := f.selectAndArm(.4, vibration.FollowSteady)
	command := strokeCommand("independent", 10_000)
	_, _ = run.AppendPoints(t.Context(), command)
	_, _ = run.Play(t.Context(), PlayCommand{StreamID: command.StreamID})
	f.clock.Advance(3 * time.Second)
	f.vibrator.mu.Lock()
	prepared, ok := f.vibrator.composeLocked(f.clock.Now())
	f.vibrator.mu.Unlock()
	if !ok {
		t.Fatal("missing prepared level")
	}
	frame := AppendPointsCommand{StreamID: command.StreamID, Vibration: &VibrationFrame{Revision: 2, Points: []TimedLevel{{TimeMillis: 0}, {TimeMillis: 10_000}}}}
	if _, err := run.AppendPoints(t.Context(), frame); err != nil {
		t.Fatal(err)
	}
	f.vibrator.send(context.Background(), prepared)
	f.pace(0)
	for _, level := range lastScalars(t, f.server) {
		if level != 0 {
			t.Fatal("old command crossed envelope off")
		}
	}
	frame.Vibration.Revision = 1
	if _, err := run.AppendPoints(t.Context(), frame); err == nil {
		t.Fatal("old frame replaced newer envelope")
	}
}

func TestVibratorRejectsWholeAppendBeforeChangingEitherLane(t *testing.T) {
	f := newVibratorFixture(t, nil)
	run := f.selectAndArm(.4, vibration.FollowSteady)
	initial := strokeCommand("current", 10_000)
	if _, err := run.AppendPoints(t.Context(), initial); err != nil {
		t.Fatal(err)
	}
	for _, stream := range []string{"current", "replacement"} {
		bad := strokeCommand(stream, 20_000)
		bad.Vibration = &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 1, LevelPercent: 50}, {TimeMillis: 0, LevelPercent: 50}}}
		if _, err := run.AppendPoints(t.Context(), bad); err == nil {
			t.Fatal("unordered envelope accepted")
		}
		f.vibrator.mu.Lock()
		tail, _ := f.vibrator.stream.timeline.End()
		id, independent := f.vibrator.stream.id, f.vibrator.stream.independent
		f.vibrator.mu.Unlock()
		if tail != 10_000 || id != "current" || independent {
			t.Fatalf("partial append: %s %d %t", id, tail, independent)
		}
	}
}

func TestLinkedVibratorSurvivesTransientStarvingAndLatchesStarved(t *testing.T) {
	f := newVibratorFixture(t, nil)
	run := f.selectAndArm(.4, vibration.FollowSteady)
	handy := NewFake()
	linked := NewLinkedSession([]LinkedParticipant{
		{ID: "handy", Label: "Handy", Transport: handy},
		{ID: "vibrator", Label: "Vibrator", Transport: run},
	}, false)

	command := strokeCommand("cloud-spike", 20_000)
	command.Vibration = &VibrationFrame{
		Revision: 1,
		Points: []TimedLevel{
			{TimeMillis: 0, LevelPercent: 60},
			{TimeMillis: 4000, LevelPercent: 60},
		},
	}
	if _, err := linked.AppendPoints(t.Context(), command); err != nil {
		t.Fatal(err)
	}
	if _, err := linked.Play(t.Context(), PlayCommand{StreamID: command.StreamID}); err != nil {
		t.Fatal(err)
	}
	f.pace(3 * time.Second)
	if state := f.vibrator.Status().PlaybackState; state != "playing" {
		t.Fatalf("covered state = %q, want playing", state)
	}

	// Simulate a brief Cloud REST latency spike that lets the vibrator envelope
	// run dry by 400 ms (within vibratorStarveAfter = 750 ms). Output silences
	// immediately, but FanOut must not permanently latch during the grace window.
	f.pace(1520 * time.Millisecond) // stream_ms ~4400 ms (> 4000 ms tail)
	if state := f.vibrator.Status().PlaybackState; state != "starving" {
		t.Fatalf("grace state = %q, want starving", state)
	}
	for _, level := range lastScalars(t, f.server) {
		if level != 0 {
			t.Fatalf("motor kept vibrating while starving: %v", level)
		}
	}
	if diag := linked.Diagnostics(); diag.PlaybackState != "playing" || !diag.Connected || diag.LastError != "" {
		t.Fatalf("FanOut latched prematurely during transient starving grace: %+v", diag)
	}

	// Fresh covering points arrive 400 ms later (still within grace): coverage
	// must recover synchronously inside AppendPoints before the next pacer tick.
	f.clock.Advance(400 * time.Millisecond) // stream_ms ~4800 ms (< 750 ms uncovered)
	refill := AppendPointsCommand{
		StreamID: command.StreamID,
		Vibration: &VibrationFrame{
			Revision: 1,
			Points: []TimedLevel{
				{TimeMillis: 4300, LevelPercent: 60},
				{TimeMillis: 8000, LevelPercent: 60},
			},
		},
	}
	res, err := linked.AppendPoints(t.Context(), refill)
	if err != nil {
		t.Fatalf("refill after transient starving failed: %v", err)
	}
	if res.Status != "playing" {
		t.Fatalf("refill result status = %q, want playing", res.Status)
	}
	if state := f.vibrator.Status().PlaybackState; state != "playing" {
		t.Fatalf("state immediately after refill = %q, want playing", state)
	}
	if diag := linked.Diagnostics(); diag.PlaybackState != "playing" || diag.LastError != "" {
		t.Fatalf("FanOut state after recovery = %+v, want playing", diag)
	}

	// Exhausting past vibratorStarveAfter must reach terminal "starved" and
	// latch FanOut as "starved" (not masked as "stale").
	f.pace(3600 * time.Millisecond) // stream_ms ~8400 ms -> starving begins
	f.pace(800 * time.Millisecond)  // past 750 ms grace -> starved
	if state := f.vibrator.Status().PlaybackState; state != "starved" {
		t.Fatalf("post-grace state = %q, want starved", state)
	}
	if diag := linked.Diagnostics(); diag.PlaybackState != "starved" || diag.LastError == "" {
		t.Fatalf("FanOut post-grace diagnostics = %+v, want starved with error", diag)
	}
}

type stateOverrideOwner struct {
	*Fake
	state string
}

func (o *stateOverrideOwner) Diagnostics() TransportDiagnostics {
	d := o.Fake.Diagnostics()
	if o.state != "" {
		d.PlaybackState = o.state
	}
	return d
}

func TestLinkedPrimaryStarvingStillLatchesImmediately(t *testing.T) {
	primary := &stateOverrideOwner{Fake: NewFake()}
	companion := NewFake()
	linked := NewLinkedSession([]LinkedParticipant{
		{ID: "handy", Label: "Handy", Transport: primary},
		{ID: "vibrator", Label: "Vibrator", Transport: companion},
	}, false)
	if _, err := linked.AppendPoints(t.Context(), strokeCommand("s", 5000)); err != nil {
		t.Fatal(err)
	}
	if _, err := linked.Play(t.Context(), PlayCommand{StreamID: "s"}); err != nil {
		t.Fatal(err)
	}
	primary.state = "starving"
	if diag := linked.Diagnostics(); diag.PlaybackState != "starved" || diag.LastError == "" {
		t.Fatalf("primary starving in linked session = %+v, want starved latch", diag)
	}
}

func TestVibratorGraceBoundaryStrict750ms(t *testing.T) {
	t.Run("recovers at 749ms", func(t *testing.T) {
		f := newVibratorFixture(t, nil)
		run := f.selectAndArm(.4, vibration.FollowSteady)
		cmd := strokeCommand("grace-749", 20_000)
		cmd.Vibration = &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 0, LevelPercent: 60}, {TimeMillis: 2000, LevelPercent: 60}}}
		if _, err := run.AppendPoints(t.Context(), cmd); err != nil {
			t.Fatal(err)
		}
		if _, err := run.Play(t.Context(), PlayCommand{StreamID: cmd.StreamID}); err != nil {
			t.Fatal(err)
		}
		f.pace(2500 * time.Millisecond) // enters starving at t0
		if got := f.vibrator.Status().PlaybackState; got != "starving" {
			t.Fatalf("initial uncovered state = %q, want starving", got)
		}
		f.clock.Advance(749 * time.Millisecond)
		res, err := run.AppendPoints(t.Context(), AppendPointsCommand{
			StreamID:  cmd.StreamID,
			Vibration: &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 2000, LevelPercent: 60}, {TimeMillis: 8000, LevelPercent: 60}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != "playing" || f.vibrator.Status().PlaybackState != "playing" {
			t.Fatalf("749ms refill did not recover: result=%q status=%q", res.Status, f.vibrator.Status().PlaybackState)
		}
	})

	for _, tc := range []struct {
		name      string
		prePace   time.Duration
		finalWait time.Duration
	}{
		{name: "terminal at exact 750ms", prePace: 0, finalWait: 750 * time.Millisecond},
		{name: "terminal at 775ms after 700ms pacer tick", prePace: 700 * time.Millisecond, finalWait: 75 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVibratorFixture(t, nil)
			run := f.selectAndArm(.4, vibration.FollowSteady)
			cmd := strokeCommand("grace-expired", 20_000)
			cmd.Vibration = &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 0, LevelPercent: 60}, {TimeMillis: 2000, LevelPercent: 60}}}
			if _, err := run.AppendPoints(t.Context(), cmd); err != nil {
				t.Fatal(err)
			}
			if _, err := run.Play(t.Context(), PlayCommand{StreamID: cmd.StreamID}); err != nil {
				t.Fatal(err)
			}
			f.pace(2500 * time.Millisecond) // enters starving at t0
			if tc.prePace > 0 {
				f.pace(tc.prePace)
				if got := f.vibrator.Status().PlaybackState; got != "starving" {
					t.Fatalf("pre-deadline state = %q, want starving", got)
				}
			}
			f.clock.Advance(tc.finalWait)
			if got := run.Diagnostics().PlaybackState; got != "starved" {
				t.Fatalf("diagnostics at/after 750ms deadline = %q, want starved", got)
			}
			// Late covering append (same revision, then newer revision) must NOT resurrect playback.
			for _, rev := range []uint64{1, 2} {
				res, err := run.AppendPoints(t.Context(), AppendPointsCommand{
					StreamID:  cmd.StreamID,
					Vibration: &VibrationFrame{Revision: rev, Points: []TimedLevel{{TimeMillis: 2000, LevelPercent: 60}, {TimeMillis: 12_000, LevelPercent: 60}}},
				})
				if err != nil {
					t.Fatal(err)
				}
				if res.Status != "starved" || f.vibrator.Status().PlaybackState != "starved" {
					t.Fatalf("rev %d resurrected starved vibrator: result=%q status=%q", rev, res.Status, f.vibrator.Status().PlaybackState)
				}
				f.pace(100 * time.Millisecond)
				for _, level := range lastScalars(t, f.server) {
					if level != 0 {
						t.Fatalf("rev %d emitted nonzero level %v after terminal starvation", rev, level)
					}
				}
			}
		})
	}
}

func TestLinkedVibratorGraceInVibrationOnlyAndContinueHealthy(t *testing.T) {
	t.Run("vibration-only run honors grace and latches starved after expiry", func(t *testing.T) {
		f := newVibratorFixture(t, nil)
		run := f.selectAndArm(.4, vibration.FollowSteady)
		handy := NewFake()
		linked := NewLinkedSession([]LinkedParticipant{
			{ID: "handy", Label: "Handy", Transport: handy},
			{ID: "vibrator", Label: "Vibrator", Transport: run},
		}, false)
		cmd := strokeCommand("vib-only", 20_000)
		cmd.VibrationOnly = true
		cmd.Vibration = &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 0, LevelPercent: 50}, {TimeMillis: 2000, LevelPercent: 50}}}
		if _, err := linked.AppendPoints(t.Context(), cmd); err != nil {
			t.Fatal(err)
		}
		if _, err := linked.Play(t.Context(), PlayCommand{StreamID: cmd.StreamID, VibrationOnly: true}); err != nil {
			t.Fatal(err)
		}
		f.pace(2500 * time.Millisecond)
		if got := f.vibrator.Status().PlaybackState; got != "starving" {
			t.Fatalf("vibrator state = %q, want starving", got)
		}
		if diag := linked.Diagnostics(); diag.PlaybackState != "playing" {
			t.Fatalf("vibration-only FanOut leaked transient starving: %+v", diag)
		}
		f.pace(800 * time.Millisecond)
		if diag := linked.Diagnostics(); diag.PlaybackState != "starved" {
			t.Fatalf("vibration-only FanOut after expiry = %+v, want starved", diag)
		}
	})

	t.Run("continue_healthy honors grace when vibrator is last survivor and retires vibrator when handy survives", func(t *testing.T) {
		// Case A: Handy retires first, vibrator survives and receives grace.
		fA := newVibratorFixture(t, nil)
		runA := fA.selectAndArm(.4, vibration.FollowSteady)
		handyA := &failingLinkedOwner{Fake: NewFake()}
		linkedA := NewLinkedSession([]LinkedParticipant{
			{ID: "handy", Label: "Handy", Transport: handyA},
			{ID: "vibrator", Label: "Vibrator", Transport: runA},
		}, true)
		cmdA := strokeCommand("survive-a", 20_000)
		cmdA.Vibration = &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 0, LevelPercent: 50}, {TimeMillis: 2000, LevelPercent: 50}}}
		_, _ = linkedA.AppendPoints(t.Context(), cmdA)
		_, _ = linkedA.Play(t.Context(), PlayCommand{StreamID: cmdA.StreamID})
		handyA.disconnected = true
		if diag := linkedA.Diagnostics(); diag.PlaybackState != "playing" {
			t.Fatalf("after Handy retired: %+v", diag)
		}
		fA.pace(2500 * time.Millisecond)
		if diag := linkedA.Diagnostics(); diag.PlaybackState != "playing" {
			t.Fatalf("surviving vibrator leaked transient starving: %+v", diag)
		}
		fA.pace(800 * time.Millisecond)
		if diag := linkedA.Diagnostics(); diag.PlaybackState != "starved" {
			t.Fatalf("surviving vibrator past grace = %+v, want starved", diag)
		}

		// Case B: Vibrator expires grace while Handy is healthy -> retires vibrator, Handy continues, Stop hits both.
		fB := newVibratorFixture(t, nil)
		runB := fB.selectAndArm(.4, vibration.FollowSteady)
		handyB := &failingLinkedOwner{Fake: NewFake()}
		linkedB := NewLinkedSession([]LinkedParticipant{
			{ID: "handy", Label: "Handy", Transport: handyB},
			{ID: "vibrator", Label: "Vibrator", Transport: runB},
		}, true)
		cmdB := strokeCommand("survive-b", 20_000)
		cmdB.Vibration = &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 0, LevelPercent: 50}, {TimeMillis: 2000, LevelPercent: 50}}}
		_, _ = linkedB.AppendPoints(t.Context(), cmdB)
		_, _ = linkedB.Play(t.Context(), PlayCommand{StreamID: cmdB.StreamID})
		fB.pace(2500 * time.Millisecond)
		fB.pace(800 * time.Millisecond)
		if diag := linkedB.Diagnostics(); diag.PlaybackState != "playing" || !diag.Connected {
			t.Fatalf("Handy should continue after vibrator starved: %+v", diag)
		}
		status := linkedB.(LinkedSessionStatusProvider).LinkedSessionStatus()
		if len(status.RetiredDevices) != 1 || status.RetiredDevices[0] != "vibrator" {
			t.Fatalf("retired devices = %+v, want [vibrator]", status.RetiredDevices)
		}
		if _, err := linkedB.AppendPoints(t.Context(), strokeCommand(cmdB.StreamID, 25_000)); err != nil {
			t.Fatalf("Handy append failed after vibrator retired: %v", err)
		}
		stopsBefore := countKind(fB.server, "StopDeviceCmd")
		if _, err := linkedB.Stop(t.Context(), StopCommand{Reason: "emergency"}); err != nil {
			t.Fatal(err)
		}
		if len(handyB.stops) == 0 || countKind(fB.server, "StopDeviceCmd") <= stopsBefore {
			t.Fatal("Emergency Stop did not reach both Handy and retired vibrator")
		}
	})
}

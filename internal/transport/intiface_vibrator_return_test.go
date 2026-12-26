package transport

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

// linkedReturn is a Handy and the vibrator in one playing linked run.
type linkedReturn struct {
	*vibratorFixture
	handy *Fake
	run   Transport
}

func newLinkedReturn(t *testing.T, continueHealthy bool) *linkedReturn {
	t.Helper()
	f := newVibratorFixture(t, nil)
	bound := f.selectAndArm(.8, vibration.FollowSteady)
	handy := NewFake()
	run := NewLinkedSession([]LinkedParticipant{{ID: "handy", Label: "Handy", Transport: handy}, {ID: "vibrator", Label: "Vibrator", Transport: bound}}, continueHealthy)
	if _, err := run.AppendPoints(t.Context(), strokeCommand("run", 300_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Play(t.Context(), PlayCommand{StreamID: "run"}); err != nil {
		t.Fatal(err)
	}
	f.vibrator.AlignPlaybackStart(f.clock.Now())
	f.pace(3 * time.Second)
	if lastScalars(t, f.server)[0] < .7 {
		t.Fatal("the vibrator is not playing")
	}
	return &linkedReturn{vibratorFixture: f, handy: handy, run: run}
}

func (l *linkedReturn) drop() {
	l.t.Helper()
	l.server.sendEvent(l.t, "DeviceRemoved", map[string]any{"Id": 0, "DeviceIndex": 3})
	waitForTest(l.t, time.Second, func() bool { return !l.vibrator.Status().Selected })
}

func (l *linkedReturn) back(name string) {
	l.t.Helper()
	l.server.sendEvent(l.t, "DeviceAdded", fakeScalarDevice(3, name, 20, "Vibrate", "Rotate", "Vibrate"))
}

func (l *linkedReturn) status() LinkedSessionStatus {
	return l.run.(LinkedSessionStatusProvider).LinkedSessionStatus()
}

func (l *linkedReturn) handyStopped() bool {
	return slices.ContainsFunc(l.handy.Commands(), func(c Command) bool { return c.Kind == CommandKindStop })
}

// Bluetooth vibrators drop and come back within seconds. Under "keep going on
// healthy devices" the run waits: nothing is sent meanwhile, and the returned
// device rises from zero in step with the run.
func TestDroppedVibratorResumesItsRunWhenItReturns(t *testing.T) {
	l := newLinkedReturn(t, true)
	l.drop()
	if diagnostics := l.run.Diagnostics(); !diagnostics.Connected || diagnostics.VibratorDisconnected {
		t.Fatalf("the healthy device was reported lost: %+v", diagnostics)
	}
	if status := l.status(); !slices.Equal(status.AwayDevices, []string{"vibrator"}) || len(status.RetiredDevices) != 0 {
		t.Fatalf("while away: %+v", status)
	}
	if state := l.vibrator.Status(); state.PlaybackState != PlaybackStateAway {
		t.Fatalf("vibrator state %q", state.PlaybackState)
	}
	writes := countKind(l.server, "ScalarCmd")
	for range 17 {
		l.pace(time.Second)
		l.run.Diagnostics()
	}
	if _, err := l.run.AppendPoints(t.Context(), AppendPointsCommand{StreamID: "run", Points: []TimedPoint{{TimeMillis: 300_250, PositionPercent: 50}}}); err != nil {
		t.Fatalf("the run could not continue: %v", err)
	}
	if countKind(l.server, "ScalarCmd") != writes {
		t.Fatal("a level was sent while the device was away")
	}

	l.back("Test Vibrator")
	waitForTest(t, time.Second, func() bool { return l.vibrator.Status().Selected })
	var rise []float64
	for range 12 {
		l.pace(200 * time.Millisecond)
		rise = append(rise, lastScalars(t, l.server)[0])
	}
	if rise[0] > .2 || rise[4] < .2 || rise[4] > .6 || rise[len(rise)-1] < .7 {
		t.Fatalf("the returned device did not rise gently to the run's level: %v", rise)
	}
	l.run.Diagnostics()
	if status := l.status(); status.Status != "ready" || len(status.AwayDevices)+len(status.RetiredDevices) != 0 {
		t.Fatalf("after its return: %+v", status)
	}
	if l.handyStopped() {
		t.Fatal("the Handy was stopped for a brief vibrator drop")
	}
}

func TestDroppedVibratorStopsEverythingWhenTheUserAskedForThat(t *testing.T) {
	l := newLinkedReturn(t, false)
	l.drop()
	if diagnostics := l.run.Diagnostics(); !diagnostics.VibratorDisconnected || diagnostics.PlaybackState != "stale" {
		t.Fatalf("stop-all kept waiting: %+v", diagnostics)
	}
	if _, err := l.run.AppendPoints(t.Context(), strokeCommand("run", 1000)); !errors.Is(err, ErrVibratorDisconnected) {
		t.Fatalf("a stopped session accepted motion: %v", err)
	}
}

func TestVibratorThatStaysAwayLeavesTheRun(t *testing.T) {
	l := newLinkedReturn(t, true)
	l.drop()
	l.run.Diagnostics()
	l.pace(vibratorReturnWindow + time.Second)
	if diagnostics := l.run.Diagnostics(); !diagnostics.Connected {
		t.Fatalf("the healthy device was reported lost: %+v", diagnostics)
	}
	if status := l.status(); !slices.Equal(status.RetiredDevices, []string{"vibrator"}) || len(status.AwayDevices) != 0 {
		t.Fatalf("after the wait: %+v", status)
	}
	// Coming back late makes it ready for the next start, and nothing more.
	l.back("Test Vibrator")
	waitForTest(t, time.Second, func() bool { return l.vibrator.Status().Selected })
	writes := countKind(l.server, "ScalarCmd")
	for range 5 {
		l.pace(time.Second)
	}
	for index, level := range lastScalars(t, l.server) {
		if countKind(l.server, "ScalarCmd") != writes && level != 0 {
			t.Fatalf("a late device rejoined the run: motor %d at %v", index, level)
		}
	}
	if l.handyStopped() {
		t.Fatal("the Handy was stopped")
	}
}

// Stop and Pause end the wait. Nothing brings a device back into a run that
// was stopped while it was away, and Stop's suspension outlives the absence.
func TestStopWhileAwayKeepsTheReturnedVibratorSilent(t *testing.T) {
	for _, emergency := range []bool{false, true} {
		l := newLinkedReturn(t, true)
		l.drop()
		l.run.Diagnostics()
		if emergency {
			if err := l.hub.EmergencyStop(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := l.run.Stop(t.Context(), StopCommand{Reason: "test"}); err != nil {
			t.Fatal(err)
		}
		writes := countKind(l.server, "ScalarCmd")
		l.back("Test Vibrator")
		waitForTest(t, time.Second, func() bool { return l.vibrator.Status().Selected })
		for range 5 {
			l.pace(time.Second)
		}
		if countKind(l.server, "ScalarCmd") > writes && lastScalars(t, l.server)[0] != 0 {
			t.Fatal("the returned vibrator played after Stop")
		}
		if suspended := l.vibrator.Status().Suspended; suspended != emergency {
			t.Fatalf("suspended = %t after emergency=%t", suspended, emergency)
		}
	}
}

func TestPauseWhileAwayResumesTheOthers(t *testing.T) {
	for name, pausedFirst := range map[string]bool{"dropped then paused": false, "paused then dropped": true} {
		t.Run(name, func(t *testing.T) {
			l := newLinkedReturn(t, true)
			if !pausedFirst {
				l.drop()
				l.run.Diagnostics()
			}
			if _, err := l.run.Stop(t.Context(), StopCommand{Reason: "pause"}); err != nil {
				t.Fatal(err)
			}
			if pausedFirst {
				l.drop()
			}
			if _, err := l.run.AppendPoints(t.Context(), strokeCommand("resumed", 10_000)); err != nil {
				t.Fatalf("resume could not append: %v", err)
			}
			if _, err := l.run.Play(t.Context(), PlayCommand{StreamID: "resumed"}); err != nil {
				t.Fatalf("a missing companion kept the run from resuming: %v", err)
			}
			if status := l.status(); !slices.Equal(status.RetiredDevices, []string{"vibrator"}) {
				t.Fatalf("resumed: %+v", status)
			}
		})
	}
}

func TestIdleVibratorIsReadyAgainAfterADrop(t *testing.T) {
	f := newVibratorFixture(t, nil)
	f.selectAndArm(.7, vibration.FollowSteady)
	if err := f.hub.EmergencyStop(t.Context()); err != nil {
		t.Fatal(err)
	}
	epoch := f.vibrator.SelectionEpoch()
	l := &linkedReturn{vibratorFixture: f}
	l.drop()
	// Another device in its place is a person's choice to make.
	l.back("Replacement")
	waitForTest(t, time.Second, func() bool { return len(f.hub.session.Devices()) == 2 })
	time.Sleep(20 * time.Millisecond)
	if f.vibrator.Status().Selected {
		t.Fatal("a different device was chosen by itself")
	}
	f.server.sendEvent(t, "DeviceRemoved", map[string]any{"Id": 0, "DeviceIndex": 3})
	waitForTest(t, time.Second, func() bool { return len(f.hub.session.Devices()) == 1 })
	stops := countKind(f.server, "StopDeviceCmd")
	l.back("Test Vibrator")
	waitForTest(t, time.Second, func() bool { return f.vibrator.Status().Selected })
	if countKind(f.server, "StopDeviceCmd") != stops+1 {
		t.Fatal("the returned device was not stopped before it was ready")
	}
	if status := f.vibrator.Status(); !status.Suspended || status.PlaybackState != "idle" {
		t.Fatalf("the return lifted Stop's pause: %+v", status)
	}
	if f.vibrator.SelectionEpoch() == epoch {
		t.Fatal("an old engine could still command the returned device")
	}
}

func TestReleasedVibratorIsForgotten(t *testing.T) {
	f := newVibratorFixture(t, nil)
	f.selectAndArm(.7, vibration.FollowSteady)
	l := &linkedReturn{vibratorFixture: f}
	l.drop()
	if err := f.vibrator.Release(t.Context()); err != nil {
		t.Fatal(err)
	}
	l.back("Test Vibrator")
	waitForTest(t, time.Second, func() bool { return len(f.hub.session.Devices()) == 2 })
	time.Sleep(20 * time.Millisecond)
	if f.vibrator.Status().Selected {
		t.Fatal("a disconnected vibrator came back by itself")
	}
}

func TestCompanionLeavesARunWithoutStoppingIt(t *testing.T) {
	l := newLinkedReturn(t, false)
	control := l.run.(LinkedRunControl)
	if _, kept := control.LeaveRun("handy"); kept {
		t.Fatal("the run clock left")
	}
	stop, kept := control.LeaveRun("vibrator")
	if !kept {
		t.Fatal("the vibrator could not leave")
	}
	if err := stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if l.handyStopped() || lastScalars(t, l.server)[0] != 0 {
		t.Fatal("leaving did not stop just the vibrator")
	}
	l.run.Diagnostics()
	if status := l.status(); status.Status != "ready" || !slices.Equal(status.LeftDevices, []string{"vibrator"}) || len(status.RetiredDevices) != 0 {
		t.Fatalf("a deliberate change was reported as a failure: %+v", status)
	}
	writes := countKind(l.server, "ScalarCmd")
	if _, err := l.run.AppendPoints(t.Context(), AppendPointsCommand{StreamID: "run", Points: []TimedPoint{{TimeMillis: 300_250, PositionPercent: 50}}}); err != nil {
		t.Fatal(err)
	}
	l.pace(time.Second)
	if countKind(l.server, "ScalarCmd") != writes {
		t.Fatal("a device that left still received output")
	}
	if _, kept := control.LeaveRun("handy"); kept {
		t.Fatal("the last device left a run that goes on")
	}
}

func TestFailurePolicyAppliesToTheLiveRun(t *testing.T) {
	l := newLinkedReturn(t, false)
	l.run.(LinkedRunControl).SetContinueHealthy(true)
	if !l.status().ContinueHealthy {
		t.Fatal("the run kept its old policy")
	}
	l.drop()
	if diagnostics := l.run.Diagnostics(); !diagnostics.Connected || diagnostics.VibratorDisconnected {
		t.Fatalf("the new policy did not apply: %+v", diagnostics)
	}
	l.run.(LinkedRunControl).SetContinueHealthy(false)
	if diagnostics := l.run.Diagnostics(); !diagnostics.VibratorDisconnected {
		t.Fatalf("stop-all did not end a run with a missing device: %+v", diagnostics)
	}
}

// A participant that is still starting cannot leave: its Play could finish
// after its Stop and leave a device moving outside any run.
func TestNobodyLeavesWhileTheRunStarts(t *testing.T) {
	playing, release := make(chan struct{}), make(chan struct{})
	run := NewLinkedSession([]LinkedParticipant{{ID: "handy", Label: "Handy", Transport: &slowPlay{Fake: NewFake(), started: playing, release: release}}, {ID: "vibrator", Label: "Vibrator", Transport: NewFake()}}, true)
	if _, err := run.AppendPoints(t.Context(), strokeCommand("run", 5000)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := run.Play(context.Background(), PlayCommand{StreamID: "run"})
		done <- err
	}()
	<-playing
	if _, kept := run.(LinkedRunControl).LeaveRun("vibrator"); kept {
		t.Fatal("a device left during start")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type slowPlay struct {
	*Fake
	started, release chan struct{}
}

func (s *slowPlay) Play(ctx context.Context, command PlayCommand) (CommandResult, error) {
	close(s.started)
	<-s.release
	return s.Fake.Play(ctx, command)
}

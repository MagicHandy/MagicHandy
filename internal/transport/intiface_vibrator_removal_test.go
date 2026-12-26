package transport

import (
	"errors"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

func TestVibratorRemovedFencesOldBinding(t *testing.T) {
	f := newVibratorFixture(t, nil)
	run := f.selectAndArm(.7, vibration.FollowSteady)
	epoch := f.vibrator.SelectionEpoch()
	if _, err := run.AppendPoints(t.Context(), strokeCommand("original", 10000)); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Play(t.Context(), PlayCommand{StreamID: "original"}); err != nil {
		t.Fatal(err)
	}
	f.pace(time.Second)
	if f.vibrator.Status().AcknowledgedCount == 0 {
		t.Fatal("no acknowledged playback")
	}
	f.server.sendEvent(t, "DeviceRemoved", map[string]any{"Id": 0, "DeviceIndex": 7})
	waitForTest(t, time.Second, func() bool { return len(f.hub.session.Devices()) == 1 })
	if diag := run.Diagnostics(); diag.VibratorDisconnected || !diag.Connected {
		t.Fatal("unrelated removal broke playback")
	}
	f.server.sendEvent(t, "DeviceRemoved", map[string]any{"Id": 0, "DeviceIndex": 3})
	waitForTest(t, time.Second, func() bool { return !f.vibrator.Status().Selected })
	// The owner waits for the device, but reports the loss at once: only a
	// linked run under the continue policy goes on meanwhile.
	if diag := run.Diagnostics(); diag.Connected || !diag.VibratorDisconnected || diag.PlaybackState != PlaybackStateAway {
		t.Fatalf("while away: %+v", diag)
	}
	writes := countKind(f.server, "ScalarCmd")
	f.pace(vibratorReturnWindow)
	if f.vibrator.SelectionEpoch() == epoch || f.vibrator.LinkedRunEpoch() != epoch {
		t.Fatal("wrong retired epoch")
	}
	if diag := run.Diagnostics(); diag.Connected || !diag.VibratorDisconnected || diag.PlaybackState != "stale" {
		t.Fatalf("removal: %+v", diag)
	}
	f.pace(100 * time.Millisecond)
	if writes != countKind(f.server, "ScalarCmd") {
		t.Fatal("wrote after removal")
	}
	checkReplacementBinding(t, f, run, epoch)
}

func checkReplacementBinding(t *testing.T, f *vibratorFixture, run Transport, epoch uint64) {
	t.Helper()
	f.server.sendEvent(t, "DeviceAdded", fakeScalarDevice(3, "Replacement", 20, "Vibrate", "Vibrate"))
	waitForTest(t, time.Second, func() bool { return len(f.hub.session.Devices()) == 1 })
	if f.vibrator.Status().Selected {
		t.Fatal("automatic reselection")
	}
	fresh := f.selectAndArm(.7, vibration.FollowSteady)
	if fresh.Diagnostics().VibratorDisconnected || f.vibrator.LinkedRunEpoch() == epoch {
		t.Fatal("new selection inherited old loss")
	}
	beforeDiag := fresh.Diagnostics()
	if _, err := run.AppendPoints(t.Context(), strokeCommand("original", 20000)); !errors.Is(err, ErrVibratorDisconnected) {
		t.Fatalf("old binding admitted append: %v", err)
	}
	if _, err := run.Play(t.Context(), PlayCommand{StreamID: "original"}); !errors.Is(err, ErrVibratorDisconnected) {
		t.Fatalf("old binding admitted Play: %v", err)
	}
	if afterDiag := fresh.Diagnostics(); afterDiag.LastError != beforeDiag.LastError || afterDiag.CommandCount != beforeDiag.CommandCount {
		t.Fatalf("old binding polluted replacement diagnostics: before=%+v after=%+v", beforeDiag, afterDiag)
	}
	if _, err := fresh.AppendPoints(t.Context(), strokeCommand("new", 10000)); err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.Play(t.Context(), PlayCommand{StreamID: "new"}); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Stop(t.Context(), StopCommand{}); err != nil {
		t.Fatal(err)
	}
	if fresh.Diagnostics().PlaybackState != "playing" {
		t.Fatal("old binding stopped new playback")
	}
}

func TestLinkedVibratorRemovalDuringScalarEdit(t *testing.T) {
	for _, keep := range []bool{false, true} {
		f := newVibratorFixture(t, nil)
		run := f.selectAndArm(.7, vibration.FollowSteady)
		handy := NewFake()
		linked := NewLinkedSession([]LinkedParticipant{{ID: "handy", Label: "Handy", Transport: handy}, {ID: "vibrator", Label: "Vibrator", Transport: run}}, keep)
		if _, err := linked.AppendPoints(t.Context(), strokeCommand("original", 10000)); err != nil {
			t.Fatal(err)
		}
		if _, err := linked.Play(t.Context(), PlayCommand{StreamID: "original"}); err != nil {
			t.Fatal(err)
		}
		f.server.sendEvent(t, "DeviceRemoved", map[string]any{"Id": 0, "DeviceIndex": 3})
		waitForTest(t, time.Second, func() bool { return !f.vibrator.Status().Selected })
		// The edit observes the removal before the next Diagnostics poll.
		_, err := linked.AppendPoints(t.Context(), AppendPointsCommand{StreamID: "original", Vibration: &VibrationFrame{Revision: 1, Points: []TimedLevel{{TimeMillis: 0, LevelPercent: 20}, {TimeMillis: 400, LevelPercent: 20}}}})
		if keep {
			if !errors.Is(err, ErrVibrationUnavailable) {
				t.Fatalf("unplayed edit reported as delivered: %v", err)
			}
			if diag := linked.Diagnostics(); diag.VibratorDisconnected || !diag.Connected {
				t.Fatalf("healthy output lost: %+v", diag)
			}
		} else if !errors.Is(err, ErrVibratorDisconnected) || !linked.Diagnostics().VibratorDisconnected {
			t.Fatalf("lost removal on dispatch: %v", err)
		}
	}
}

func TestVibratorSessionFailurePreservesLinkedRunEpochWithoutDisconnectFault(t *testing.T) {
	t.Run("direct_session_drop", func(t *testing.T) {
		f := newVibratorFixture(t, nil)
		run := f.selectAndArm(.7, vibration.FollowSteady)
		epoch := f.vibrator.SelectionEpoch()
		f.server.Close()
		waitForTest(t, time.Second, func() bool { return !f.hub.Status().Connected })
		if f.vibrator.SelectionEpoch() == epoch || f.vibrator.LinkedRunEpoch() != epoch {
			t.Fatalf("epoch=%d selection=%d linked=%d", epoch, f.vibrator.SelectionEpoch(), f.vibrator.LinkedRunEpoch())
		}
		if diag := run.Diagnostics(); diag.Connected || diag.VibratorDisconnected || diag.PlaybackState != "stale" {
			t.Fatalf("session drop misclassified: %+v", diag)
		}
		if _, err := run.AppendPoints(t.Context(), strokeCommand("original", 10000)); err == nil || errors.Is(err, ErrVibratorDisconnected) {
			t.Fatalf("session drop append=%v", err)
		}
	})
	t.Run("device_removed_then_session_drop", func(t *testing.T) {
		f := newVibratorFixture(t, nil)
		run := f.selectAndArm(.7, vibration.FollowSteady)
		epoch := f.vibrator.SelectionEpoch()
		f.server.sendEvent(t, "DeviceRemoved", map[string]any{"Id": 0, "DeviceIndex": 3})
		waitForTest(t, time.Second, func() bool { return !f.vibrator.Status().Selected })
		f.server.Close()
		waitForTest(t, time.Second, func() bool { return !f.hub.Status().Connected })
		if f.vibrator.LinkedRunEpoch() != epoch {
			t.Fatalf("lost LinkedRunEpoch after socket close: got %d want %d", f.vibrator.LinkedRunEpoch(), epoch)
		}
		if diag := run.Diagnostics(); !diag.VibratorDisconnected {
			t.Fatalf("lost VibratorDisconnected after socket close: %+v", diag)
		}
	})
}

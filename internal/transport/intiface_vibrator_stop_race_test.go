package transport

import (
	"context"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

// A zero the pacer prepared between stopBound's invalidation and the
// confirmed silence must not reach the wire after Stop returns.
func TestVibratorStopRetiresAZeroPreparedDuringSilence(t *testing.T) {
	f := newVibratorFixture(t, nil)
	run := f.selectAndArm(.4, vibration.FollowSteady)
	ctx := context.Background()
	if _, err := run.AppendPoints(ctx, strokeCommand("s", 10000)); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Play(ctx, PlayCommand{StreamID: "s"}); err != nil {
		t.Fatal(err)
	}
	f.pace(2 * time.Second)

	// Reproduce stopBound's sequence step by step with a concurrent paceOnce
	// composing a zero right after invalidateLocked("idle") releases v.mu and
	// before silenceWithoutFailure completes and calls markSilent.
	f.vibrator.mu.Lock()
	f.vibrator.invalidateLocked("idle")
	selection := f.vibrator.selectionSnapshotLocked()
	// Concurrent pacer tick composes a zero command while motor.last == -1.
	prepared, ok := f.vibrator.composeLocked(f.clock.Now())
	f.vibrator.mu.Unlock()
	if !ok {
		t.Fatal("expected pacer tick to compose a zero command after invalidateLocked")
	}

	// Stop confirms both ScalarCmd(0) and StopDeviceCmd and calls markSilent.
	if err := f.vibrator.silenceWithoutFailure(ctx, selection); err != nil {
		t.Fatal(err)
	}
	writesAtStop := countKind(f.server, "ScalarCmd")
	cmdAtStop := f.vibrator.Status().CommandedCount

	// After Stop has returned, the pacer goroutine resumes v.send(ctx, prepared).
	f.vibrator.send(ctx, prepared)
	time.Sleep(50 * time.Millisecond)

	after := countKind(f.server, "ScalarCmd")
	cmdAfter := f.vibrator.Status().CommandedCount
	if after != writesAtStop || cmdAfter != cmdAtStop {
		t.Fatalf("late ScalarCmd reached the wire AFTER confirmed Stop: server writes %d -> %d, commanded %d -> %d", writesAtStop, after, cmdAtStop, cmdAfter)
	}
}

// A zero the emergency barrier rejected during stopBound can finish after
// the confirmed silence. Its rejection must not mark the motors unknown, or
// the next pacer tick after Stop would write another zero.
func TestVibratorStopKeepsMotorsSilentAfterABarrierRejectedZero(t *testing.T) {
	f := newVibratorFixture(t, nil)
	run := f.selectAndArm(.4, vibration.FollowSteady)
	ctx := context.Background()
	if _, err := run.AppendPoints(ctx, strokeCommand("s", 10000)); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Play(ctx, PlayCommand{StreamID: "s"}); err != nil {
		t.Fatal(err)
	}
	f.pace(2 * time.Second)

	// Simulate an emergency barrier active while stopBound runs.
	f.vibrator.session.mu.Lock()
	f.vibrator.session.barrier++
	f.vibrator.session.mu.Unlock()

	f.vibrator.mu.Lock()
	f.vibrator.invalidateLocked("idle")
	selection := f.vibrator.selectionSnapshotLocked()
	prepared, ok := f.vibrator.composeLocked(f.clock.Now())
	f.vibrator.mu.Unlock()
	if !ok {
		t.Fatal("expected pacer tick to compose a zero command")
	}

	// stopBound's silenceWithoutFailure fails ScalarCmd behind barrier, then
	// StopDeviceCmd succeeds and calls markSilent(selection.deviceIndex).
	if err := f.vibrator.silenceWithoutFailure(ctx, selection); err != nil {
		t.Fatal(err)
	}

	// Barrier drops (EmergencyStop already ran finish() earlier or finished).
	f.vibrator.session.mu.Lock()
	f.vibrator.session.barrier--
	f.vibrator.session.mu.Unlock()

	// Now the earlier barrier-rejected pacer goroutine runs finishSend(prepared, false).
	f.vibrator.finishSend(prepared, false)

	writesAtStop := countKind(f.server, "ScalarCmd")
	// Next pacer tick after Stop is confirmed:
	f.pace(100 * time.Millisecond)
	after := countKind(f.server, "ScalarCmd")
	if after != writesAtStop {
		t.Fatalf("post-Stop pacer tick emitted extra ScalarCmd after finishSend corrupted motor.last: writes %d -> %d", writesAtStop, after)
	}
}

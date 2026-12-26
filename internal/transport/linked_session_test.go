package transport

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/estim"
)

func TestBrowserBluetoothOldSessionCannotCommandSameTabReconnect(t *testing.T) {
	bridge := NewBrowserBluetoothBridge()
	bridge.ConnectClient(BrowserBluetoothClientStatus{ClientID: "same-tab"})
	old := newTestBrowserBluetoothTransport(t, bridge, BrowserBluetoothOptions{})
	bridge.DisconnectClient("same-tab", "lost")
	bridge.ConnectClient(BrowserBluetoothClientStatus{ClientID: "same-tab"})
	ctx := context.Background()
	if _, err := old.AppendPoints(ctx, strokeCommand("old", 5000)); err == nil {
		t.Fatal("old BLE append entered new session")
	}
	if _, err := old.Play(ctx, PlayCommand{StreamID: "old"}); err == nil {
		t.Fatal("old BLE Play entered new session")
	}
	if _, err := old.Stop(ctx, StopCommand{Reason: "old_stop"}); err != nil {
		t.Fatal(err)
	}
	if bridge.Snapshot().Pending != 0 {
		t.Fatal("old session queued commands for replacement")
	}
	if old.Diagnostics().PlaybackState != "stale" {
		t.Fatal("old transport regained readiness")
	}
}

type failingLinkedOwner struct {
	*Fake
	fail         CommandKind
	disconnected bool
	stops        []StopCommand
}

func (o *failingLinkedOwner) AppendPoints(ctx context.Context, c AppendPointsCommand) (CommandResult, error) {
	if o.fail == CommandKindPointsAdd {
		return CommandResult{}, errors.New("append failed")
	}
	return o.Fake.AppendPoints(ctx, c)
}
func (o *failingLinkedOwner) Play(ctx context.Context, c PlayCommand) (CommandResult, error) {
	if o.fail == CommandKindPointsPlay {
		return CommandResult{}, errors.New("play failed")
	}
	return o.Fake.Play(ctx, c)
}
func (o *failingLinkedOwner) Stop(ctx context.Context, c StopCommand) (CommandResult, error) {
	o.stops = append(o.stops, c)
	if o.fail == CommandKindStop {
		return CommandResult{}, errors.New("stop failed")
	}
	return o.Fake.Stop(ctx, c)
}
func (o *failingLinkedOwner) Diagnostics() TransportDiagnostics {
	d := o.Fake.Diagnostics()
	d.Connected = !o.disconnected
	return d
}

func TestLinkedCommandFailuresStopBothAndLatch(t *testing.T) {
	for _, stage := range []CommandKind{CommandKindPointsAdd, CommandKindPointsPlay} {
		for _, side := range []int{0, 1} {
			for _, continueHealthy := range []bool{false, true} {
				a, b := &failingLinkedOwner{Fake: NewFake()}, &failingLinkedOwner{Fake: NewFake()}
				owners := []*failingLinkedOwner{a, b}
				f := NewFanOutWithPolicy(a, b, continueHealthy)
				owners[side].fail = stage
				ctx := context.Background()
				var err error
				if stage == CommandKindPointsAdd {
					_, err = f.AppendPoints(ctx, strokeCommand("s", 5000))
				} else {
					_, _ = f.AppendPoints(ctx, strokeCommand("s", 5000))
					_, err = f.Play(ctx, PlayCommand{StreamID: "s"})
				}
				if continueHealthy && side == 1 {
					// Only the companion is stopped and left out; the clock goes on.
					status := f.(LinkedSessionStatusProvider).LinkedSessionStatus()
					if err != nil || len(a.stops) != 0 || len(b.stops) != 1 || !b.stops[0].Fault || len(status.RetiredDevices) != 1 {
						t.Fatalf("a companion kept the run from starting: %s: %v %+v", stage, err, status)
					}
					continue
				}
				if err == nil || len(a.stops) != 1 || len(b.stops) != 1 || !a.stops[0].Fault || !b.stops[0].Fault {
					t.Fatalf("startup failure not stopped: %s/%d/%t: %v", stage, side, continueHealthy, err)
				}
				owners[side].fail = ""
				if _, err := f.Play(ctx, PlayCommand{StreamID: "s"}); err == nil {
					t.Fatal("faulted session restarted")
				}
			}
		}
	}
}

func TestLinkedContinuationRetiresEitherFailedParticipant(t *testing.T) {
	for _, side := range []int{0, 1} {
		a, b := &failingLinkedOwner{Fake: NewFake()}, &failingLinkedOwner{Fake: NewFake()}
		owners := []*failingLinkedOwner{a, b}
		f := NewFanOutWithPolicy(a, b, true)
		ctx := context.Background()
		_, _ = f.AppendPoints(ctx, strokeCommand("s", 5000))
		_, _ = f.Play(ctx, PlayCommand{StreamID: "s"})
		owners[side].disconnected = true
		d := f.Diagnostics()
		if d.PlaybackState == "stale" || !d.Connected || d.LastError == "" || len(owners[side].stops) != 1 || !owners[side].stops[0].Fault {
			t.Fatalf("continuation: %+v", d)
		}
		owners[side].disconnected = false
		before := len(owners[side].Commands())
		if _, err := f.AppendPoints(ctx, strokeCommand("s", 7000)); err != nil {
			t.Fatal(err)
		}
		if len(owners[side].Commands()) != before {
			t.Fatal("reconnected participant hot-joined")
		}
		owners[1-side].disconnected = true
		if f.Diagnostics().PlaybackState != "stale" {
			t.Fatal("both failed but session remained healthy")
		}
	}
}

func TestLinkedContinuationHandlesAppendFailureAndStopErrors(t *testing.T) {
	a, b := &failingLinkedOwner{Fake: NewFake()}, &failingLinkedOwner{Fake: NewFake()}
	f := NewFanOutWithPolicy(a, b, true)
	ctx := context.Background()
	_, _ = f.Play(ctx, PlayCommand{StreamID: "s"})
	b.fail = CommandKindPointsAdd
	if result, err := f.AppendPoints(ctx, strokeCommand("s", 5000)); err != nil || !result.OK {
		t.Fatalf("healthy participant lost: %+v %v", result, err)
	}
	b.fail = CommandKindStop
	if result, err := f.Stop(ctx, StopCommand{Reason: "stop"}); err == nil || result.OK {
		t.Fatal("companion Stop failure was swallowed")
	}
	if len(a.stops) == 0 {
		t.Fatal("failed companion blocked primary Stop")
	}
}

func TestLinkedDisconnectedLeaseKeepsStopUnconfirmed(t *testing.T) {
	for _, continueHealthy := range []bool{true, false} {
		var live atomic.Bool
		live.Store(true)
		primary := NewFake()
		linked := NewLinkedSession([]LinkedParticipant{
			{ID: "one", Label: "First", Transport: primary},
			{ID: "two", Label: "Second", Transport: NewLeasedTransport(NewFake(), live.Load)},
		}, continueHealthy)
		ctx := t.Context()
		if _, err := linked.AppendPoints(ctx, strokeCommand("s", 5000)); err != nil {
			t.Fatal(err)
		}
		if _, err := linked.Play(ctx, PlayCommand{StreamID: "s"}); err != nil {
			t.Fatal(err)
		}
		live.Store(false)
		result, err := linked.AppendPoints(ctx, strokeCommand("s", 6000))
		if continueHealthy {
			if err != nil || !result.OK || !strings.Contains(linked.Diagnostics().LastError, "Stop could not be confirmed") {
				t.Fatalf("retired lease: result=%+v err=%v warning=%q", result, err, linked.Diagnostics().LastError)
			}
			continue
		}
		if err == nil {
			t.Fatal("stop-all policy accepted append to a disconnected lease")
		}
		result, err = linked.Stop(ctx, StopCommand{Reason: "retry"})
		commands := primary.Commands()
		last := commands[len(commands)-1]
		if err != nil || result.ConfirmsStop() || last.Stop == nil || !last.Stop.Fault {
			t.Fatalf("unconfirmed fault was not retried: result=%+v err=%v last=%+v", result, err, last)
		}
	}
}

type appendReceiptOwner struct {
	*Fake
	receipt CommandResult
	err     error
}

func (o appendReceiptOwner) AppendPoints(context.Context, AppendPointsCommand) (CommandResult, error) {
	return o.receipt, o.err
}

func TestLinkedAppendRequiresEveryParticipatingReceipt(t *testing.T) {
	for _, incomplete := range []CommandResult{{Kind: CommandKindPointsAdd}, {Kind: CommandKindPointsPlay, OK: true}} {
		owner := appendReceiptOwner{Fake: NewFake(), receipt: incomplete}
		for _, peers := range [][]Transport{{owner, NewFake()}, {NewFake(), owner}} {
			linked := NewFanOut(peers[0], peers[1])
			receipt, err := linked.AppendPoints(t.Context(), strokeCommand("s", 5000))
			if err != nil || receipt.OK {
				t.Fatalf("partial append was confirmed: %+v %v", receipt, err)
			}
		}
	}
}

func TestLinkedSupersededAppendDoesNotRetireDevice(t *testing.T) {
	owner := &appendReceiptOwner{Fake: NewFake(), receipt: CommandResult{Kind: CommandKindPointsAdd, OK: true}}
	for _, continuing := range []bool{true, false} {
		linked := NewFanOutWithPolicy(NewFake(), owner, continuing)
		if _, err := linked.Play(t.Context(), PlayCommand{StreamID: "s"}); err != nil {
			t.Fatal(err)
		}
		owner.err = errAutoblowSuperseded
		if _, err := linked.AppendPoints(t.Context(), strokeCommand("s", 5000)); !errors.Is(err, errAutoblowSuperseded) {
			t.Fatal(err)
		}
		owner.err = nil
		participants := linked.(MotionStartupParticipantsProvider).MotionStartupParticipants()
		if len(participants) != 2 || linked.Diagnostics().LastError != "" {
			t.Fatal("supersession retired or faulted an available device")
		}
		if result, err := linked.AppendPoints(t.Context(), strokeCommand("s", 6000)); err != nil || !result.Confirms(CommandKindPointsAdd) {
			t.Fatal(result, err)
		}
	}
}

func TestCoyoteSessionReadinessAndReconnectFence(t *testing.T) {
	f := newCoyoteFixture(t)
	old := f.connect()
	if _, err := f.owner.MotionTransport(); err == nil {
		t.Fatal("pending handshake admitted playback")
	}
	f.confirm()
	session, err := f.owner.MotionTransport()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_, _ = session.AppendPoints(ctx, strokeCommand("old", 5000))
	if _, err := session.Play(ctx, PlayCommand{StreamID: "old"}); err != nil {
		t.Fatalf("known zero must be accepted: %v", err)
	}
	old.Lose(errors.New("lost"))
	f.waitFor("disconnect", func(s CoyoteStatus) bool { return !s.Connected })
	newLink := f.connect()
	f.confirm()
	before := newLink.Snapshot().Packets
	if _, err := session.AppendPoints(ctx, strokeCommand("old", 6000)); err == nil {
		t.Fatal("old append accepted")
	}
	if _, err := session.Play(ctx, PlayCommand{StreamID: "old"}); err == nil {
		t.Fatal("old Play accepted")
	}
	_, _ = session.Stop(ctx, StopCommand{Fault: true})
	if newLink.Snapshot().Packets != before {
		t.Fatal("old session commanded replacement link")
	}
	if session.Diagnostics().PlaybackState != "stale" {
		t.Fatal("old session regained readiness")
	}
}

func TestCoyoteFaultStopZeroesWhilePausePreservesStrength(t *testing.T) {
	f := newCoyoteFixture(t)
	link := f.connect()
	f.confirm()
	_, _ = f.owner.AdjustStrength(estim.ChannelA, 5)
	f.pace(1)
	f.waitFor("raise", func(s CoyoteStatus) bool { return s.StrengthA == 5 && !s.StrengthPending })
	session, err := f.owner.MotionTransport()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = session.Stop(context.Background(), StopCommand{Reason: "pause"})
	if link.Snapshot().StrengthA != 5 {
		t.Fatal("Pause changed strength")
	}
	_, err = session.Stop(context.Background(), StopCommand{Fault: true})
	if err != nil {
		t.Fatal(err)
	}
	if link.Snapshot().StrengthA != 0 {
		t.Fatal("fault Stop did not zero")
	}
}

func TestRemovedBluetoothCannotBeRevivedByDelayedHeartbeat(t *testing.T) {
	bridge := NewBrowserBluetoothBridge()
	bridge.ConnectClient(BrowserBluetoothClientStatus{ClientID: "tab"})
	bridge.DisconnectClient("tab", "removed")
	connected := true
	bridge.UpdateClient(BrowserBluetoothClientStatus{ClientID: "tab", Connected: &connected})
	if bridge.Snapshot().Connected {
		t.Fatal("a delayed heartbeat revived the removed link")
	}
	bridge.ConnectClient(BrowserBluetoothClientStatus{ClientID: "tab"})
	if !bridge.Snapshot().Connected {
		t.Fatal("explicit reconnect must work")
	}
}

// slowAppend holds one append on its way and answers it with an error, as a
// Bluetooth Handy does when its own Stop interrupts the write.
type slowAppend struct {
	*Fake
	hold             atomic.Bool
	entered, release chan struct{}
}

func (s *slowAppend) AppendPoints(ctx context.Context, command AppendPointsCommand) (CommandResult, error) {
	if s.hold.CompareAndSwap(true, false) {
		close(s.entered)
		<-s.release
		return CommandResult{}, errors.New("interrupted by Stop")
	}
	return s.Fake.AppendPoints(ctx, command)
}

// A person can take a companion out while a refill to it is on its way. That
// refill then fails, and it must not end the run for the others.
func TestLateAnswerFromALeavingDeviceCannotEndTheRun(t *testing.T) {
	for _, continueHealthy := range []bool{false, true} {
		handy, leaving := NewFake(), &slowAppend{Fake: NewFake(), entered: make(chan struct{}), release: make(chan struct{})}
		run := NewLinkedSession([]LinkedParticipant{{ID: "handy", Label: "Handy", Transport: handy}, {ID: "second", Label: "Second", Transport: leaving}}, continueHealthy)
		if _, err := run.AppendPoints(t.Context(), strokeCommand("run", 5000)); err != nil {
			t.Fatal(err)
		}
		if _, err := run.Play(t.Context(), PlayCommand{StreamID: "run"}); err != nil {
			t.Fatal(err)
		}
		leaving.hold.Store(true)
		refill := make(chan error, 1)
		go func() {
			_, err := run.AppendPoints(context.Background(), AppendPointsCommand{StreamID: "run", Points: []TimedPoint{{TimeMillis: 5100, PositionPercent: 50}}})
			refill <- err
		}()
		<-leaving.entered
		stop, kept := run.(LinkedRunControl).LeaveRun("second")
		if !kept {
			t.Fatal("the companion could not leave")
		}
		if err := stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		close(leaving.release)
		if err := <-refill; err != nil {
			t.Fatalf("continueHealthy=%t: the run ended with a device that had left: %v", continueHealthy, err)
		}
		for _, command := range handy.Commands() {
			if command.Kind == CommandKindStop {
				t.Fatal("the main device was stopped")
			}
		}
		if status := run.(LinkedSessionStatusProvider).LinkedSessionStatus(); status.Status != "ready" {
			t.Fatalf("status = %+v", status)
		}
	}
}

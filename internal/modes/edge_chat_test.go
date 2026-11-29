package modes

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestScopedEdgeKeepsRemainingTimeAndReturnTarget(t *testing.T) {
	m, e, clock := edgeManager(t)
	m.loop.mode = ModeAutopilot
	m.options.DecideEdge = func(context.Context, EdgeInput) (EdgeDecision, error) {
		return EdgeDecision{HoldSeconds: 60, ResumeSpeed: 25, ResumeStyle: "gentle"}, nil
	}
	status, err := m.ActivateScopedEdge(t.Context(), "ours", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	id := status.EdgeHold.ID
	m.tickEdge(t.Context())
	clock.Advance(7 * time.Second)
	activity, turn := m.BeginEdgeChat("ours")
	if turn.Remaining != 53 || m.Status().EdgeHold.Phase != "answering" {
		t.Fatal(turn, m.Status())
	}
	clock.Advance(65 * time.Second)
	m.tickEdge(t.Context())
	if err = m.ApplyEdgeChat(t.Context(), turn, "tune", 28, nil, nil); err != nil {
		t.Fatal(err)
	}
	m.NotifyChatActivityComplete(activity)
	status = m.Status()
	if status.EdgeHold.ID != id || status.EdgeHold.HoldingPace != 28 || status.EdgeHold.ResumeInSeconds != 53 || !status.EdgeHold.Automatic {
		t.Fatal(status)
	}
	activity, turn = m.BeginEdgeChat("ours")
	if err = m.ApplyEdgeChat(t.Context(), turn, "clarify", 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	m.NotifyChatActivityComplete(activity)
	clock.Advance(time.Minute)
	m.tickEdge(t.Context())
	if m.Status().EdgeHold.Phase != "clarifying" || e.Snapshot().Target.SpeedPercent != 28 {
		t.Fatal(m.Status())
	}
	activity, turn = m.BeginEdgeChat("ours")
	if err = m.ApplyEdgeChat(t.Context(), turn, "keep", 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	m.NotifyChatActivityComplete(activity)
	clock.Advance(52 * time.Second)
	m.tickEdge(t.Context())
	if m.Status().EdgeHold == nil {
		t.Fatal("returned early")
	}
	clock.Advance(time.Second)
	m.tickEdge(t.Context())
	if m.Status().EdgeHold != nil || e.Snapshot().Target.SpeedPercent != 25 {
		t.Fatal("automatic plan lost")
	}
}

func TestEdgeControlsFenceLateChatAndNotes(t *testing.T) {
	m, e, _ := edgeManager(t)
	begin := func() string {
		t.Helper()
		s, err := m.ActivateScopedEdge(t.Context(), "one", 10, true)
		if err != nil {
			t.Fatal(err)
		}
		return s.EdgeHold.ID
	}
	id := begin()
	activity, turn := m.BeginEdgeChat("one")
	err := applyTestEdgeButton(t, m, id)
	status := m.Status()
	if err != nil || status.EdgeHold.HoldingPace != 25 || status.EdgeHold.PreviousPace != 50 {
		t.Fatal(status, err)
	}
	note := &EdgeNote{Session: "one", Seq: 11, Text: "Next time hold at 17%", EntryPace: 17}
	if err = m.ApplyEdgeChat(t.Context(), turn, "return_previous", 0, note, nil); !errors.Is(err, ErrEdgeChanged) {
		t.Fatal(err)
	}
	m.NotifyChatActivityComplete(activity)
	activity, turn = m.BeginEdgeChat("one")
	if err = m.ApplyEdgeChat(t.Context(), turn, "keep", 0, note, nil); err != nil {
		t.Fatal(err)
	}
	m.NotifyChatActivityComplete(activity)
	if m.EdgeNote("two") != nil || m.EdgeNote("one") == nil || m.ClearEdgeNote("one", 10) {
		t.Fatal("note isolation")
	}
	if _, err = m.KeepEdge(t.Context(), id); err != nil || m.EdgeNote("one") == nil {
		t.Fatal("latch consumed note")
	}
	if _, err = m.ResumeEdgeFor(t.Context(), id); err != nil || e.Snapshot().Target.SpeedPercent != 50 {
		t.Fatal("manual Return")
	}
	next := begin()
	if next == id || m.Status().EdgeHold.HoldingPace != 17 || m.EdgeNote("one") != nil {
		t.Fatal("new hold did not consume note")
	}
	if _, _, err = m.BeginEdgePace(t.Context(), id, "one", true, nil); !errors.Is(err, ErrEdgeChanged) {
		t.Fatal("old button affected new hold")
	}
	activity, turn = m.BeginEdgeChat("one")
	m.NotifyUserStop()
	if err = m.ApplyEdgeChat(t.Context(), turn, "tune", 28, note, nil); !errors.Is(err, ErrEdgeChanged) {
		t.Fatal("old chat survived Stop")
	}
	m.NotifyChatActivityComplete(activity)
	if m.EdgeNote("one") != nil {
		t.Fatal("Stop retained note")
	}
}

func applyTestEdgeButton(t *testing.T, m *Manager, id string) error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, button, err := m.BeginEdgePace(ctx, id, "one", true, cancel)
	if err != nil {
		return err
	}
	defer m.EndEdgePace(button)
	return m.ApplyEdgeChat(ctx, button, "tune", 25, nil, nil)
}

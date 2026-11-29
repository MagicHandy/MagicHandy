package chat

import (
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func TestEdgeButtonFeedbackSurvivesRestartWithinItsChat(t *testing.T) {
	dir := t.TempDir()
	log, err := OpenMessageLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	session, err := log.ActiveSessionIDContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = log.SaveSession(session); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 6; i++ {
		if err := log.RecordEdgePace(ctx, session, false, motion.EdgePaceSample{Before: 25, After: 25 + i}); err != nil {
			t.Fatal(err)
		}
	}
	if err = log.RecordEdgePace(ctx, session, true, motion.EdgePaceSample{Before: 25, After: 16}); err != nil {
		t.Fatal(err)
	}
	if err = log.Close(); err != nil {
		t.Fatal(err)
	}
	log, err = OpenMessageLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	checkRestoredEdgeFeedback(t, log, session)
}

func checkRestoredEdgeFeedback(t *testing.T, log *MessageLog, session string) {
	t.Helper()
	ctx := t.Context()
	later, err := log.RecentEdgePaces(ctx, session, false)
	if err != nil || len(later) != 4 || later[0].After != 31 || later[3].After != 28 {
		t.Fatal(later, err)
	}
	motor, err := log.RecentEdgePaces(ctx, session, true)
	if err != nil || len(motor) != 1 || motor[0].After != 16 {
		t.Fatal(motor, err)
	}
	if _, err = log.CreateSession(false); err != nil {
		t.Fatal(err)
	}
	next, err := log.ActiveSessionIDContext(ctx)
	if err != nil || next == session {
		t.Fatal(next, err)
	}
	if other, err := log.RecentEdgePaces(ctx, next, false); err != nil || len(other) != 0 {
		t.Fatal(other, err)
	}
	if err := log.DeleteSession(session); err != nil {
		t.Fatal(err)
	}
	if rows, err := log.RecentEdgePaces(ctx, session, false); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}

func TestEdgeButtonPaceContractRejectsContradictoryAlternatives(t *testing.T) {
	state := EdgeContext{HoldingSpeed: 20, SpeedMin: 10, SpeedMax: 50, PreviousSpeed: 50}
	for _, raw := range []string{`{"gentler":22,"faster":29}`, `{"gentler":15,"faster":15}`, `{"gentler":15,"faster":45}`, `{"gentler":10,"faster":55}`, `{"gentler":15}`, `{"gentler":15,"faster":25,"start":true}`} {
		service := EdgeService{Provider: &scriptedProvider{responses: []string{raw}}}
		if _, err := service.PaceChoices(t.Context(), state, nil); err == nil {
			t.Fatal(raw)
		}
	}
}

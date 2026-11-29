//go:build liveeval && magichandy_labs

package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func TestLiveEdgeButtonPaces(t *testing.T) {
	name := os.Getenv("MAGICHANDY_QUALITY_PROFILE")
	if name == "" || os.Getenv("MAGICHANDY_EDGE_BUTTON_EVAL") == "" {
		t.Skip("select a live Edge button evaluation")
	}
	profile := loadQualityDefault(t, name)
	active := profile.settings.ConversationSettings()
	s, p, _ := qualityServer(t, active.Model, config.LLMMotionModeLayered, "", profile.window, active.IsHosted(), profile)
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.Motion.SpeedMinPercent = 1
		c.Motion.SpeedMaxPercent = 100
		return c
	})
	post := func(path, body string) {
		t.Helper()
		res := personalizationRequest(t, s, http.MethodPost, path, body)
		if res.Code != 200 {
			t.Fatalf("%s: %d %s", path, res.Code, res.Body.String())
		}
	}
	start := func() {
		post("/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":80}`)
		post("/api/motion/edge", "{}")
	}
	start()
	baseline := qualityState(s).Target.SpeedPercent
	type row struct {
		Action         string
		Pace, Before   int
		WaitMS, Period int64
		Cached         bool
		Positions      []float64
	}
	var rows []row
	for _, action := range []string{"faster", "faster", "gentler"} {
		before := qualityState(s)
		input, ok := s.modes.EdgePaceSnapshot()
		if !ok {
			t.Fatal("missing moving hold")
		}
		s.edgePaces.mu.Lock()
		work := s.edgePaces.work
		s.edgePaces.mu.Unlock()
		cached := false
		if work != nil {
			select {
			case <-work.done:
			case <-time.After(30 * time.Second):
				t.Fatal("model pre-planning timed out")
			}
			if work.err != nil {
				t.Fatal("preparation", work.err)
			}
			cached = work.key.input.Plan == input.Plan
		}
		settings, _ := s.store.Snapshot()
		if prepareAutopilotDecisions(settings) != cached {
			t.Fatal("wrong preparation state", cached)
		}
		at := time.Now()
		post("/api/motion/edge/pace?action="+action+"&hold_id="+input.ID, "{}")
		elapsed := time.Since(at)
		state := qualityState(s)
		got, old := state.Target.SpeedPercent, before.Target.SpeedPercent
		if (action == "faster" && got <= old) || (action == "gentler" && got >= old) || s.modes.Status().EdgeHold == nil {
			t.Fatal(action, old, got)
		}
		period, pos := edgeReviewCurve(s, state)
		rows = append(rows, row{action, got, old, elapsed.Milliseconds(), period, cached, pos})
		t.Logf("%s %d -> %d, cache=%v, press-to-response=%s", action, old, got, cached, elapsed.Round(time.Millisecond))
	}
	session, _ := s.chatLog.ActiveSessionIDContext(t.Context())
	post("/api/motion/stop", "{}")
	samples, err := s.chatLog.RecentEdgePaces(t.Context(), session, false)
	if err != nil || len(samples) != 3 {
		t.Fatal(samples, err)
	}
	start()
	next := qualityState(s)
	period, pos := edgeReviewCurve(s, next)
	rows = append(rows, row{Action: "next_edge", Pace: next.Target.SpeedPercent, Period: period, Positions: pos})
	t.Log("fresh fitted entry after Stop", next.Target.SpeedPercent)
	first := next.Target.SpeedPercent
	for i := 0; i < 3; i++ {
		input, ok := s.modes.EdgePaceSnapshot()
		if !ok {
			t.Fatal("hold ended during repeated Gentler")
		}
		post("/api/motion/edge/pace?action=gentler&hold_id="+input.ID, "{}")
		state := qualityState(s)
		period, pos := edgeReviewCurve(s, state)
		rows = append(rows, row{Action: "repeat_gentler", Pace: state.Target.SpeedPercent, Before: input.Pace, Period: period, Positions: pos})
	}
	post("/api/motion/stop", "{}")
	start()
	learned := qualityState(s)
	period, pos = edgeReviewCurve(s, learned)
	rows = append(rows, row{Action: "next_after_gentler", Pace: learned.Target.SpeedPercent, Before: first, Period: period, Positions: pos})
	recent, err := s.chatLog.RecentEdgePaces(t.Context(), session, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := motion.SuggestedEdgeEntry(baseline, recent); learned.Target.SpeedPercent != want || learned.Target.SpeedPercent >= baseline {
		t.Errorf("fresh entry %d with feedback, want %d from baseline %d", learned.Target.SpeedPercent, want, baseline)
	}
	t.Log("fresh fitted entry after three Gentler presses and Stop", first, "->", learned.Target.SpeedPercent)
	post("/api/motion/stop", "{}")
	p.paceMu.Lock()
	attempts := append([]qualityAttempt(nil), p.paceAttempts...)
	p.paceMu.Unlock()
	if len(attempts) < 3 {
		t.Fatal("expected real provider requests", len(attempts))
	}
	if file := os.Getenv("MAGICHANDY_EXPERIMENT_CAPTURE"); file != "" {
		data, err := json.Marshal(map[string]any{"model": active.Model, "rows": rows, "attempts": attempts, "samples": samples})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

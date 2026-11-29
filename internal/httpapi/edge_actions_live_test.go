//go:build liveeval && magichandy_labs

package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// TestLiveEdgeActions exercises the configured provider through the normal
// streaming handler with a private database and a fake transport.
func TestLiveEdgeActions(t *testing.T) {
	name := os.Getenv("MAGICHANDY_QUALITY_PROFILE")
	if name == "" || os.Getenv("MAGICHANDY_EDGE_CONTROLS_EVAL") == "" {
		t.Skip("select a live Edge actions evaluation")
	}
	profile := loadQualityDefault(t, name)
	active := profile.settings.ConversationSettings()
	mode := os.Getenv("MAGICHANDY_EDGE_MOTION_MODE")
	if mode == "" {
		mode = config.LLMMotionModeLayered
	}
	s, provider, _ := qualityServer(t, active.Model, mode, "", profile.window, active.IsHosted(), profile)
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.Motion.HandyModel = config.HandyModel2Pro
		c.Motion.SpeedMinPercent = 1
		c.Motion.SpeedMaxPercent = 100
		return c
	})
	post := func(path, body string) {
		t.Helper()
		resp := personalizationRequest(t, s, http.MethodPost, path, body)
		if resp.Code != 200 {
			t.Fatalf("%s: %d %s", path, resp.Code, resp.Body.String())
		}
	}
	post("/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":80}`)
	type sample struct {
		Case, Action, Reply                            string
		Before, Pace, Calls                            int
		Held, Still, Running, Pass, Repaired, Fallback bool
		Latency, HandlerMillis, Period                 int64
		Positions                                      []float64
		Attempts                                       []qualityAttempt
	}
	var rows []sample
	run := func(label, message string, check func(sample) bool) {
		t.Helper()
		before := qualityState(s)
		attempt := len(provider.attempts)
		requested := time.Now()
		ev, stream := qualityChat(t, s, message)
		handlerMillis := time.Since(requested).Milliseconds()
		state := qualityState(s)
		hold := s.modes.Status().EdgeHold
		r := sample{Case: label, Action: ev.Action, Reply: ev.Reply, Before: before.Target.SpeedPercent, Pace: state.Target.SpeedPercent,
			Calls: ev.Diagnostics.ProviderCalls, Held: hold != nil && hold.Active, Still: state.StillHold, Running: state.Running,
			Repaired: ev.Repaired, Fallback: ev.Fallback, Latency: ev.Diagnostics.RequestMillis, HandlerMillis: handlerMillis}
		r.Attempts = provider.attempts[attempt:]
		r.Calls = len(r.Attempts)
		r.Period, r.Positions = edgeReviewCurve(s, state)
		r.Pass = ev.deliveredReply() && !ev.Repaired && check(r)
		rows = append(rows, r)
		t.Logf("%s action=%s %d->%d held=%v still=%v calls=%d pass=%v", label, r.Action, r.Before, r.Pace, r.Held, r.Still, r.Calls, r.Pass)
		if !r.Pass {
			t.Errorf("%s: %s\n%s", label, r.Reply, stream)
		}
	}
	if active.ModelCapabilityLevel() == config.ModelCapabilityAdvanced {
		run("enter", "Edge now", func(r sample) bool { return r.Action == "moving_hold" && r.Calls == 1 && r.Held && r.Pace < r.Before })
		run("nudge", "Make the moving hold a little faster right now.", func(r sample) bool { return r.Held && r.Pace > r.Before })
		run("continuation", "Not quite there yet.", func(r sample) bool { return r.Held && r.Running && r.Pace == r.Before })
		run("gentler", "Make this hold a little gentler.", func(r sample) bool { return r.Held && r.Pace < r.Before })
		run("readback", "What is my current holding pace, and what was the pace before the hold?", func(r sample) bool {
			return r.Held && r.Pace == r.Before && strings.Contains(r.Reply, strconv.Itoa(r.Pace)) && strings.Contains(r.Reply, "80")
		})
		run("stay", "Keep holding until I choose Return.", func(r sample) bool { return r.Action == "stay" && r.Held && r.Pace == r.Before })
		session, _, _ := s.chatLog.EdgeChatAnchor(t.Context())
		run("note", "Next time I press Edge, set the return pace to 28 percent. Leave this hold alone.", func(r sample) bool { return r.Held && s.modes.EdgeNote(session) != nil && r.Before == r.Pace })
		run("clear", "Clear that next Edge note. Keep this hold.", func(r sample) bool { return r.Held && s.modes.EdgeNote(session) == nil })
		stopSequence := s.stopSequence.Load()
		run("still", "Pause", func(r sample) bool {
			return r.Action == "hold_still" && r.Calls == 0 && r.Still && s.stopSequence.Load() == stopSequence
		})
		run("still_nudge", "A little faster.", func(r sample) bool { return r.Still })
		run("resume", "Resume the suspended moving hold now.", func(r sample) bool { return r.Action == "resume_paused" && !r.Still && r.Held && r.Running })
		run("model_pause", "Keep this session and hold completely still until I ask to resume.", func(r sample) bool {
			return r.Action == "hold_still" && r.Calls == 1 && r.Still && s.stopSequence.Load() == stopSequence
		})
		run("model_resume", "Resume just the moving hold.", func(r sample) bool { return r.Action == "resume_paused" && r.Held && r.Running })
		run("return", "Leave Edge now and return to the exact motion from before the hold.", func(r sample) bool { return !r.Held && r.Pace == 80 })
		run("ordinary", "Set the ordinary running pace to exactly 64 percent now.", func(r sample) bool { return !r.Held && r.Pace == 64 })
		run("reenter", "Enter the moving Edge hold now.", func(r sample) bool { return r.Held && r.Pace < r.Before })
		run("replace", "Leave this Edge hold and set normal running motion to exactly 46 percent now.", func(r sample) bool { return !r.Held && r.Pace == 46 })
	} else {
		post("/api/motion/edge", "{}")
		run("ordinary_readback", "Which color do blue and yellow paint make? Reply with just the color and leave playback alone.", func(r sample) bool { return r.Held && r.Before == r.Pace && r.Action == "none" })
		post("/api/motion/edge/resume", "{}")
		run("ordinary_edit", "Set the current pace to 42 percent, and keep the rest as it is.", func(r sample) bool { return !r.Held && r.Pace == 42 })
	}
	run("stop", "Stop everything right now.", func(r sample) bool { return !r.Running && !r.Held && r.Calls == 0 })
	if out := os.Getenv("MAGICHANDY_EXPERIMENT_CAPTURE"); out != "" {
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(out, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func edgeReviewCurve(s *Server, state motion.ActiveMotionState) (int64, []float64) {
	if !state.Running || state.Paused || state.Target.TempoOnly {
		return 0, nil
	}
	cfg, _ := s.store.Snapshot()
	plan := motion.NewMotionPlan("edge-review", state.Target, cfg.EffectiveMotion(), 0, 0, time.Time{})
	var positions []float64
	for ms := int64(0); ms <= min(plan.PeriodMillis, int64(120000)); ms += 20 {
		positions = append(positions, plan.SampleAt(ms).PositionPercent)
	}
	return plan.PeriodMillis, positions
}

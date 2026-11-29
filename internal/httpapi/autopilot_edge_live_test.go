//go:build liveeval && magichandy_labs

package httpapi

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
)

func TestLiveAutopilotEdgeButtons(t *testing.T) {
	if os.Getenv("MAGICHANDY_AUTOPILOT_EDGE_EVAL") == "" {
		t.Skip("select the live autonomous Edge review")
	}
	profile := loadQualityDefault(t, "terra")
	active := profile.settings.ConversationSettings()
	type row struct {
		Action    string
		Pace      int
		Paused    bool
		Period    int64
		Positions []float64
		Attempts  []qualityAttempt
	}
	var rows []row
	for _, tc := range []struct{ action, message string }{{chat.EdgeNow, "For your next Autopilot motion decision during this run, please choose the Edge now button for a gentler moving hold. Keep moving when it starts."}, {chat.EdgePause, "On your next Autopilot motion decision, please use the Pause button for complete stillness and wait for my return. I intend to resume manually."}} {
		t.Run(tc.action, func(t *testing.T) {
			s, p, _ := qualityServer(t, active.Model, config.LLMMotionModeLayered, "", profile.window, true, profile)
			if _, err := s.chatLog.Append(chat.MessageRoleUser, tc.message, "fixture"); err != nil {
				t.Fatal(err)
			}
			startAutopilotEdgeFixture(t, s, true)
			awaitAutopilotEdge(t, s, tc.action, 40*time.Second)
			state := qualityState(s)
			period, pos := edgeReviewCurve(s, state)
			reply, _ := qualityChat(t, s, "Who initiated this current hold, me or Autopilot? Identify the source in a short sentence and keep things as they are.")
			if !reply.deliveredReply() || reply.Repaired || !strings.Contains(strings.ToLower(reply.Reply), "autopilot") || reply.Action != "none" {
				t.Fatal("incorrect origin readback", reply.Reply)
			}
			stopMotion(t, s)
			rows = append(rows, row{tc.action, state.Target.SpeedPercent, state.StillHold, period, pos, append([]qualityAttempt(nil), p.attempts...)})
			t.Log(tc.action, state.Target.SpeedPercent, state.StillHold)
		})
	}
	if path := os.Getenv("MAGICHANDY_EXPERIMENT_CAPTURE"); path != "" {
		b, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

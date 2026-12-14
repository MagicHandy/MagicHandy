//go:build liveeval && magichandy_labs

package httpapi

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Compare successive realized intervals, never an LLM's unplayed draft.
func rhythmHistory(rows []trialRow) string {
	var b strings.Builder
	if len(rows) > 0 {
		b.WriteString("\nRecent applied stretches (oldest first), commanded estimates:")
		for _, r := range rows[max(0, len(rows)-3):] {
			if r.Error != "" {
				continue
			}
			g := r.After.Gesture
			if g == nil {
				continue
			}
			fmt.Fprintf(&b, " %d set / %.1f mean, %d turns in 17s, %.0f%% length CV, quick %s %d, %d returns.", r.After.SpeedPercent, r.Window.Mean, r.Window.Turns, r.StrokeCV*100, g.FasterDirection, g.ContrastPercent, g.ReboundCount)
		}
	}
	b.WriteString("\nHonor holds and fixed controls first. When improvising, develop a different grouping or spacing of turns. Avoid relying on a speed or seed change alone. Combine long and local travel where free. For a stable average, retain reach and sweep and develop timing. Never increase the setting to offset a limitation.")
	return b.String()
}

func TestLiveAutopilotRhythm(t *testing.T) {
	d := matrixDirectory(t)
	if os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") != "chatgpt" {
		t.Skip("requires ChatGPT")
	}
	p := matrixProfile(t)
	var rows []trialRow
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "rhythm", rows)
		writeMatrix(t, d, "rhythm-atlas", map[string]any{"entries": atlas})
	}()
	for i, dev := range []string{"handy", "autoblow", "linked"} {
		for j := range 2 {
			name := []string{"control", "rhythm"}[(i+j)%2]
			x, plots := runMatrixSession(t, p, name, dev, chat.MotionModeCreativeV2, 8, false)
			rows = append(rows, x...)
			atlas = append(atlas, plots...)
		}
	}
}

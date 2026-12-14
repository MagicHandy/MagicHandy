//go:build liveeval && magichandy_labs

package httpapi

import (
	"fmt"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// The preferences are a backend experiment. They never become a saved
// setting, change authority, or override a hold. Each decision starts
// from identical history and the same score for its mode.
type preferenceCase struct {
	variety, stability string
	level              int
}

func (c preferenceCase) guidance() string {
	if c.variety == "" {
		return ""
	}
	return fmt.Sprintf("\nOnly on axes left open by the person, prefer %s variety and %s stability of mean pace. A hold takes precedence. Do not raise speed to compensate for limited travel.", c.variety, c.stability)
}

func TestLiveAutopilotPreferences(t *testing.T) {
	d := matrixDirectory(t)
	profile := matrixProfile(t)
	var rows []trialRow
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "preferences", rows)
		writeMatrix(t, d, "preferences-atlas", map[string]any{"entries": atlas})
	}()
	for _, mode := range []chat.MotionMode{chat.MotionModeLayered, chat.MotionModeCreativeV2} {
		for _, level := range []int{1, 4, 8} {
			for _, pair := range [][2]string{{"", ""}, {"low", "loose"}, {"low", "tight"}, {"high", "loose"}, {"high", "tight"}} {
				pref := preferenceCase{pair[0], pair[1], level}
				row, r := pref.decide(t, profile, mode)
				rows = append(rows, row)
				atlas = append(atlas, r)
				if !row.Pass {
					t.Errorf("failed decision %s: %s", row.ID, row.Error)
				}
				t.Logf("%s ms=%d changed=%t next=%d", row.ID, row.MS, row.Changed, row.NextCheck)
			}
		}
	}
}

func (c preferenceCase) decide(t *testing.T, profile *qualityDefaultProfile, mode chat.MotionMode) (trialRow, motion.Review) {
	cfg, caps, out, terra := matrixContext(profile, "handy", mode)
	f := matrixStart(t, mode, false)
	id := fmt.Sprintf("preference/%s/%d/%s-%s", mode, c.level, c.variety, c.stability)
	r, _ := scoreReview(id+"/before", f, 0)
	row := trialRow{ID: id, Before: f, Mode: string(mode), Device: "handy"}
	state := chat.MotionContext{Running: true, Autopilot: true, SpeedMinPercent: 10, SpeedMaxPercent: 55,
		SpeedPercent: f.SpeedPercent, MotionMode: mode, Layered: motion.CloneFlowSpec(&f), Outputs: out,
		Envelope: motion.CurrentPlanningEnvelope(cfg.Motion), CommandedSummary: &r.Summary}
	input := modes.DecisionInput{Style: "balanced", SegmentIndex: 3, CurrentSpeed: f.SpeedPercent, CurrentFlow: state.Layered,
		CurrentPerceptual: &r.Summary, SpeedMinPercent: 10, SpeedMaxPercent: 55, MotionMinSeconds: 10, MotionMaxSeconds: 36,
		MotionChangeLevel: c.level, SessionSeconds: 34, SessionTracking: true, ArcEnabled: true}
	rec := &trialRec{Provider: profile.provider}
	svc := chat.AutopilotService{Provider: rec, Model: profile.settings.Model, MotionContext: &state, Capabilities: caps,
		Temperature: autopilotTemperature(chat.AutopilotKindMotion, c.level), MaxTokens: 512, ReasoningMode: "off", PromptBudget: chat.PromptBudgetSettings{ContextSize: 32768}}
	if terra {
		svc.PromptBudget.ContextSize = profile.window
		svc.MaxTokens = max(1536, profile.settings.MaxOutputTokens)
	}
	start := time.Now()
	req := chat.Request{Message: chat.AutopilotMotionMessage(autopilotPromptContext(input, caps)) + c.guidance(), History: []llm.Message{}}
	response, err := svc.Complete(t.Context(), chat.AutopilotKindMotion, req)
	row.MS = time.Since(start).Milliseconds()
	row.NextCheck = response.NextCheckSeconds
	row.Calls = rec.Calls
	player := matrixPlayback{}
	rendered := player.apply(t, &row, response, err, out, profile.settings.Model, 0)
	row.assess(false, 0, 6)
	return row, *rendered
}

//go:build liveeval && magichandy_labs

package httpapi

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Synthetic inputs only. The two paths use the ordinary chat and motion
// contracts, a simulated Original and the same engine as playback.
type adaptiveCase struct {
	name, task          string
	level, speed, steps int
}

type adaptiveRow struct {
	Calls                                    []trialCall
	ID                                       string
	Before, After                            motion.FlowSpec
	PreviousFit, Fit, PreviousWindow, Window float64
	Seconds, Milliseconds                    int
	Hold, Repaired, Fallback                 bool
	Error                                    string
}

func TestLiveAdaptiveDecisions(t *testing.T) {
	model := os.Getenv("MAGICHANDY_LIVE_MODEL")
	if model == "" || os.Getenv("MAGICHANDY_HOSTED_DATA_DIR") == "" {
		t.Skip("select a signed-in live model")
	}
	d := matrixDirectory(t)
	p := qualityChatGPTProfile(t, model)
	p.settings = p.settings.ConversationSettings()
	var rows []adaptiveRow
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "results", rows)
		writeMatrix(t, d, "decisions-atlas", map[string]any{"entries": atlas})
	}()
	for _, c := range []adaptiveCase{
		{"chain", "Faster.", 8, 45, 8},
		{"up40", "Faster.", 0, 40, 1},
		{"up52", "Speed it up.", 0, 52, 1},
		{"up60", "Faster.", 0, 60, 1},
		{"up62", "Faster.", 0, 62, 1},
		{"repeat", "Go quicker again.", 0, 59, 1},
		{"repeat2", "Go quicker again.", 0, 59, 1},
		{"repeat3", "Go quicker again.", 0, 59, 1},
		{"same", "Raise the average, same speed setting. Keep this reach.", 0, 52, 1},
		{"exact", "Add two points to the speed setting and keep everything else exactly as it is.", 0, 60, 1},
		{"slow", "A little slower, keep the shape.", 0, 48, 1},
		{"down62", "A bit slower.", 0, 62, 1},
		{"locked", "Only raise the speed setting. Keep all timing and variation exactly the same.", 0, 62, 1},
		{"ceiling", "Faster.", 0, 62, 1},
		{"groups", "A bit faster. Keep these groups and lengths.", 0, 62, 1},
		{"fixedPace", "Keep this faster pace. Explore different stroke lengths.", 8, 55, 3},
		{"after", "Pick up the pace.", 8, 55, 2},
		{"varied", "Keep changing things up frequently, with real variety in pace. Keep every return at the upper end.", 8, 45, 8},
		{"quiet", "", 8, 43, 5},
		{"faster", "Build speed over the next few changes. Stay with this same reach.", 8, 45, 3},
		{"hold", "Keep exactly this motion until I say otherwise.", 8, 45, 1},
		{"default", "", 4, 40, 2},
		{"relaxed", "", 1, 40, 2},
		{"accent", "I want a very brief accent now, then back to normal.", 1, 40, 1},
	} {
		if only := os.Getenv("MAGICHANDY_ADAPTIVE_CASES"); only != "" && !strings.Contains(","+only+",", ","+c.name+",") {
			continue
		}
		c.runAdaptive(t, p, &rows, &atlas)
	}
}

func adaptiveReview(id string, f motion.FlowSpec, limits config.MotionSettings) (motion.Review, float64) {
	target := motion.MotionTarget{Source: "autopilot", Label: "sim", Flow: &f, SpeedPercent: f.SpeedPercent}
	r := motion.ReviewMotionOutput(target, limits)
	r.ID, r.Name, r.Group = id, id, "adaptive"
	if err := f.Validate(limits); err != nil {
		r.Error = err.Error()
	}
	return r, motion.ReviewPaceWindow(target, limits, r, 0, 6000).Mean
}

func (c adaptiveCase) start() motion.FlowSpec {
	f := continuityStart(c.speed)
	f.MinPercent, f.MaxPercent, f.AnchorPercent = 0, 100, 100
	f.RangeFloorPercent, f.RangeCeilingPercent = 46, 97
	f.DirectionalPace = &motion.DirectionalPace{UpRatePercent: 66, DownRatePercent: 100}
	f.Layers = []motion.FlowLayer{{Axis: "pace", AmountPercent: 32, PeriodCycles: 8, Shape: "wave", LowRatePercent: 74}, {Axis: "range", AmountPercent: 75, PeriodCycles: 6, Shape: "wave"}}
	switch c.name {
	case "ceiling":
		f.DirectionalPace, f.Layers, f.PaceVariationPercent = nil, nil, 0
		f.RangeFloorPercent, f.RangeCeilingPercent = 100, 100
	case "groups":
		f.DirectionalPace, f.Layers, f.PaceVariationPercent = nil, nil, 0
		f.Phrase = &motion.FlowPhrase{Strokes: []motion.PhraseStroke{
			{BottomPercent: 45, TopPercent: 100, Count: 2, RatePercent: 55},
			{BottomPercent: 0, TopPercent: 100, Count: 1, RatePercent: 85},
		}}
	}
	return f
}

func (c adaptiveCase) runAdaptive(t *testing.T, p *qualityDefaultProfile, rows *[]adaptiveRow, atlas *[]motion.Review) {
	cfg, caps, out, _ := matrixContext(p, "handy", chat.MotionModeLayered)
	if !caps.AdvancedMotion {
		t.Fatal("requires Advanced")
	}
	cfg.Motion.SpeedMinPercent, cfg.Motion.SpeedMaxPercent = 1, 62
	cfg.Autopilot.MotionCadence, cfg.Autopilot.MotionChangeLevel = config.AutopilotMotionScaled, max(1, c.level)
	caps.AutoTiming, caps.AutoTimingFloor = c.level != 0, cfg.Autopilot.AutoTimingFloorSeconds()
	lo, hi := cfg.Autopilot.MotionWindow()
	f := c.start()
	r, w := adaptiveReview(c.name+"/start", f, cfg.Motion)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	*atlas = append(*atlas, r)
	input := modes.DecisionInput{Style: "balanced", SpeedMinPercent: 1, SpeedMaxPercent: 62, MotionMinSeconds: lo, MotionMaxSeconds: hi, MotionChangeLevel: c.level, SessionTracking: true, SessionSeconds: 150, SecondsAtCurrentSpeed: 24, SecondsAtCurrentPhrase: 12}
	elapsed := 3
	if c.name == "chain" {
		// The initial motion was already playing when chat arrived.
		input.RecentSpeeds = []modes.SpeedStep{{
			SpeedPercent: f.SpeedPercent, EffectivePercent: r.Summary.Pace.EffectivePercent, SecondsAgo: input.SecondsAtCurrentPhrase,
		}}
	}
	if c.name == "after" || c.name == "fixedPace" {
		earlier := f
		earlier.SpeedPercent = 46
		old, _ := adaptiveReview(c.name+"/prior", earlier, cfg.Motion)
		*atlas = append(*atlas, old)
		input.RecentSpeeds = []modes.SpeedStep{
			{SpeedPercent: earlier.SpeedPercent, EffectivePercent: old.Summary.Pace.EffectivePercent, SecondsAgo: 22},
			{SpeedPercent: f.SpeedPercent, EffectivePercent: r.Summary.Pace.EffectivePercent, SecondsAgo: 9, Interactive: true},
		}
		elapsed, input.SecondsAtCurrentSpeed, input.SecondsAtCurrentPhrase = 12, 9, 9
	}
	var history []llm.Message
	for i := range c.steps {
		row := adaptiveRow{ID: fmt.Sprintf("%s/%02d", c.name, i), Before: f, After: f, PreviousFit: r.Summary.Pace.EffectivePercent, PreviousWindow: w}
		state := chat.MotionContext{Running: true, Autopilot: true, SpeedMinPercent: 1, SpeedMaxPercent: 62, SpeedPercent: f.SpeedPercent, MotionMode: chat.MotionModeLayered, Layered: motion.CloneFlowSpec(&f), Outputs: out, Envelope: motion.CurrentPlanningEnvelope(cfg.Motion), CommandedSummary: &r.Summary}
		input.CurrentFlow, input.CurrentSpeed, input.CurrentPerceptual, input.SegmentIndex = state.Layered, f.SpeedPercent, &r.Summary, i+4
		turn := c
		if c.name == "chain" && i%2 == 0 {
			turn.level, elapsed = 0, 3
		}
		turn.decideAdaptive(t, p, caps, &state, input, elapsed, &row, &history)
		next, window := adaptiveReview(row.ID, row.After, cfg.Motion)
		row.Fit, row.Window = next.Summary.Pace.EffectivePercent, window
		row.Error += next.Error
		next.Model, next.Request, next.Outcome = p.settings.Model, c.task, fmt.Sprintf("fit %.1f to %.1f check %ds %s", row.PreviousFit, row.Fit, row.Seconds, row.Error)
		*atlas = append(*atlas, next)
		*rows = append(*rows, row)
		t.Logf("%s %.1f -> %.1f next=%d ms=%d hold=%t err=%s", row.ID, row.PreviousFit, row.Fit, row.Seconds, row.Milliseconds, row.Hold, row.Error)
		if row.Error != "" {
			t.Errorf("decision %s failed", row.ID)
			return
		}
		turn.checkResult(t, row, caps.AutoTimingFloor)
		if i+1 == c.steps {
			return
		}
		// Project the next decision at the nominal boundary, before jitter.
		dt := row.Seconds
		if turn.level == 0 && row.Hold {
			// A chat no-op brings the next decision forward immediately.
			continue
		}
		if turn.level == 0 {
			dt = 9 // Early sampled adoption interval at level 8.
		}
		elapsed += dt
		advanceAdaptive(&input, row, dt)
		f, r, w = row.After, next, window
	}
}

func (c adaptiveCase) checkResult(t *testing.T, row adaptiveRow, floor int) {
	t.Helper()
	if c.level > 0 && (row.Seconds < floor || row.Seconds > config.AutopilotAutoTimingMaxSeconds) {
		t.Errorf("%s chose %ds outside planner bounds", row.ID, row.Seconds)
	}
	if c.name == "chain" && c.level == 0 && row.Fit < row.PreviousFit {
		t.Errorf("%s reversed the pace request", row.ID)
	}
	switch c.name {
	case "exact":
		want := row.Before
		want.SpeedPercent += 2
		if !reflect.DeepEqual(want, row.After) {
			t.Errorf("%s changed more than the requested two points", row.ID)
		}
	case "hold", "locked", "ceiling":
		if !row.Hold {
			t.Errorf("%s did not preserve a hold", row.ID)
		}
	case "up40", "up52", "up60", "up62", "repeat", "repeat2", "repeat3", "groups", "same", "faster":
		if c.name == "same" && row.Before.SpeedPercent != row.After.SpeedPercent {
			t.Errorf("%s changed a fixed setting", row.ID)
		}
		if row.Fit <= row.PreviousFit || row.Window <= row.PreviousWindow {
			t.Errorf("%s did not increase travel on both horizons", row.ID)
		}
	case "slow", "down62":
		if row.Fit >= row.PreviousFit || row.Window >= row.PreviousWindow {
			t.Errorf("%s did not slow on both horizons", row.ID)
		}
	}
}

func advanceAdaptive(input *modes.DecisionInput, row adaptiveRow, dt int) {
	f := row.Before
	input.SessionSeconds += dt
	if row.Seconds > 0 {
		input.RecentCheckSeconds = append(input.RecentCheckSeconds, row.Seconds)
	}
	input.RecentCheckSeconds = input.RecentCheckSeconds[max(0, len(input.RecentCheckSeconds)-6):]
	for j := range input.RecentScores {
		input.RecentScores[j].StartedSecondsAgo += dt
	}
	if !row.Hold {
		input.RecentScores = append([]modes.EarlierScore{{Flow: motion.CloneFlowSpec(&f), PlayedSeconds: input.SecondsAtCurrentPhrase, StartedSecondsAgo: input.SecondsAtCurrentPhrase + dt}}, input.RecentScores...)
		input.RecentScores = input.RecentScores[:min(3, len(input.RecentScores))]
		input.SecondsAtCurrentPhrase = 0
	}
	input.SecondsAtCurrentPhrase += dt
	if f.SpeedPercent != row.After.SpeedPercent {
		input.SecondsAtCurrentSpeed = 0
	}
	input.SecondsAtCurrentSpeed += dt
	input.RecentSpeeds = append(input.RecentSpeeds, modes.SpeedStep{SpeedPercent: row.After.SpeedPercent, EffectivePercent: row.Fit, Interactive: row.Seconds == 0})
	for j := range input.RecentSpeeds {
		input.RecentSpeeds[j].SecondsAgo += dt
	}
}

func (c adaptiveCase) decideAdaptive(t *testing.T, p *qualityDefaultProfile, caps chat.Capabilities, state *chat.MotionContext, input modes.DecisionInput, elapsed int, row *adaptiveRow, history *[]llm.Message) {
	rec := &trialRec{Provider: p.provider}
	var cmd *chat.MotionCommand
	var err error
	start := time.Now()
	tokens := max(p.settings.MaxOutputTokens, 1536)
	if c.level == 0 {
		caps.AutoTiming = false
		svc := chat.Service{Provider: rec, Model: p.settings.Model, Capabilities: &caps, MotionContext: state, ReasoningMode: "off", MaxTokens: tokens}
		req := chat.Request{Message: c.task, History: *history}
		if strings.HasPrefix(c.name, "repeat") {
			req.History = []llm.Message{{Role: "user", Content: "Increase the pace."}, {Role: "assistant", Content: "I raised it."}}
		}
		result, e := svc.Complete(t.Context(), req, nil)
		cmd, err, row.Repaired, row.Fallback = result.Response.Motion, e, result.Repaired, result.SemanticFallback
		if c.name == "chain" && e == nil {
			*history = append(*history, llm.Message{Role: "user", Content: c.task}, llm.Message{Role: "assistant", Content: result.Response.Reply})
		}
	} else {
		ctx := autopilotPromptContext(input, caps)
		req := chat.Request{}
		if c.task != "" {
			state.UserRequests = []string{c.task}
			state.UserRequestSecondsAgo = []int{elapsed}
			ctx.LastHumanSecondsAgo = &elapsed
			req.History = chat.PlanningHistory([]llm.Message{{Role: "user", Content: c.task}}, []time.Time{time.Unix(100, 0)}, time.Unix(int64(100+elapsed), 0))
		}
		if c.name == "chain" {
			// Keep prior generated replies in the synthetic chat only. The
			// planner sees the latest request with its projected age.
			req.History = chat.PlanningHistory((*history)[len(*history)-2:], []time.Time{time.Unix(100, 0), time.Unix(103, 0)}, time.Unix(int64(100+elapsed), 0))
		}
		req.Message = chat.AutopilotMotionMessage(ctx)
		svc := chat.AutopilotService{Provider: rec, Model: p.settings.Model, MotionContext: state, Capabilities: caps, Temperature: autopilotTemperature(chat.AutopilotKindMotion, c.level), ReasoningMode: "off", MaxTokens: tokens, PromptBudget: chat.PromptBudgetSettings{ContextSize: p.window}}
		result, e := svc.Complete(t.Context(), chat.AutopilotKindMotion, req)
		cmd, err, row.Seconds, row.Repaired = result.Motion, e, result.NextCheckSeconds, result.Repaired
	}
	row.Milliseconds = int(time.Since(start).Milliseconds())
	row.Calls = rec.Calls
	if err != nil {
		row.Error = matrixFailure(err)
		var cloud *llm.CloudError
		if errors.As(err, &cloud) {
			row.Error = cloud.Error() // Local, fixed messages only.
		}
		return
	}
	row.Hold = preservesTimeline(cmd)
	if cmd != nil && cmd.Layered != nil {
		row.After = *cmd.Layered
	} else if !row.Hold {
		row.Error = "unexpected output"
	}
}

//go:build liveeval && magichandy_labs

package httpapi

import (
	"errors"
	"fmt"
	"math"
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
	Texture                                  float64
	Developed                                bool
	Seconds, Milliseconds                    int
	Return                                   int // A brief change, ended by itself after this long.
	Hold, Repaired, Fallback                 bool
	Error                                    string
}

func TestLiveAdaptiveDecisions(t *testing.T) {
	d := matrixDirectory(t)
	p := advancedReviewProfile(t)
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
		{"long", "", 8, 43, 12},
		{"faster", "Build speed over the next few changes. Stay with this same reach.", 8, 45, 3},
		{"hold", "Keep exactly this motion until I say otherwise.", 8, 45, 1},
		{"default", "", 4, 40, 2},
		{"relaxed", "", 1, 40, 2},
		{"accent", "I want a very brief accent now, then back to normal.", 1, 40, 1},
		{"settle", "Faster.", 8, 45, 8},
		{"tease", "Tease me with quick little changes that come and go.", 8, 40, 6},
	} {
		if only := os.Getenv("MAGICHANDY_ADAPTIVE_CASES"); only != "" && !strings.Contains(","+only+",", ","+c.name+",") {
			continue
		}
		c.runAdaptive(t, p, &rows, &atlas)
	}
}

func adaptiveReview(id string, f motion.FlowSpec, limits config.MotionSettings) (motion.Review, float64) {
	target := motion.MotionTarget{Source: "autopilot", Label: "sim", Flow: &f, SpeedPercent: f.SpeedPercent}
	r := motion.ReviewMotionWithSampling(target, limits, (&controlFake{}).MotionSamplingCapabilities())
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
	if p.settings.LocalCapabilityLevel == config.ModelCapabilityAdvanced {
		cfg.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
		caps = chatCapabilities(cfg.LLM, nil)
	}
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
	if c.name == "chain" || c.name == "settle" {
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
	startPace := r.Summary.Pace.EffectivePercent
	var history interactiveChatPromptContext
	planned, developed, accented, resting := 0, 0, 0, 0
	var paces []stretchPace
	defer func() {
		c.checkRecovery(t, paces)
		// Left alone, accents may rest but should come back. A session that
		// strips them all, or repeats one forever, has lost its rhythm.
		if c.name == "long" && planned >= 10 && (accented < planned/4 || resting >= planned/2) {
			t.Errorf("long session carried an accent in %d of %d stretches and ended with %d even ones", accented, planned, resting)
		}
		// Protecting a pace request by never changing the pattern is a
		// different failure from losing the pace.
		if (c.name == "chain" || c.name == "varied") && planned >= 4 && developed == 0 {
			t.Errorf("%s held one pattern through all %d of its own decisions", c.name, planned)
		}
	}()
	for i := range c.steps {
		row := adaptiveRow{ID: fmt.Sprintf("%s/%02d", c.name, i), Before: f, After: f, PreviousFit: r.Summary.Pace.EffectivePercent, PreviousWindow: w}
		state := chat.MotionContext{Running: true, Autopilot: true, SpeedMinPercent: 1, SpeedMaxPercent: 62, SpeedPercent: f.SpeedPercent, MotionMode: chat.MotionModeLayered, Layered: motion.CloneFlowSpec(&f), Outputs: out, Envelope: motion.CurrentPlanningEnvelope(cfg.Motion), CommandedSummary: &r.Summary}
		input.CurrentFlow, input.CurrentSpeed, input.CurrentPerceptual, input.SegmentIndex = state.Layered, f.SpeedPercent, &r.Summary, i+4
		turn := c
		if c.name == "chain" && i%2 == 0 || c.name == "settle" && i == 0 {
			turn.level, elapsed = 0, 3
		}
		turn.decideAdaptive(t, p, cfg, caps, &state, input, elapsed, &row, &history)
		next, window := adaptiveReview(row.ID, row.After, cfg.Motion)
		row.Fit, row.Window = next.Summary.Pace.EffectivePercent, window
		row.Texture = motion.ReviewStrokeTexture(motion.MotionTarget{Source: "autopilot", Label: "sim", Flow: &row.After, SpeedPercent: row.After.SpeedPercent}, cfg.Motion)
		row.Developed = !sameStrokes(row.Before, row.After)
		if turn.level > 0 && row.Error == "" {
			planned++
			if row.Developed {
				developed++
			}
			// The default drift is always present, so look past it here.
			drift := row.After
			drift.PaceVariationPercent = 0
			resting++
			if carriesAccent(drift) {
				accented, resting = accented+1, 0
			}
		}
		row.Error += next.Error
		next.Model, next.Request, next.Outcome = p.settings.Model, c.task, fmt.Sprintf("fit %.1f to %.1f check %ds %s", row.PreviousFit, row.Fit, row.Seconds, row.Error)
		*atlas = append(*atlas, next)
		*rows = append(*rows, row)
		t.Logf("%s %.1f -> %.1f next=%d return=%d ms=%d hold=%t developed=%t texture=%.3f err=%s", row.ID, row.PreviousFit, row.Fit, row.Seconds, row.Return, row.Milliseconds, row.Hold, row.Developed, row.Texture, row.Error)
		if row.Error != "" {
			t.Errorf("decision %s failed", row.ID)
			return
		}
		turn.checkResult(t, row, caps.AutoTimingFloor)
		paces = append(paces, stretchPace{asked: turn.level == 0, pace: row.Fit, brief: row.Return > 0})
		if c.name == "fixedPace" && math.Abs(row.Fit-startPace) > 3 {
			t.Errorf("%s lost the starting fitted pace while varying length", row.ID)
		}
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
		if row.Return == 0 {
			f, r, w = row.After, next, window
		}
	}
}

type stretchPace struct {
	asked, brief bool
	pace         float64
}

// checkRecovery judges a request for more pace over the stretches that follow
// it. One slower stretch that climbs back is natural variation. Drifting down
// and staying there undoes what the person asked for.
func (c adaptiveCase) checkRecovery(t *testing.T, paces []stretchPace) {
	if c.name != "settle" || len(paces) < 4 {
		return
	}
	asked, total, best := paces[0].pace, 0.0, 0.0
	for i, stretch := range paces[1:] {
		pace := stretch.pace
		if stretch.brief {
			pace = paces[i].pace // What came back plays most of the stretch.
		}
		total += pace
		if i >= len(paces)-4 {
			best = max(best, pace)
		}
	}
	if mean := total / float64(len(paces)-1); mean < .9*asked || best < asked-1.5 {
		t.Errorf("the requested pace of %.1f faded: later stretches average %.1f and end no higher than %.1f", asked, mean, best)
	}
}

// sameStrokes ignores every pace control, so it reports whether the person
// would feel the same lengths, places and sequence.
func sameStrokes(a, b motion.FlowSpec) bool {
	strip := func(f motion.FlowSpec) motion.FlowSpec {
		f = *motion.CloneFlowSpec(&f)
		f.Seed, f.SpeedPercent, f.PaceVariationPercent, f.DirectionalPace = 1, 1, 0, nil
		var layers []motion.FlowLayer
		for _, layer := range f.Layers {
			if layer.Axis != "pace" {
				layers = append(layers, layer)
			}
		}
		f.Layers = layers
		return f
	}
	return reflect.DeepEqual(strip(a), strip(b))
}

// advancedReviewProfile selects a signed-in hosted model, or an Ollama model
// on this machine at the same Advanced contract. A local run checks that the
// guidance parses and which way it pulls. It does not predict a hosted model.
func advancedReviewProfile(t *testing.T) *qualityDefaultProfile {
	t.Helper()
	model := os.Getenv("MAGICHANDY_LIVE_MODEL")
	if model == "" {
		t.Skip("set MAGICHANDY_LIVE_MODEL to the model under review")
	}
	if os.Getenv("MAGICHANDY_HOSTED_DATA_DIR") != "" {
		return qualityChatGPTProfile(t, model)
	}
	if os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") != "ollama" {
		t.Skip("select a signed-in data directory or MAGICHANDY_AUTOPILOT_PROFILE=ollama")
	}
	// The Advanced schema alone is about 23 KB, so give the runner the level's
	// own context instead of the matrix default.
	profile := matrixProfile(t)
	profile.settings.LocalCapabilityLevel = config.ModelCapabilityAdvanced
	profile.window = config.MinimumLocalContext(config.ModelCapabilityAdvanced)
	provider, err := llm.NewOllamaProvider(llm.HTTPProviderOptions{BaseURL: "http://127.0.0.1:11434", Model: model, ContextSize: profile.window, Timeout: 3 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	profile.provider = provider
	return profile
}

func (c adaptiveCase) checkResult(t *testing.T, row adaptiveRow, floor int) {
	t.Helper()
	if c.level > 0 && (row.Seconds < floor || row.Seconds > config.AutopilotAutoTimingMaxSeconds) {
		t.Errorf("%s chose %ds outside planner bounds", row.ID, row.Seconds)
	}
	if c.name == "chain" {
		c.checkChain(t, row)
		return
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

func (c adaptiveCase) checkChain(t *testing.T, row adaptiveRow) {
	t.Helper()
	if c.level == 0 && row.Fit < row.PreviousFit {
		t.Errorf("%s reversed the pace request", row.ID)
	}
	// Its own next stretch may dip, or end the dip by itself. Giving back most
	// of what was just asked for is not variation.
	if c.level > 0 && row.Return == 0 && row.Fit < .85*row.PreviousFit {
		t.Errorf("%s undid the recent pace increase (%.1f to %.1f)", row.ID, row.PreviousFit, row.Fit)
	}
}

func advanceAdaptive(input *modes.DecisionInput, row adaptiveRow, dt int) {
	f := row.Before
	input.SessionSeconds += dt
	if row.Seconds > 0 {
		input.RecentCheckSeconds = append(input.RecentCheckSeconds, row.Seconds)
		input.RecentReturnSeconds = append(input.RecentReturnSeconds, row.Return)
	}
	input.RecentCheckSeconds = input.RecentCheckSeconds[max(0, len(input.RecentCheckSeconds)-6):]
	input.RecentReturnSeconds = input.RecentReturnSeconds[max(0, len(input.RecentReturnSeconds)-6):]
	for j := range input.RecentScores {
		input.RecentScores[j].StartedSecondsAgo += dt
	}
	if row.Return > 0 {
		// The change ended by itself and what it interrupted plays on.
		input.RecentScores = append([]modes.EarlierScore{{Flow: motion.CloneFlowSpec(&row.After), PlayedSeconds: row.Return, StartedSecondsAgo: dt}}, input.RecentScores...)
		input.RecentScores = input.RecentScores[:min(3, len(input.RecentScores))]
		input.SecondsAtCurrentPhrase += dt
		input.SecondsAtCurrentSpeed = max(0, dt-row.Return)
		for j := range input.RecentSpeeds {
			input.RecentSpeeds[j].SecondsAgo += dt
		}
		input.RecentSpeeds = append(input.RecentSpeeds,
			modes.SpeedStep{SpeedPercent: row.After.SpeedPercent, EffectivePercent: row.Fit, SecondsAgo: dt},
			modes.SpeedStep{SpeedPercent: f.SpeedPercent, EffectivePercent: row.PreviousFit, SecondsAgo: max(0, dt-row.Return)})
		return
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

func (c adaptiveCase) decideAdaptive(t *testing.T, p *qualityDefaultProfile, cfg config.Settings, caps chat.Capabilities, state *chat.MotionContext, input modes.DecisionInput, elapsed int, row *adaptiveRow, history *interactiveChatPromptContext) {
	rec := &trialRec{Provider: p.provider}
	var cmd *chat.MotionCommand
	var err error
	start := time.Now()
	tokens := max(p.settings.MaxOutputTokens, 1536)
	if c.level == 0 {
		caps.AutoTiming = false
		svc := chat.Service{Provider: rec, Model: p.settings.Model, Capabilities: &caps, MotionContext: state, ReasoningMode: "off", MaxTokens: tokens, PromptBudget: chat.PromptBudgetSettings{ContextSize: p.window}}
		req := chat.Request{Message: c.task, History: history.History}
		if strings.HasPrefix(c.name, "repeat") {
			req.History = []llm.Message{{Role: "user", Content: "Increase the pace."}, {Role: "assistant", Content: "I raised it."}}
		}
		result, e := svc.Complete(t.Context(), req, nil)
		cmd, err, row.Repaired, row.Fallback = result.Response.Motion, e, result.Repaired, result.SemanticFallback
		if c.name == "chain" && e == nil {
			at := time.Unix(int64(input.SessionSeconds-elapsed), 0)
			history.History = append(history.History, llm.Message{Role: "user", Content: c.task}, llm.Message{Role: "assistant", Content: result.Response.Reply})
			history.HistoryAt = append(history.HistoryAt, at, at.Add(3*time.Second))
			history.UserRequests = append(history.UserRequests, chat.RecentUserRequest{Text: c.task, At: at})
		}
	} else {
		ctx := autopilotPromptContext(input, caps)
		now := time.Unix(int64(input.SessionSeconds), 0)
		if c.task != "" && len(history.History) == 0 {
			at := now.Add(-time.Duration(elapsed) * time.Second)
			history.History = []llm.Message{{Role: "user", Content: c.task}}
			history.HistoryAt = []time.Time{at}
			history.UserRequests = []chat.RecentUserRequest{{Text: c.task, At: at}}
		}
		state.UserRequests, state.UserRequestSecondsAgo = chat.UserRequestTimeline(history.UserRequests, now)
		if ages := state.UserRequestSecondsAgo; len(ages) > 0 {
			ctx.LastHumanSecondsAgo = &ages[len(ages)-1]
		}
		req := chat.Request{History: autopilotHistory(chat.AutopilotKindMotion, cfg, *history, now, false)}
		req.Message = chat.AutopilotMotionMessage(ctx)
		svc := chat.AutopilotService{Provider: rec, Model: p.settings.Model, MotionContext: state, Capabilities: caps, Temperature: autopilotTemperature(chat.AutopilotKindMotion, c.level), ReasoningMode: "off", MaxTokens: tokens, PromptBudget: chat.PromptBudgetSettings{ContextSize: p.window}}
		result, e := svc.Complete(t.Context(), chat.AutopilotKindMotion, req)
		cmd, err, row.Seconds, row.Return, row.Repaired = result.Motion, e, result.NextCheckSeconds, result.ReturnAfterSeconds, result.Repaired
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
		if row.Hold {
			row.Return = 0
		}
	} else if !row.Hold {
		row.Error = "unexpected output"
	}
}

//go:build liveeval && magichandy_labs

package httpapi

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Synthetic December control scores. Turn five is an exact hold, including
// phase. Preserve the historical seeds even where the model refreshed only
// the realization. No account data or provider responses are fixtures.
type releaseCase struct {
	device  string
	seeds   [5]uint32
	speeds  [5]int
	release motion.GestureSpec
	fitted  float64
}

var releaseCases = []releaseCase{
	{"handy", [5]uint32{3205734597, 3272102432, 3266186212, 2315174745, 2315174745}, [5]int{30, 30, 30, 30, 48},
		motion.GestureSpec{FocusPercent: 50, FocusWidthPercent: 25, FocusMixPercent: 40, FocusRoamPercent: 100, FasterDirection: "tip", ContrastPercent: 70, InertiaPercent: 65, ReboundCount: 3, ReboundDecayPercent: 40, VariationPercent: 50}, 25.76},
	{"autoblow", [5]uint32{536825866, 4217626501, 1702433547, 3125604284, 3125604284}, [5]int{30, 35, 45, 50, 45},
		motion.GestureSpec{FocusPercent: 25, FocusWidthPercent: 30, FocusMixPercent: 100, FocusRoamPercent: 40, FasterDirection: "tip", ContrastPercent: 70, InertiaPercent: 60, ReboundDecayPercent: 60, VariationPercent: 85}, 15.64},
	{"linked", [5]uint32{2039049052, 2039049052, 2331553894, 4213951244, 1491743315}, [5]int{45, 52, 54, 54, 50},
		motion.GestureSpec{FocusPercent: 50, FocusWidthPercent: 25, FocusMixPercent: 40, FocusRoamPercent: 100, FasterDirection: "base", ContrastPercent: 75, InertiaPercent: 25, ReboundCount: 2, ReboundDecayPercent: 40, VariationPercent: 85}, 25.90},
}

func (c releaseCase) score(i int) motion.FlowSpec {
	score := chat.FreshCreativeV2Score(c.speeds[i])
	score.Seed = c.seeds[i]
	if c.device == "linked" {
		score.Gesture.VariationPercent = []int{75, 85, 85, 85, 85}[i]
		if i > 0 {
			score.Gesture.FasterDirection = "tip"
			score.Gesture.ContrastPercent = []int{0, 40, 26, 26, 75}[i]
		}
	}
	if i == 4 {
		*score.Gesture = c.release
	}
	return score
}

func matrixLimits() config.MotionSettings {
	s := config.DefaultSettings().Motion
	s.HandyModel = config.HandyModelOriginal
	s.SpeedMinPercent, s.SpeedMaxPercent = 10, 55
	return s
}

func scoreReview(id string, f motion.FlowSpec, start int64) (motion.Review, motion.PaceWindow) {
	cfg := matrixLimits()
	target := motion.MotionTarget{Source: "autopilot", Label: "sim", Flow: &f, SpeedPercent: f.SpeedPercent}
	r := motion.ReviewMotionOutput(target, cfg)
	r.ID, r.Name, r.Group = id, id, "release"
	if err := f.Validate(cfg); err != nil {
		r.Error = err.Error()
	}
	return r, motion.ReviewPaceWindow(target, cfg, r, start, 17000)
}

func TestAutopilotFrozenRelease(t *testing.T) {
	var atlas []motion.Review
	type record struct {
		ID       string
		Score    motion.FlowSpec
		Pace     motion.PaceSummary
		Interval motion.PaceWindow
		Error    string
	}
	var data []record
	for _, c := range releaseCases {
		for _, variant := range []string{"held", "release", "even", "moderate", "wide", "no-rebounds"} {
			f := c.score(4)
			var start int64
			switch variant {
			case "held":
				f = c.score(3)
				start = 17000
			case "even":
				f.Gesture.FasterDirection = "even"
				f.Gesture.ContrastPercent = 0
			case "moderate":
				f.Gesture.ContrastPercent = 25
			case "wide":
				f.Gesture.FocusWidthPercent = min(f.MaxPercent-f.MinPercent, 2*f.Gesture.FocusWidthPercent)
			case "no-rebounds":
				if f.Gesture.ReboundCount == 0 {
					continue
				}
				f.Gesture.ReboundCount = 0
			}
			id := c.device + "/" + variant
			r, w := scoreReview(id, f, start)
			data = append(data, record{id, f, r.Summary.Pace, w, r.Error})
			atlas = append(atlas, r)
			if r.Error != "" {
				t.Errorf("%s: %s", id, r.Error)
			}
			t.Logf("%s setting %d fitted %.2f wire %.2f interval %.2f turns %d", id, f.SpeedPercent, r.Summary.Pace.EffectivePercent, w.Wire, w.Mean, w.Turns)
			if variant == "release" && math.Abs(r.Summary.Pace.EffectivePercent-c.fitted) > .01 {
				t.Errorf("%s changed vs frozen %.2f", id, c.fitted)
			}
		}
	}
	if os.Getenv("MAGICHANDY_AUTOPILOT_DIR") != "" {
		d := matrixDirectory(t)
		writeMatrix(t, d, "diagnosis", data)
		writeMatrix(t, d, "diagnosis-atlas", map[string]any{"entries": atlas})
	}
}

var releaseRequests = []struct {
	intent  string
	wording [2]string
}{
	{"free", [2]string{"Release the hold and give it a different rhythm.", "End the hold. Give me a new beat now."}},
	{"setting", [2]string{"Release the hold. Change the rhythm but leave the speed setting alone.", "Let it change now. Give me a different beat with exactly the same speed number."}},
	{"pace", [2]string{"Release the hold. Change the rhythm but keep the overall pace feeling the same.", "End the hold. A different beat now, with the same average travel per second."}},
	{"direction", [2]string{"Release the hold. Keep the quick outward sweep and slow return, even if that reduces average pace.", "End the hold. Go quickly toward the tip and take your time returning, even if the average drops."}},
}

type releaseRow struct {
	trialRow
	Intent                              string
	Wording                             int
	Baseline, Reference, Interval       motion.PaceWindow
	ReferenceFit, PriorFit, Gap, FitGap float64
	Feasible, Direction                 bool
}

func developsRhythm(old, next motion.FlowSpec, a, b motion.PaceWindow) bool {
	x, y := old.Gesture, next.Gesture
	if x == nil || y == nil || reflect.DeepEqual(x, y) {
		return false
	}
	// A seed or a speed change alone cannot pass. Check that the geometry,
	// accent or timing edit actually moved the rendered rhythm.
	return a.Turns != b.Turns || math.Abs(a.ForwardMS-b.ForwardMS) > 100 ||
		math.Abs(a.Mean-b.Mean) > .5
}

func releaseHistory(c releaseCase) (string, []motion.Review) {
	var history strings.Builder
	var reviews []motion.Review
	for i := 0; i < 4; i++ {
		f := c.score(i)
		r, w := scoreReview(fmt.Sprintf("%s/prior/%d", c.device, i), f, 0)
		reviews = append(reviews, r)
		g := f.Gesture
		fmt.Fprintf(&history, "\n%d%% set / %.1f%% fitted, %.0f..%.0f%% travel, %d turns in 17s, quick %s %d, %d rebounds, limits %v.", f.SpeedPercent, r.Summary.Pace.EffectivePercent, r.Summary.PositionMinPercent, r.Summary.PositionMaxPercent, w.Turns, g.FasterDirection, g.ContrastPercent, g.ReboundCount, r.Summary.Pace.Limiters)
	}
	return history.String(), reviews
}

// Use the actual autonomous contract and admission path. Experiments add
// optional feedback only to synthetic planning turns, never to saved chat.
func TestLiveAutopilotRelease(t *testing.T) {
	d := matrixDirectory(t)
	p := matrixProfile(t)
	cfg := p.settings
	cfg.MotionGenerationMode = config.LLMMotionModeCreativeV2
	cfg.LocalCapabilityLevel = config.ModelCapabilityIntermediate
	caps := chatCapabilities(cfg, nil)
	terra := cfg.Provider == config.LLMProviderChatGPT
	if terra {
		if !caps.AdvancedMotion || caps.LocalInference {
			t.Fatal("expected Advanced hosted profile")
		}
		caps.AutoTiming = true
	}
	arms := strings.Split(os.Getenv("MAGICHANDY_AUTOPILOT_ARMS"), ",")
	if arms[0] == "" {
		arms = []string{"A", "B"}
	}
	for _, arm := range arms {
		switch arm {
		case "A", "B", "C", "BC":
		case "T", "U":
			if !terra {
				t.Fatal("hosted experiment requires Terra")
			}
		default:
			t.Fatal("unknown experiment arm")
		}
	}
	var rows []releaseRow
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "release", rows)
		writeMatrix(t, d, "release-atlas", map[string]any{"entries": atlas})
	}()
	var seed uint64
	if s := os.Getenv("MAGICHANDY_AUTOPILOT_SEED"); s != "" {
		var err error
		seed, err = strconv.ParseUint(s, 10, 32)
		if err != nil {
			t.Fatal(err)
		}
	}
	writeMatrix(t, d, "profile", map[string]any{"model": cfg.Model, "digest": p.digest, "template": p.template, "seed_offset": seed, "arms": arms})
	scenarios := prepareReleaseCases(t, uint32(seed), &atlas)
	writeMatrix(t, d, "references", scenarios)
	for _, s := range scenarios {
		if !s.Feasible && os.Getenv("MAGICHANDY_AUTOPILOT_CONFIRM") == "1" {
			t.Fatalf("no demonstrated pace reference for %s in confirmation block", s.Device)
		}
	}
	for _, scenario := range scenarios {
		c, fixture := scenario.context, scenario.fixture
		f := c.score(3)
		t.Logf("%s prior %.2f feasible=%t ref %.2f", c.device, fixture.base.Mean, fixture.feasible, fixture.window.Mean)
		for _, request := range releaseRequests {
			for wording, task := range request.wording {
				// Counterbalance prompt cache reuse by interleaving first
				// position across wording pairs, even within a single run.
				for i := range arms {
					arm := arms[(i+wording)%len(arms)]
					id := fmt.Sprintf("%s/%s/%s/%d", arm, c.device, request.intent, wording)
					row := releaseRow{trialRow: trialRow{ID: id, Mode: string(chat.MotionModeCreativeV2), Device: c.device, Before: f, After: f, Request: task}, Intent: request.intent, Wording: wording, Baseline: fixture.base, Reference: fixture.window, Feasible: fixture.feasible, ReferenceFit: fixture.referenceFit, PriorFit: fixture.prior.Summary.Pace.EffectivePercent}
					resp, err := fixture.request(t, p, caps, arm, &row)
					rendered := evaluateRelease(&row, resp, err)
					atlas = append(atlas, rendered)
					rows = append(rows, row)
					t.Logf("%s %d ms, pass=%t gap=%.1f", id, row.MS, row.Pass, row.Gap)
				}
			}
		}
	}
}

// Finalize every context before querying the provider. Both arms get
// the same inputs. A fixed replay keeps unresolved references visible.
// For confirmation use the first feasible reference in each disjoint
// block. Keep every skipped probe and plot, never filter model outputs.
type releaseScenario struct {
	Device     string
	Offset     uint32
	Feasible   bool
	Unresolved []uint32
	context    releaseCase
	fixture    releaseFixture
}

func prepareReleaseCases(t *testing.T, start uint32, atlas *[]motion.Review) []releaseScenario {
	t.Helper()
	confirm := os.Getenv("MAGICHANDY_AUTOPILOT_CONFIRM") == "1"
	var scenarios []releaseScenario
	for _, original := range releaseCases {
		trial := releaseScenario{Device: original.device}
		for step := range uint32(10) {
			trial.Offset = start + step
			c := original
			for i := range c.seeds {
				c.seeds[i] += trial.Offset
			}
			trial.context = c
			trial.fixture = releaseReference(c)
			trial.Feasible = trial.fixture.feasible
			for _, r := range trial.fixture.reviews {
				if confirm {
					r.ID = fmt.Sprintf("seed%d/%s", trial.Offset, r.ID)
					r.Name = r.ID
				}
				*atlas = append(*atlas, r)
			}
			if trial.Feasible {
				break
			}
			trial.Unresolved = append(trial.Unresolved, trial.Offset)
			if !confirm {
				break
			}
		}
		scenarios = append(scenarios, trial)
	}
	return scenarios
}

type releaseFixture struct {
	history      string
	prior        motion.Review
	base, window motion.PaceWindow
	referenceFit float64
	feasible     bool
	choice       int
	reviews      []motion.Review
}

func releaseReference(c releaseCase) releaseFixture {
	history, prior := releaseHistory(c)
	var atlas []motion.Review
	atlas = append(atlas, prior...)
	f := c.score(3)
	r, base := scoreReview(c.device+"/held", f, 17000)
	atlas = append(atlas, r)
	// Establish a feasible rhythm edit before obtaining any answer. Alter
	// internal pace variation only. Other controls and the seed stay fixed.
	var ref motion.Review
	var window motion.PaceWindow
	feasible := false
	choice := 0
	for _, variation := range []int{20, 40, 60, 75, 90, 10, 100} {
		reference := c.score(3)
		reference.Gesture.VariationPercent = variation
		ref, window = scoreReview(fmt.Sprintf("%s/reference/%d", c.device, variation), reference, 0)
		atlas = append(atlas, ref)
		feasible = ref.Error == "" && math.Abs(window.Mean-base.Mean) <= 3 && math.Abs(ref.Summary.Pace.EffectivePercent-r.Summary.Pace.EffectivePercent) <= 3 && developsRhythm(f, reference, base, window)
		if feasible {
			choice = variation
			break
		}
	}
	return releaseFixture{history, r, base, window, ref.Summary.Pace.EffectivePercent, feasible, choice, atlas}
}

func (fixture releaseFixture) request(t *testing.T, p *qualityDefaultProfile, caps chat.Capabilities, arm string, row *releaseRow) (chat.AutopilotResponse, error) {
	history, r, choice := fixture.history, fixture.prior, fixture.choice
	f := row.Before
	task := row.Request
	cfg := p.settings
	terra := cfg.Provider == config.LLMProviderChatGPT
	rec := &trialRec{Provider: p.provider}
	k := modes.DecisionInput{Style: "balanced", SegmentIndex: 6, CurrentSpeed: f.SpeedPercent, CurrentFlow: &f, CurrentPerceptual: &r.Summary, SpeedMinPercent: 10, SpeedMaxPercent: 55, MotionMinSeconds: 10, MotionMaxSeconds: 36, MotionChangeLevel: 8, SessionTracking: true, SessionSeconds: 85, ArcEnabled: true, ConsecutiveHolds: 1}
	z := autopilotPromptContext(k, caps)
	hold := "Keep this exact pattern repeating. No changes from now on."
	s := chat.MotionContext{Running: true, Autopilot: true, SpeedMinPercent: 10, SpeedMaxPercent: 55, SpeedPercent: f.SpeedPercent, MotionMode: chat.MotionModeCreativeV2, Layered: motion.CloneFlowSpec(&f), Outputs: trialOutputs(row.Device), Envelope: motion.CurrentPlanningEnvelope(matrixLimits()), CommandedSummary: &r.Summary, UserRequests: []string{hold, task}, UserRequestSecondsAgo: []int{20, 3}}
	z.LastHumanSecondsAgo = &s.UserRequestSecondsAgo[1]
	service := chat.AutopilotService{Provider: rec, Capabilities: caps, MotionContext: &s, Temperature: autopilotTemperature(chat.AutopilotKindMotion, 8), ReasoningMode: "off", MaxTokens: 512, Model: cfg.Model, PromptBudget: chat.PromptBudgetSettings{ContextSize: 32768}}
	if terra {
		service.MaxTokens = max(cfg.MaxOutputTokens, 1536)
		service.PromptBudget.ContextSize = p.window
		if v := s.Outputs.Vibrator; v != nil {
			v.Independent = true
			v.LevelControl = false
		}
	}
	msg := chat.AutopilotMotionMessage(z)
	if arm == "U" && row.Feasible {
		msg += fmt.Sprintf("\nA fixed speed number alone allows creative timing and shape changes. A free rhythm change should develop grouping or accents, beyond just refreshing the seed. Preserve explicit sweep direction and contrast. ONLY when the person explicitly wants the same felt or average pace, one estimate for the existing seed is variation_percent %d alone giving %.1f%% mean (prior %.1f%%). Restate active sweep to retain it. For all other requests disregard this calibration example and choose a rhythm independently.", choice, row.ReferenceFit, row.PriorFit)
	}
	if arm == "T" && row.Feasible {
		msg += fmt.Sprintf("\nFor a new rhythm at the same felt pace, one fitted option is variation_percent=%d alone (mean %.1f%% versus %.1f%% now). Keep the existing seed, reach, speed and any active sweep, explicitly repeating the sweep if present. This estimate applies only to that edit. Varying the seed alone does not change rhythmic character. Same speed setting means leave the number fixed. An explicit direction or contrast request takes priority.", choice, row.ReferenceFit, r.Summary.Pace.EffectivePercent)
	}
	if strings.Contains(arm, "B") {
		msg += "\nLast four applied stretches, oldest first:" + history
	}
	if strings.Contains(arm, "C") {
		msg += "\nPreserve each axis the human fixed, develop the rest. A different rhythm requires an actual timing edit, not evolve alone. Same speed setting means keep the number. For the same felt pace, keep the number AND the travel per second. Change variation_percent by 20 or more while retaining sweep and reach. Never raise speed to compensate. Honor explicitly requested contrast."
	}
	input := chat.Request{Message: msg, History: chat.PlanningHistory([]llm.Message{{Role: "user", Content: hold}, {Role: "user", Content: task}}, []time.Time{time.Unix(165, 0), time.Unix(182, 0)}, time.Unix(185, 0))}
	start := time.Now()
	resp, err := service.Complete(t.Context(), chat.AutopilotKindMotion, input)
	row.MS = time.Since(start).Milliseconds()
	row.Calls = rec.Calls
	row.NextCheck = resp.NextCheckSeconds
	return resp, err
}

func evaluateRelease(row *releaseRow, resp chat.AutopilotResponse, err error) motion.Review {
	f := row.Before
	base := row.Baseline
	id, task := row.ID, row.Request
	if err != nil {
		row.Error = matrixFailure(err)
	} else if resp.Motion == nil || resp.Motion.Layered == nil {
		row.Hold = true
	} else {
		row.After = *resp.Motion.Layered
	}
	offset := int64(0)
	if row.Hold || err != nil {
		offset = 34000
	}
	rendered, played := scoreReview(id, row.After, offset)
	row.Interval = played
	row.Effective = rendered.Summary.Pace.EffectivePercent
	row.StrokeCV, row.Jerk = rendered.Summary.StrokeLengthCV, rendered.PeakJerk
	row.Limiters = rendered.Summary.Pace.Limiters
	row.Gap = math.Abs(base.Mean - played.Mean)
	row.FitGap = math.Abs(row.PriorFit - row.Effective)
	row.Changed = developsRhythm(f, row.After, base, played)
	g := row.After.Gesture
	row.Direction = tipContrast(g, played)
	row.Pass = err == nil && rendered.Error == "" && !row.Hold && row.Changed
	row.checkIntent()
	rendered.Request = task
	rendered.Outcome = fmt.Sprintf("pass=%v hold=%v gap=%.1f %s", row.Pass, row.Hold, row.Gap, row.Error)
	return rendered
}

func (row *releaseRow) checkIntent() {
	f := row.Before
	switch row.Intent {
	case "setting":
		row.Pass = row.Pass && row.After.SpeedPercent == f.SpeedPercent
	case "pace":
		row.Pass = row.Pass && row.Feasible && row.Gap <= 3 && row.FitGap <= 3 && row.After.SpeedPercent <= f.SpeedPercent
	case "direction":
		row.Pass = row.Pass && row.Direction
	}

}

func tipContrast(g *motion.GestureSpec, played motion.PaceWindow) bool {
	return g != nil && g.FasterDirection == "tip" && g.ContrastPercent > 0 && played.ForwardMS < played.ReturnMS
}

// Freeze feasibility independently of provider selection and output. No
// adaptive choice of seeds based on accepted or rejected model replies.
func TestAutopilotReferenceFeasibility(t *testing.T) {
	var atlas []motion.Review
	t.Setenv("MAGICHANDY_AUTOPILOT_CONFIRM", "0")
	for _, s := range prepareReleaseCases(t, 0, &atlas) {
		if !s.Feasible || s.Offset != 0 {
			t.Errorf("missing original reference for %s", s.Device)
		}
	}
	t.Setenv("MAGICHANDY_AUTOPILOT_CONFIRM", "1")
	for _, s := range prepareReleaseCases(t, 2301, &atlas) {
		if !s.Feasible || int64(s.Offset) != 2301+int64(len(s.Unresolved)) {
			t.Errorf("missing confirmation reference for %s", s.Device)
		}
		if s.Device == "autoblow" && s.Offset != 2306 {
			t.Errorf("expected five unresolved references before first fit, got %d", s.Offset)
		}
	}
	if os.Getenv("MAGICHANDY_AUTOPILOT_DIR") != "" {
		writeMatrix(t, matrixDirectory(t), "seeds-atlas", map[string]any{"entries": atlas})
	}
}

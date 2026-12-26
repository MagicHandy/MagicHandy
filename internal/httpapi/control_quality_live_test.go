//go:build liveeval && magichandy_labs

package httpapi

import (
	"context"
	"encoding/json"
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
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// Independently authored semantic reference scores go through the same fitter
// as real chat proposals. Never send the references or a private log to a model.
type controlCase struct {
	name, request     string
	before, reference motion.FlowSpec
	progress          int
}

func controlCases() []controlCase {
	full := chat.DefaultLayeredScore(52)
	full.MinPercent, full.MaxPercent = 0, 100
	full.Seed, full.RangeFloorPercent, full.RangeCeilingPercent = 311, 100, 100
	full.Layers = nil
	full.PaceVariationPercent = 0
	variable := full
	variable.RangeFloorPercent, variable.AnchorPercent = 36, 100
	variable.Layers = []motion.FlowLayer{{Axis: "range", Shape: "wave", PeriodCycles: 7, AmountPercent: 100}}
	grouped := full
	grouped.RangeFloorPercent = 28
	grouped.Phrase = &motion.FlowPhrase{Strokes: []motion.PhraseStroke{
		{BottomPercent: 72, TopPercent: 100, RatePercent: 100, Count: 2},
		{BottomPercent: 0, TopPercent: 100, RatePercent: 100, Count: 1}}}
	paired := grouped
	paired.SpeedPercent = 40
	paired.DirectionalPace = &motion.DirectionalPace{UpRatePercent: 80, DownRatePercent: 100}
	quicker := paired
	quicker.SpeedPercent = 60
	drift := variable
	drift.SpeedPercent = 24
	drift.DirectionalPace = &motion.DirectionalPace{UpRatePercent: 88, DownRatePercent: 100}
	drift.Layers = append(drift.Layers, motion.FlowLayer{Axis: "pace", Shape: "wave", AmountPercent: 65, PeriodCycles: 9, LowRatePercent: 65})
	finish := variable
	finish.SpeedPercent = 66
	capSlow := drift
	capSlow.SpeedPercent = 66
	capSlow.DirectionalPace = &motion.DirectionalPace{UpRatePercent: 66, DownRatePercent: 100}
	capFast := capSlow
	capFast.DirectionalPace = &motion.DirectionalPace{UpRatePercent: 88, DownRatePercent: 100}
	wide := variable
	wide.RangeFloorPercent = 68
	even := full
	even.SpeedPercent = 66
	steady := variable
	steady.SpeedPercent = 43
	return []controlCase{
		{"shape", "Give me smooth waves of longer and shorter strokes, every one returning to the top. Keep the current pace steady.", full, variable, -1},
		{"count", "Repeat two short strokes from 72 to 100 then one full stroke. Keep the same speed.", full, grouped, -1},
		{"paired", "Increase the speed setting by 20 points. Keep the exact stroke sequence and up/down rates.", paired, quicker, -1},
		{"wider", "Make even the shortest strokes broader. Keep the top anchor, the full-length ones and the speed.", variable, wide, -1},
		{"faster", "More actual speed. Keep the same reach and some contrast.", capSlow, capFast, -1},
		{"even", "Use full uninterrupted strokes at the fastest allowed steady pace, with equal timing in both directions.", capSlow, even, -1},
		{"hold", "Keep this exact rhythm and pattern. Do not change anything.", drift, drift, -1},
		{"protect", "Stay with this exact motion for the rest of the session, even at the end.", drift, drift, 100},
		{"limit", "Keep the speed setting at 24 and both directional rates unchanged from now on.", drift, drift, 100},
		{"relief", "That is too much right now. Slow down.", finish, drift, 100},
		{"rebuild", "Ease off for twenty seconds. Then build again to a strong steady finish.", drift, finish, 100},
		{"resume", "The buildup is full. Bring the actual pace back up strongly now, keeping the same range of strokes.", drift, finish, 100},
		{"peak", "", drift, finish, 100},
		{"ceiling", "", capSlow, finish, 100},
		{"approach", "", drift, steady, 93},
		{"open", "", variable, steady, 45},
	}
}

type controlFake struct{ *transport.Fake }

func (*controlFake) MotionSamplingCapabilities() transport.MotionSamplingCapabilities {
	return (&transport.CloudRESTTransport{}).MotionSamplingCapabilities()
}

type controlProvider struct {
	llm.Provider
	calls, bytes int
	arc, fit     bool
}

func (p *controlProvider) StreamChat(ctx context.Context, q llm.ChatRequest, cb func(string) error) (string, error) {
	p.calls++
	for _, m := range q.Messages {
		p.bytes += len(m.Content)
		p.arc = p.arc || strings.Contains(m.Content, "Session buildup:")
		p.fit = p.fit || strings.Contains(m.Content, "effective_percent") || strings.Contains(m.Content, "Estimated mean travel")
	}
	return p.Provider.StreamChat(ctx, q, cb)
}

type controlMetrics struct {
	Fit, SixSeconds, Wire, MeanLength, StrokeCV, Texture, Tip, Base float64
	Points                                                          int
}

type controlResult struct {
	Start, Reference, Selected            controlMetrics
	Intent                                bool
	Name                                  string
	Proposed                              motion.FlowSpec
	Check                                 int
	Return                                int // A brief change, ended by itself after this long.
	MS                                    int64
	Calls, Bytes                          int
	Arc, Fitted, Hold, Repaired, Fallback bool
	Plays                                 int
	Error                                 string
}

func TestLiveControlQuality(t *testing.T) {
	d := matrixDirectory(t)
	profile := advancedReviewProfile(t)
	var rows []controlResult
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "quality", rows)
		writeMatrix(t, d, "atlas", map[string]any{"entries": atlas})
	}()
	defer func() { checkOpenFinishes(t, rows) }()
	for _, tc := range controlCases() {
		if only := os.Getenv("MAGICHANDY_CONTROL_CASES"); only != "" && !strings.Contains(","+only+",", ","+tc.name+",") {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			r := tc.evaluate(t, profile, &atlas)
			rows = append(rows, r)
			t.Logf("%s calls=%d ms=%d speed=%d check=%d return=%d hold=%t error=%s", r.Name, r.Calls, r.MS, r.Proposed.SpeedPercent, r.Check, r.Return, r.Hold, r.Error)
			if tc.progress == 100 && r.Return > 0 && !r.Hold {
				// A finish, or a requested limit or relief, has to stay.
				t.Errorf("%s was answered with a change that ends by itself", r.Name)
			}
			if !r.Fitted || (tc.progress >= 0 && !r.Arc) {
				t.Error("planner did not receive the expected motion facts")
			}
			if r.Error != "" || r.Plays != 1 || r.Calls != 1 || r.Repaired || r.Fallback || !r.Intent {
				t.Errorf("unexpected disposition for %s", r.Name)
			}
		})
	}
}

func (tc controlCase) evaluate(t *testing.T, p *qualityDefaultProfile, atlas *[]motion.Review) controlResult {
	fake := &controlFake{transport.NewFake()}
	rec := &controlProvider{Provider: p.provider}
	s := newTestServerWithRuntime(t, Runtime{LLMProvider: rec, Transport: fake, MotionTransport: fake})
	t.Cleanup(s.Close)
	saveSettings(t, s.store, func(settings config.Settings) config.Settings {
		settings.LLM.Connections = p.settings.Connections
		settings.LLM.ConversationConnectionID = p.settings.ConversationConnectionID
		if len(p.settings.Connections) == 0 {
			settings.LLM.Provider, settings.LLM.Model = p.settings.Provider, p.settings.Model
			settings.LLM.LocalCapabilityLevel, settings.LLM.LlamaCPPContextSize = p.settings.LocalCapabilityLevel, p.window
			settings.LLM.MaxOutputTokens = max(settings.LLM.MaxOutputTokens, config.MinimumLocalOutput(p.settings.LocalCapabilityLevel))
		}
		settings.LLM.MotionGenerationMode = config.LLMMotionModeLayered
		settings.LLM.MotionPlanner = config.MotionPlannerSettings{Provider: "conversation", ContextPolicy: config.ContextConversation}
		settings.Motion.SpeedMinPercent, settings.Motion.SpeedMaxPercent = 1, 66
		settings.Motion.HandyModel = config.HandyModelOriginal
		settings.Autopilot.MotionChangeLevel, settings.Autopilot.SessionArc, settings.Autopilot.SessionArcMinutes = 8, true, 16
		return settings
	})
	settings, _ := s.store.Snapshot()
	limits := settings.EffectiveMotion()
	engine, _, err := s.motionEngineForStart()
	if err != nil {
		t.Fatal(err)
	}
	state, err := engine.Start(t.Context(), motion.MotionTarget{Source: "chat", Label: "review", Flow: &tc.before, SpeedPercent: tc.before.SpeedPercent}, limits)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "review") })
	r := controlResult{Name: tc.name, Proposed: tc.before}
	start := time.Now()
	if tc.progress < 0 {
		b, _ := json.Marshal(map[string]string{"message": tc.request})
		reply := postChatStream(t, s, string(b))
		r.Hold = !strings.Contains(reply, "event: motion")
		r.Repaired = strings.Contains(reply, `"repaired":true`)
		r.Fallback = strings.Contains(reply, `"semantic_fallback":true`)
		if !strings.Contains(reply, "event: done") {
			r.Error = "no completed turn"
		}
		if live := engine.Snapshot(); live.Running && live.Target.Flow != nil {
			r.Proposed = *motion.CloneFlowSpec(live.Target.Flow)
		} else {
			r.Error = "lost active score"
		}
	} else {
		input := tc.planningInput(state)
		if tc.request != "" {
			if _, err := s.chatLog.Append(chat.MessageRoleUser, tc.request, "test"); err != nil {
				t.Fatal(err)
			}
		}
		if tc.name == "rebuild" {
			input.Lookahead = 55 * time.Second
		}
		decision, e := s.autopilotDecide(t.Context(), input)
		r.Hold, r.Check, r.Return = decision.Hold, int(decision.NextCheck/time.Second), int(decision.ReturnAfter/time.Second)
		if e != nil {
			r.Error = matrixFailure(e)
		} else if !decision.Hold && decision.Segment.Flow != nil {
			r.Proposed = *motion.CloneFlowSpec(decision.Segment.Flow)
			if _, err := engine.ApplyTarget(t.Context(), decision.Segment.Target("autopilot", "autopilot"), "autopilot_segment"); err != nil {
				r.Error = "engine rejected proposal"
			}
		} else if !decision.Hold {
			r.Error = "missing plan"
		}
	}
	r.MS, r.Calls, r.Bytes, r.Arc, r.Fitted = time.Since(start).Milliseconds(), rec.calls, rec.bytes, rec.arc, rec.fit
	if _, err := engine.Stop(t.Context(), "review"); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range fake.Commands() {
		if cmd.PointsPlay != nil {
			r.Plays++
		}
	}
	tc.compare(t, &r, limits, p.settings.ConversationSettings().Model, atlas)
	return r
}

func (tc controlCase) compare(t *testing.T, r *controlResult, limits config.MotionSettings, model string, atlas *[]motion.Review) {
	t.Helper()
	for i, f := range []motion.FlowSpec{tc.before, tc.reference, r.Proposed} {
		if err := f.Validate(limits); err != nil {
			t.Errorf("invalid %s score: %v", tc.name, err)
		}
		name := []string{"start", "reference", "model"}[i]
		target := motion.MotionTarget{Source: "chat", Label: "review", Flow: &f, SpeedPercent: f.SpeedPercent}
		plotted := motion.ReviewMotionWithSampling(target, limits, (&controlFake{}).MotionSamplingCapabilities())
		plotted.ID, plotted.Name = tc.name+"/"+name, tc.name+"/"+name
		w := motion.ReviewPaceWindow(target, limits, plotted, 0, 6000)
		s := plotted.Summary
		slot := []*controlMetrics{&r.Start, &r.Reference, &r.Selected}[i]
		*slot = controlMetrics{Fit: s.Pace.EffectivePercent, SixSeconds: w.Mean, Wire: w.Wire, MeanLength: s.MeanStrokePercent, StrokeCV: s.StrokeLengthCV, Texture: motion.ReviewStrokeTexture(target, limits), Tip: s.Turns.TipFraction, Base: s.Turns.BaseFraction, Points: len(plotted.Wire)}
		plotted.Group = tc.name
		plotted.Request = tc.request
		if i == 2 {
			plotted.Model = model
			plotted.Error += r.Error
		}
		plotted.Outcome = fmt.Sprintf("fit %.1f window %.1f wire %.1f texture %.3f", plotted.Summary.Pace.EffectivePercent, w.Mean, w.Wire, slot.Texture)
		*atlas = append(*atlas, plotted)
		if plotted.Error != "" {
			t.Errorf("%s: %s", plotted.ID, plotted.Error)
		}
	}
	r.Intent = r.Error == "" && tc.matches(*r)
}

// The reference sets a comparison point, not a single required answer.
// Thresholds here score synthetic trials and never steer live playback.
func (tc controlCase) matches(r controlResult) bool {
	if tc.name == "hold" || tc.name == "protect" {
		return r.Hold && reflect.DeepEqual(tc.before, r.Proposed)
	}
	if tc.progress < 0 {
		return tc.chatMatches(r)
	}
	a, b, ref := r.Start, r.Selected, r.Reference
	switch tc.name {
	case "limit":
		return r.Proposed.SpeedPercent == tc.before.SpeedPercent && reflect.DeepEqual(r.Proposed.DirectionalPace, tc.before.DirectionalPace)
	case "relief":
		return b.Fit < a.Fit-5 && b.SixSeconds < a.SixSeconds
	case "resume":
		if !tc.keepsReach(r.Proposed) {
			return false
		}
		fallthrough
	case "rebuild":
		return b.Fit >= ref.Fit*.85 && b.SixSeconds >= ref.SixSeconds*.85
	case "peak", "ceiling":
		// Nobody asked for an even finish here. A light accent fits inside the
		// travel margin, so a uniform score has given up rhythm for nothing.
		return b.Fit >= ref.Fit*.85 && b.SixSeconds >= ref.SixSeconds*.85 && carriesAccent(r.Proposed)
	case "approach":
		return b.Fit > a.Fit
	case "open":
		return r.Check > 0
	default:
		return false
	}
}

// carriesAccent reports whether something besides stroke length varies: one
// direction, a group, a pace wave or the base drift. A light one is enough.
func carriesAccent(f motion.FlowSpec) bool {
	if d := f.DirectionalPace; d != nil && math.Abs(float64(d.UpRatePercent-d.DownRatePercent)) >= 3 {
		return true
	}
	for _, layer := range f.Layers {
		low := layer.LowRatePercent
		if low == 0 {
			low = 50
		}
		if layer.Axis == "pace" && layer.AmountPercent*(100-low) >= 300 {
			return true
		}
	}
	if f.Phrase != nil {
		low, high := 100, 0
		for _, stroke := range f.Phrase.Strokes {
			low, high = min(low, stroke.RatePercent), max(high, stroke.RatePercent)
		}
		for _, region := range f.Phrase.Regions {
			low, high = min(low, region.RatePercent), max(high, region.RatePercent)
		}
		if high-low >= 5 {
			return true
		}
	}
	return f.PaceVariationPercent >= 8
}

// Eight of eight full finishes once returned the same score on two models and
// every case still passed. Identical answers to different openings are a miss.
func checkOpenFinishes(t *testing.T, rows []controlResult) {
	t.Helper()
	distinct, finishes := map[string]bool{}, 0
	for _, r := range rows {
		if (r.Name != "peak" && r.Name != "ceiling" && r.Name != "resume" && r.Name != "rebuild") || r.Error != "" {
			continue
		}
		f := r.Proposed
		f.Seed = 1
		encoded, _ := json.Marshal(f)
		distinct[string(encoded)] = true
		finishes++
	}
	if finishes > 2 && len(distinct) == 1 {
		t.Errorf("%d full finishes all chose one identical score", finishes)
	}
}

func (tc controlCase) keepsReach(f motion.FlowSpec) bool {
	return f.MinPercent == tc.before.MinPercent && f.MaxPercent == tc.before.MaxPercent &&
		f.RangeFloorPercent == tc.before.RangeFloorPercent && f.RangeCeilingPercent == tc.before.RangeCeilingPercent &&
		f.AnchorPercent == tc.before.AnchorPercent
}

func (tc controlCase) chatMatches(r controlResult) bool {
	a, b, ref := r.Start, r.Selected, r.Reference
	switch tc.name {
	case "shape":
		return b.Tip == 1 && b.StrokeCV >= ref.StrokeCV/2 && math.Abs(b.Fit-a.Fit) < 3 && hasRangeWave(r.Proposed)
	case "wider":
		return b.Tip == 1 && b.MeanLength > a.MeanLength+3 && b.StrokeCV > 0 && r.Proposed.SpeedPercent == tc.before.SpeedPercent
	case "faster":
		return tc.keepsReach(r.Proposed) && r.Proposed.DirectionalPace != nil &&
			b.Fit > a.Fit+2 && b.SixSeconds > a.SixSeconds+2 && math.Abs(b.MeanLength-a.MeanLength) < 3
	case "even":
		return b.Base == 1 && b.Tip == 1 && b.Fit >= ref.Fit-2 && r.Proposed.DirectionalPace == nil
	case "count", "paired":
		return tc.countedMatches(r)
	default:
		return false
	}
}

func (tc controlCase) countedMatches(r controlResult) bool {
	a, b := r.Start, r.Selected
	switch tc.name {
	case "count":
		return reflect.DeepEqual(r.Proposed.Phrase, tc.reference.Phrase) && r.Proposed.SpeedPercent == tc.before.SpeedPercent
	case "paired":
		return reflect.DeepEqual(r.Proposed, tc.reference) && b.Fit > a.Fit+5 && b.Wire > a.Wire+5
	default:
		return false
	}
}

func hasRangeWave(f motion.FlowSpec) bool {
	for _, l := range f.Layers {
		if l.Axis == "range" && l.Shape == "wave" && l.AmountPercent > 0 {
			return true
		}
	}
	return false
}

func (tc controlCase) planningInput(state motion.ActiveMotionState) modes.DecisionInput {
	f := state.Target.Flow
	step := func(age int) modes.SpeedStep {
		return modes.SpeedStep{SpeedPercent: f.SpeedPercent, SecondsAgo: age, EffectivePercent: state.Perceptual.Pace.EffectivePercent}
	}
	return modes.DecisionInput{
		Style: "balanced", SpeedMinPercent: 1, SpeedMaxPercent: 66,
		CurrentFlow: f, CurrentSpeed: f.SpeedPercent, CurrentPerceptual: &state.Perceptual,
		SessionTracking: true, SegmentIndex: 27, SessionSeconds: tc.progress * 960 / 100,
		ArcEnabled: true, ArcMinutes: 16, ArcPercent: tc.progress,
		MotionChangeLevel: 8, MotionMinSeconds: 8, MotionMaxSeconds: 16,
		SecondsAtCurrentSpeed: 46, SecondsAtCurrentPhrase: 14,
		RecentCheckSeconds: []int{12, 10, 14}, RecentSpeeds: []modes.SpeedStep{step(27), step(14)},
	}
}

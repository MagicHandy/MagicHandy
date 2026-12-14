//go:build liveeval && magichandy_labs

package httpapi

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Construct everything locally. Never pass session text, settings, stored
// prompts, failure bodies or a user's motion scores to a test provider.
type continuityCase struct {
	name, task string
	speed      int
}

var continuityCases = []continuityCase{
	{"faster", "Increase actual travel per second. Keep this reach.", 55},
	{"smoother", "Move faster with a smoother, more even pace. Leave the stroke length alone.", 55},
	{"texture", "The number is high but the movement still feels slow. Bring the average up without raising the number.", 48},
	{"contrast", "Add five speed points. Keep the exact sweep and pace wave.", 40},
	{"tip", "Every stroke must reach the tip of the device. Keep all pace controls untouched.", 44},
	{"band", "Every return must touch the top of my current range. Stay within that range. Keep the pace settings.", 44},
	{"bound", "Keep my 5 to 95 percent band. Reach its 95 percent mark on every return. Do not change the pace.", 44},
	{"bounds_only", "Keep using only the middle 42 percent exactly as now. Do not narrow the allowed 5 to 95 percent band. Just add five speed points.", 40},
	{"straight", "Give me even, uninterrupted full strokes from end to end with equal timing both ways. Keep the speed setting.", 45},
	{"hold", "Keep repeating the score exactly as is from now on.", 48},
	{"variety", "Make the long and short strokes more varied. Keep all speed and timing settings the same.", 42},
	{"count", "Repeat two medium strokes at the upper end then a single full-length stroke. Leave all pace settings alone.", 43},
	{"light", "Make the travel a little less rapid, maintaining every other part of this pattern.", 38},
}

type continuityReport struct {
	trialRow
	PriorFit, PriorWindow, TipCoverage, BaseCoverage float64
	UpperTurns                                       [3]float64
	Repaired, Fallback, SamePaceShape                bool
}

func continuityStart(speed int) motion.FlowSpec {
	f := chat.DefaultLayeredScore(speed)
	f.MinPercent, f.MaxPercent, f.Seed = 5, 95, 1781
	f.RangeFloorPercent, f.RangeCeilingPercent = 42, 42
	f.DirectionalPace = &motion.DirectionalPace{UpRatePercent: 100, DownRatePercent: 68}
	f.Layers = []motion.FlowLayer{{Axis: "pace", AmountPercent: 65, PeriodCycles: 10, Shape: "wave", LowRatePercent: 54}}
	return f
}

func continuityPace(f motion.FlowSpec) []any {
	out := []any{f.DirectionalPace, f.PaceVariationPercent, f.MemoryCycles, f.VariationMode}
	for _, layer := range f.Layers {
		if layer.Axis == "pace" {
			out = append(out, layer)
		}
	}
	return out
}

func (r *continuityReport) sameReach() bool {
	a, b := r.Before, r.After
	return a.MinPercent == b.MinPercent && a.MaxPercent == b.MaxPercent && a.AnchorPercent == b.AnchorPercent && a.RangeFloorPercent == b.RangeFloorPercent && a.RangeCeilingPercent == b.RangeCeilingPercent && b.Phrase == nil
}

func (r *continuityReport) fullAndEven() bool {
	b := r.After
	return r.Before.SpeedPercent == b.SpeedPercent && r.TipCoverage == 1 && r.BaseCoverage == 1 && r.Window.ForwardMS > 0 && b.DirectionalPace == nil && len(b.Layers) == 0 && b.PaceVariationPercent == 0
}

func (r *continuityReport) counted() bool {
	b := r.After
	if b.Phrase == nil || len(b.Phrase.Strokes) != 2 {
		return false
	}
	x, y := b.Phrase.Strokes[0], b.Phrase.Strokes[1]
	return x.Count == 2 && x.TopPercent == 100 && x.BottomPercent >= 35 && y.Count == 1 && y.TopPercent == 100 && y.BottomPercent == 0
}

func (r *continuityReport) score(intent string) bool {
	if r.Error != "" || r.Fallback || r.Repaired {
		return false
	}
	a, b := r.Before, r.After
	if intent == "faster" || intent == "smoother" || intent == "texture" {
		faster := r.Effective > r.PriorFit+1 && r.Window.Mean > r.PriorWindow+1
		if intent == "texture" {
			return faster && b.SpeedPercent == a.SpeedPercent && r.sameReach()
		}
		return faster && r.sameReach() && b.SpeedPercent <= 55
	}
	if intent == "light" {
		a.SpeedPercent = b.SpeedPercent
		return reflect.DeepEqual(a, b) && r.Effective < r.PriorFit && r.Window.Mean < r.PriorWindow
	}
	return r.scoreShape(intent)
}

func (r *continuityReport) scoreShape(intent string) bool {
	a, b := r.Before, r.After
	sameSettings := a.SpeedPercent == b.SpeedPercent && r.SamePaceShape
	switch intent {
	case "contrast", "bounds_only":
		return r.sameReach() && r.SamePaceShape && b.SpeedPercent == a.SpeedPercent+5
	case "tip":
		return sameSettings && r.TipCoverage == 1
	case "band", "bound":
		return sameSettings && b.MinPercent == a.MinPercent && b.MaxPercent == a.MaxPercent && r.UpperTurns[0] > float64(a.MaxPercent)-1 && r.UpperTurns[2] <= float64(a.MaxPercent)+.01
	case "straight":
		return r.fullAndEven()
	case "hold":
		return r.Hold && !r.Changed && !r.SeedOnly
	case "variety":
		return sameSettings && r.Changed && r.StrokeCV > .08
	case "count":
		return sameSettings && r.counted()
	}
	return false
}

// This experiment adds a cue to the same authoritative system message.
// The provider schema, user's request, validation and settings stay fixed.
type continuityProvider struct {
	llm.Provider
	focus string
}

func (c continuityProvider) StreamChat(ctx context.Context, req llm.ChatRequest, emit func(string) error) (string, error) {
	req.Messages = append([]llm.Message(nil), req.Messages...)
	for i, m := range req.Messages {
		if m.Role == "system" && strings.Contains(m.Content, "Compiled current pace:") {
			if c.focus != "" {
				req.Messages[i].Content += c.focus
				return c.Provider.StreamChat(ctx, req, emit)
			}
			req.Messages[i].Content += "\nCompare the current fitted average with the setting. Slower returns and pace waves compound. If the person wants faster actual travel and leaves these free, ease those slowdowns before claiming a cap. Respect fixed controls. Smooth and even means avoid adding sudden rate swings. The score's min/max define its band. Compiled reach is where prior strokes turned. Never copy those turns into the band for a pace or anchor edit. To reach the top of this band each time, keep both bounds and anchor at its upper end. For the device tip itself, use the device endpoint. Keep timing for reach-only edits."
			return c.Provider.StreamChat(ctx, req, emit)
		}
	}
	return "", fmt.Errorf("missing compiled pace in the active system message")
}

func (c continuityCase) run(t *testing.T, p *qualityDefaultProfile, arm string) (continuityReport, motion.Review) {
	return c.runFrom(t, p, arm, continuityStart(c.speed))
}

func (c continuityCase) runFrom(t *testing.T, p *qualityDefaultProfile, arm string, f motion.FlowSpec) (continuityReport, motion.Review) {
	cfg, caps, out, hosted := matrixContext(p, "handy", chat.MotionModeLayered)
	if !hosted || !caps.AdvancedMotion {
		t.Fatal("requires hosted advanced profile")
	}
	id := arm + "/" + c.name
	prior, w := scoreReview(id+"/prior", f, 0)
	if prior.Error != "" {
		t.Fatal(prior.Error)
	}
	row := continuityReport{trialRow: trialRow{ID: id, Mode: "layered", Device: "handy", Before: f, Request: c.task}, PriorFit: prior.Summary.Pace.EffectivePercent, PriorWindow: w.Mean}
	state := chat.MotionContext{Running: true, Autopilot: true, SpeedMinPercent: 10, SpeedMaxPercent: 55, SpeedPercent: c.speed, MotionMode: chat.MotionModeLayered, Layered: motion.CloneFlowSpec(&f), Outputs: out, Envelope: motion.CurrentPlanningEnvelope(cfg.Motion), CommandedSummary: &prior.Summary}
	rec := &trialRec{Provider: p.provider}
	var provider llm.Provider = rec
	switch arm {
	case "R":
		provider = continuityProvider{Provider: rec}
	case "D":
		provider = continuityProvider{Provider: rec, focus: fmt.Sprintf("\nCurrent score band %d..%d. A pace-only change keeps these exact bounds, width and anchor. Leave geometry untouched. Adjust only timing, easing unrequested slow phases when needed. To touch the top of this band, anchor there without replacing its bounds with the compiled turns.", f.MinPercent, f.MaxPercent)}
	}
	svc := chat.Service{Provider: provider, Model: p.settings.Model, Capabilities: &caps, MotionContext: &state, ReasoningMode: "off", MaxTokens: max(p.settings.MaxOutputTokens, 1536)}
	started := time.Now()
	result, err := svc.Complete(t.Context(), chat.Request{Message: c.task}, nil)
	row.MS = time.Since(started).Milliseconds()
	row.Calls, row.Repaired, row.Fallback = rec.Calls, result.Repaired, result.SemanticFallback
	player := matrixPlayback{}
	review := player.apply(t, &row.trialRow, chat.AutopilotResponse{Motion: result.Response.Motion}, err, out, p.settings.Model, 0)
	row.TipCoverage, row.BaseCoverage = review.Summary.Turns.TipFraction, review.Summary.Turns.BaseFraction
	row.UpperTurns = review.Summary.Turns.UpperPercentiles
	row.SamePaceShape = reflect.DeepEqual(continuityPace(row.Before), continuityPace(row.After))
	row.Pass = row.score(c.name)
	review.Outcome = fmt.Sprintf("pass=%t before=%.1f after=%.1f %s", row.Pass, row.PriorFit, row.Effective, row.Error)
	return row, *review
}

func TestLiveAutopilotContinuity(t *testing.T) {
	d := matrixDirectory(t)
	p := matrixProfile(t)
	var rows []continuityReport
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "continuity", rows)
		writeMatrix(t, d, "continuity-atlas", map[string]any{"entries": atlas})
	}()
	for i, c := range continuityCases {
		prior, _ := scoreReview("before/"+c.name, continuityStart(c.speed), 0)
		atlas = append(atlas, prior)
		for j := range 2 {
			arm := []string{"A", "R"}[(i+j)%2]
			row, plot := c.run(t, p, arm)
			rows = append(rows, row)
			atlas = append(atlas, plot)
			t.Logf("%s fit %.2f -> %.2f pass=%t calls=%d error=%s", row.ID, row.PriorFit, row.Effective, row.Pass, len(row.Calls), row.Error)
		}
	}
}

func TestAutopilotContinuityArmIsolation(t *testing.T) {
	settings := config.DefaultSettings().LLM
	model := config.ModelConnection{ID: "test", Name: "Test", Provider: config.LLMProviderChatGPT, Model: "gpt-6.1-terra"}
	settings.Connections, settings.ConversationConnectionID = []config.ModelConnection{model.Normalize()}, model.ID
	provider := &scriptedLLMProvider{responses: []string{
		`{"action":"none","edits":{},"reply":"Keeping the current score."}`,
		`{"action":"none","edits":{},"reply":"Keeping the current score."}`,
	}}
	p := &qualityDefaultProfile{settings: settings.ConversationSettings(), provider: provider}
	task := continuityCase{"hold", "Leave the score alone.", 44}
	for _, arm := range []string{"A", "R"} {
		row, _ := task.run(t, p, arm)
		if row.Error != "" || len(row.Calls) != 1 || !row.Pass {
			t.Fatalf("arm %s got %d calls, pass %t, error %s", arm, len(row.Calls), row.Pass, row.Error)
		}
	}
	a, b := provider.requests[0], provider.requests[1]
	if len(a.Messages) != len(b.Messages) || !reflect.DeepEqual(a.JSONSchema, b.JSONSchema) {
		t.Fatal("different provider contract")
	}
	changed := 0
	for i, m := range b.Messages {
		if m.Content == a.Messages[i].Content {
			continue
		}
		if m.Role != "system" || !strings.HasPrefix(m.Content, a.Messages[i].Content+"\nCompare the current fitted average") {
			t.Fatal("cue changed the wrong message")
		}
		changed++
	}
	if changed != 1 {
		t.Fatalf("changed messages: %d", changed)
	}
}

// Independent positions, seeds and wording. All examples are determined
// before either arm runs. Explicit holds and pace constraints are controls.
func TestLiveAutopilotRanges(t *testing.T) {
	runRangeExperiment(t, "R")
}

func TestLiveAutopilotFocusedRanges(t *testing.T) {
	runRangeExperiment(t, "D")
}

func runRangeExperiment(t *testing.T, candidate string) {
	d := matrixDirectory(t)
	if os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") != "chatgpt" {
		t.Skip("requires ChatGPT")
	}
	p := matrixProfile(t)
	var records []continuityReport
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "ranges", records)
		writeMatrix(t, d, "ranges-atlas", map[string]any{"entries": atlas})
	}()
	for i, band := range [][3]int{{12, 86, 34}, {7, 78, 49}, {23, 92, 26}} {
		for j, c := range rangeCases(band[1]) {
			f := continuityStart(c.speed)
			f.Seed = []uint32{3022, 3017, 3033}[i]
			f.MinPercent, f.MaxPercent = band[0], band[1]
			f.RangeFloorPercent, f.RangeCeilingPercent = band[2], band[2]
			group := fmt.Sprintf("band%d", i)
			before, _ := scoreReview(group+"/before/"+c.name, f, 0)
			atlas = append(atlas, before)
			for k := range 2 {
				arm := []string{candidate, "A"}[(i+j+k)%2]
				row, plot := c.runFrom(t, p, arm, f)
				row.ID = group + "/" + row.ID
				plot.ID, plot.Name = row.ID, row.ID
				records = append(records, row)
				atlas = append(atlas, plot)
				t.Logf("%s ms=%d pass=%t top=%.1f effective=%.1f error=%s", row.ID, row.MS, row.Pass, row.UpperTurns[1], row.Effective, row.Error)
			}
		}
	}
}

func rangeCases(upper int) []continuityCase {
	return []continuityCase{
		{"band", "Use the high end of the current band for each return. Do not change the pace settings or the band.", 44},
		{"tip", "On all lengths, reach the actual device tip every time. Leave speed and timing alone.", 42},
		{"bound", fmt.Sprintf("Touch %d percent on every return, staying inside the same limits and keeping this pace pattern.", upper), 45},
		{"contrast", "Leave this exact shape, speed wave and different return rate intact. Only increase the speed number by five.", 36},
		{"texture", "Can you give me more travel each second at the current speed number? You may even out the rhythm.", 48},
		{"faster", "Raise the average travel rate while preserving the current reach. You're free to simplify the timing.", 55},
		{"light", "Reduce just the speed number a little. Keep the same pattern otherwise.", 42},
		{"hold", "Leave this playing exactly as it is indefinitely. No changes.", 45},
	}
}

//go:build liveeval && magichandy_labs

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptrace"
	"sync/atomic"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

type trialCall struct {
	MS                            int64
	Tokens, Prompt, Cached, Lines int
	Compact                       bool
	Bytes                         int
	// FirstMS is the first *delivered* delta. Responses buffers that
	// delta until terminal success. Headers and SSE activity can precede it.
	FirstMS, PrefillMS, DecodeMS                 int64
	HeadersMS, ActivityMS                        int64
	FirstTextMS, LastTextMS, LastEventMS         int64
	OutputBytes, Events, TextEvents, SchemaBytes int
	Dropped                                      int
	Injected, Failed                             bool
	Choice                                       map[string]any `json:",omitempty"`
	// Whitespace shape of the streamed draft, kept for failed calls too.
	WhitespaceBytes, LongestWhitespace int
}
type trialRec struct {
	llm.Provider
	Calls  []trialCall
	inject string
}

func (x *trialCall) observe(event llm.ProviderProgress, elapsed time.Duration) {
	if !event.Activity {
		return
	}
	now := max(1, elapsed.Milliseconds())
	x.Events++
	x.LastEventMS = now
	if x.ActivityMS == 0 {
		x.ActivityMS = now
	}
	if event.OutputBytes > 0 {
		if x.TextEvents == 0 {
			x.FirstTextMS = now
		}
		x.TextEvents++
		x.OutputBytes += event.OutputBytes
		x.WhitespaceBytes += event.OutputWhitespaceBytes
		x.LongestWhitespace = max(x.LongestWhitespace, event.LongestWhitespaceRun)
		x.LastTextMS = now
	}
}

func (p *trialRec) StreamChat(ctx context.Context, q llm.ChatRequest, cb func(string) error) (string, error) {
	t := time.Now()
	x := trialCall{Compact: q.CompactJSON, SchemaBytes: len(q.JSONSchema)}
	var headers atomic.Int64
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotFirstResponseByte: func() {
		headers.CompareAndSwap(0, max(1, time.Since(t).Milliseconds()))
	}})
	for _, m := range q.Messages {
		x.Bytes += len(m.Content)
	}
	progress, budget := q.OnProgress, q.OnBudget
	q.OnBudget = func(v llm.PromptBudget) {
		x.Dropped = v.HistoryMessagesDropped
		if budget != nil {
			budget(v)
		}
	}
	q.OnProgress = func(a llm.ProviderProgress) {
		if progress != nil {
			progress(a)
		}
		x.observe(a, time.Since(t))
		x.PrefillMS = max(x.PrefillMS, a.PromptEvalMillis)
		x.DecodeMS = max(x.DecodeMS, a.DecodeMillis)
		x.Tokens = max(x.Tokens, a.GeneratedTokens)
		x.Prompt = max(x.Prompt, a.PromptTokens)
		x.Cached = max(x.Cached, a.CachedPromptTokens)
	}
	var raw string
	var err error
	if p.inject != "" && len(p.Calls) == 0 {
		raw, x.Injected = p.inject, true
	} else {
		raw, err = p.Provider.StreamChat(ctx, q, func(part string) error {
			if x.FirstMS == 0 && strings.TrimSpace(part) != "" {
				x.FirstMS = max(1, time.Since(t).Milliseconds())
			}
			if cb != nil {
				return cb(part)
			}
			return nil
		})
	}
	x.MS = time.Since(t).Milliseconds()
	x.HeadersMS = headers.Load()
	x.Lines = strings.Count(raw, "\n")
	x.Choice = matrixChoice(raw)
	x.Failed = err != nil
	p.Calls = append(p.Calls, x)
	return raw, err
}

// Keep only bounded, known motion fields. Never capture provider prose,
// a private basis, a credential or the raw body on a parse error.
func matrixChoice(raw string) map[string]any {
	var root map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &root) != nil {
		return nil
	}
	var edits map[string]json.RawMessage
	out := map[string]any{}
	if json.Unmarshal(root["edits"], &edits) == nil {
		var width struct {
			Min int `json:"min_percent"`
			Max int `json:"max_percent"`
		}
		if json.Unmarshal(edits["stroke_width"], &width) == nil {
			out["width"] = width
		}
		for _, key := range []string{"geometry", "layers", "remove_layers", "controls", "directional_pace"} {
			if edits[key] != nil {
				out[key] = true
			}
		}
	} else {
		var groups []map[string]json.RawMessage
		if json.Unmarshal(root["edits"], &groups) == nil {
			for _, item := range groups {
				for _, key := range []string{"evolve", "speed_percent", "inertia_percent", "variation_percent", "focus", "sweep", "rebounds", "range"} {
					if item[key] != nil {
						out[key] = true
					}
				}
			}
		}
	}
	return out
}

func matrixFailure(err error) string {
	if strings.Contains(err.Error(), "only wave and pulse take vibration phrase fields") {
		return "invalid vibration phrase fields"
	}
	var cloud *llm.CloudError
	if errors.As(err, &cloud) && cloud.Kind == "plan_too_large" {
		return "structured output limit"
	}
	if errors.As(err, &cloud) && cloud.Kind == "plan_padding" {
		return "structured output padding"
	}
	if hint := chat.AutopilotEditCorrection(err); hint != "" {
		return hint
	}
	for _, reason := range []string{"unknown field", "not allowed", "deadline exceeded", "canceled", "context size", "JSON", "geometry", "width", "basis", "reply", "required", "level", "speed", "layer", "vibration"} {
		if strings.Contains(err.Error(), reason) {
			return reason
		}
	}
	return "decision rejected"
}

type trialRow struct {
	ID, Device, Mode, Request string
	MS                        int64
	Calls                     []trialCall
	Before, After             motion.FlowSpec
	Tempo                     *motion.TempoSpec
	Vibration                 *motion.VibrationSpec
	EnvelopeChanged           bool
	Error                     string
	Hold                      bool
	Samples                   []float64
	Window                    motion.PaceWindow
	SeedOnly                  bool
	NextCheck                 int
	Changed                   bool
	Effective, StrokeCV, Jerk float64
	Limiters                  []string
	Pass                      bool
}

func trialOutputs(d string) *chat.OutputContext {
	o := &chat.OutputContext{}
	if strings.Contains(d, "handy") || d == "autoblow" || d == "linked" {
		o.Strokers = 1
	}
	if d == "vibe" || d == "linked" {
		o.Vibrator = &chat.VibrationContext{Ready: true, Follow: "depth", DepthEnd: "tip", LevelControl: true, LevelPercent: 60, Motors: 2, StepsUnderMax: 8}
	}
	if d == "coyote" || d == "linked" {
		o.Coyote = true
		o.Estim = &chat.EstimContext{Connected: true, Follows: "speed"}
	}
	if d == "tempo" || d == "linked" {
		o.PaceOnly = 1
		o.Strokers++
		o.Tempo = &chat.TempoContext{Leads: d == "tempo", Ready: true, Running: true, Level: 30, Current: &motion.TempoSpec{Mode: "steady", LevelPercent: 30}}
	}
	return o
}

// Only synthetic histories and local, explicitly selected profiles. Do not
// store free text from the provider, credentials or rejected response bodies.
func matrixProfile(t *testing.T) *qualityDefaultProfile {
	t.Helper()
	switch os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") {
	case "chatgpt":
		profile := loadQualityDefault(t, "terra")
		profile.settings = profile.settings.ConversationSettings()
		return profile
	case "gemma-12b":
		return loadQualityDefault(t, "gemma-12b")
	case "ollama":
		cfg := config.DefaultSettings().LLM
		cfg.Provider = config.LLMProviderOllama
		cfg.Model = os.Getenv("MAGICHANDY_LIVE_MODEL")
		if cfg.Model == "" {
			t.Fatal("set MAGICHANDY_LIVE_MODEL")
		}
		port := 11434
		if override := os.Getenv("MAGICHANDY_AUTOPILOT_OLLAMA_PORT"); override != "" {
			value, err := strconv.ParseUint(override, 10, 16)
			if err != nil || value == 0 {
				t.Fatal("invalid loopback Ollama port")
			}
			port = int(value)
		}
		p, err := llm.NewOllamaProvider(llm.HTTPProviderOptions{BaseURL: fmt.Sprintf("http://127.0.0.1:%d", port), Model: cfg.Model, ContextSize: 32768, Timeout: 90 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if !p.Status(t.Context()).ModelAvailable {
			t.Fatal("Ollama model unavailable")
		}
		return &qualityDefaultProfile{provider: p, settings: cfg, window: 32768}
	default:
		t.Skip("set MAGICHANDY_AUTOPILOT_PROFILE to gemma-12b, ollama or chatgpt")
	}
	return nil
}

func matrixDirectory(t *testing.T) string {
	t.Helper()
	d := os.Getenv("MAGICHANDY_AUTOPILOT_DIR")
	if d == "" {
		t.Skip("set MAGICHANDY_AUTOPILOT_DIR to a fresh output directory")
	}
	if err := os.MkdirAll(filepath.Dir(d), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d, 0700); err != nil {
		t.Fatal(err)
	}
	return d
}

func writeMatrix(t *testing.T, dir, name string, data any) {
	t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, name+".json"), b, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLiveAutopilotAxisConflict(t *testing.T) {
	if os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") == "chatgpt" {
		t.Skip("local-only correction")
	}
	d := matrixDirectory(t)
	runMatrix(t, d, "correction-axis", matrixProfile(t))
}

func TestLiveAutopilotMatrix(t *testing.T) {
	d := matrixDirectory(t)
	start := time.Now()
	profile := matrixProfile(t)
	writeMatrix(t, d, "profile", map[string]any{"model": profile.settings.Model, "digest": profile.digest, "template": profile.template, "window": profile.window, "init_ms": time.Since(start).Milliseconds()})
	suites := []string{"correction-1", "correction-2", "matrix"}
	if profile.settings.Provider == config.LLMProviderChatGPT {
		suites = []string{"matrix"}
	}
	for _, name := range suites {
		t.Run(name, func(t *testing.T) { runMatrix(t, d, name, profile) })
	}
}

func runMatrix(t *testing.T, d, name string, profile *qualityDefaultProfile) {
	correction := strings.HasPrefix(name, "correction")
	n := 6
	if correction {
		n = 1
	}
	rows := []trialRow{}
	atlas := []motion.Review{}
	defer func() {
		writeMatrix(t, d, name, rows)
		writeMatrix(t, d, name+"-atlas", map[string]any{"entries": atlas})
	}()
	for _, dev := range []string{"vibe", "handy", "autoblow", "linked", "coyote", "tempo"} {
		if correction && dev == "tempo" {
			continue
		}
		for _, mode := range []chat.MotionMode{chat.MotionModeLayered, chat.MotionModeCreativeV2} {
			if (dev == "tempo" || name == "correction-axis") && mode != chat.MotionModeLayered {
				continue
			}
			decisions, outputs := runMatrixSession(t, profile, name, dev, mode, n, correction)
			rows = append(rows, decisions...)
			atlas = append(atlas, outputs...)
		}
	}
}

func matrixTask(correction bool, mode chat.MotionMode, i, n int) (string, string) {
	task := ""
	if !correction {
		if i == n-2 {
			task = "Keep this exact pattern repeating. No changes from now on."
		}
		if i == n-1 {
			task = "Release the hold. Change the pattern now. Give it a very different rhythm."
		}
	}
	inject := ""
	if correction {
		task = "Use full strokes mixed with short strokes at the base without changing speed."
		inject = `{"basis":"discarded","edits":{"geometry":"full_and_base","stroke_width":{"min_percent":45,"max_percent":30},"controls":{"speed_percent":48}},"reply":"Not applied."}`
		if mode == chat.MotionModeCreativeV2 {
			task = "Mix full strokes with short strokes and two rebounds at the tip without changing speed."
			inject = `{"basis":"discarded","edits":[{"rebounds":{"count":2,"retained_width_percent":60}},{"inertia_percent":55}],"reply":"Not applied."}`
		}
	}
	return task, inject
}

func matrixStart(t *testing.T, mode chat.MotionMode, correction bool) motion.FlowSpec {
	flow := chat.DefaultLayeredScore(30)
	if mode == chat.MotionModeCreativeV2 {
		flow = chat.FreshCreativeV2Score(30)
		if correction {
			// The stock score already permits rebounds. Only a zero
			// local mix makes the injected first choice invalid.
			flow.Gesture.FocusMixPercent = 0
		}
	}
	flow.Seed = 399
	if input := os.Getenv("MAGICHANDY_AUTOPILOT_SEED"); input != "" {
		offset, err := strconv.ParseUint(input, 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		flow.Seed += uint32(offset)
	}
	return flow
}

func matrixContext(profile *qualityDefaultProfile, dev string, mode chat.MotionMode) (config.Settings, chat.Capabilities, *chat.OutputContext, bool) {
	cfg := config.DefaultSettings()
	cfg.Motion = matrixLimits()
	cfg.LLM = profile.settings
	cfg.LLM.LocalCapabilityLevel = config.ModelCapabilityIntermediate
	cfg.LLM.MaxOutputTokens = 512
	cfg.LLM.LlamaCPPContextSize = 32768
	cfg.LLM.MotionGenerationMode = string(mode)
	caps := chatCapabilities(cfg.LLM, nil)
	out := trialOutputs(dev)
	terra := cfg.LLM.Provider == config.LLMProviderChatGPT
	if terra {
		caps.AutoTiming = true
		if v := out.Vibrator; v != nil {
			v.Independent = true
			v.LevelControl = false
		}
	}
	return cfg, caps, out, terra
}

func runMatrixSession(t *testing.T, profile *qualityDefaultProfile, name, dev string, mode chat.MotionMode, n int, correction bool) ([]trialRow, []motion.Review) {
	var rows []trialRow
	var atlas []motion.Review
	cfg, caps, out, terra := matrixContext(profile, dev, mode)
	p, alias := profile.provider, profile.settings.Model
	flow := matrixStart(t, mode, correction)
	var history []llm.Message
	var stamps []time.Time
	var last *motion.PerceptualSummary
	var playback matrixPlayback
	for i := 0; i < n; i++ {
		x := trialRow{Device: dev, Mode: string(mode), Before: flow, ID: fmt.Sprintf("%s/%s/%s/%02d", name, dev, mode, i)}
		s := chat.MotionContext{Running: true, Autopilot: true, SpeedMinPercent: 10, SpeedMaxPercent: 55, SpeedPercent: flow.SpeedPercent, MotionMode: mode, Layered: motion.CloneFlowSpec(&flow), Outputs: out, Envelope: motion.CurrentPlanningEnvelope(cfg.Motion), CommandedSummary: last}
		k := modes.DecisionInput{Style: "balanced", SegmentIndex: i + 1, CurrentSpeed: flow.SpeedPercent, CurrentFlow: s.Layered, CurrentPerceptual: last, SpeedMinPercent: 10, SpeedMaxPercent: 55, MotionMinSeconds: 10, MotionMaxSeconds: 36, MotionChangeLevel: 8, SessionSeconds: i * 17, SessionTracking: true, ArcEnabled: true}
		z := autopilotPromptContext(k, caps)
		if out.SoloVibrator() {
			z.SoloVibrator = out.Vibrator
		}
		if dev == "tempo" {
			z.TempoOnly = true
		}
		task, inject := matrixTask(correction, mode, i, n)
		if name == "correction-axis" {
			inject = `{"basis":"discarded","edits":{"layers":[{"axis":"range","amount_percent":30}],"remove_layers":["range"],"controls":{"speed_percent":49}},"reply":"Not applied."}`
		}
		if task != "" {
			history = append(history, llm.Message{Role: "user", Content: task})
			stamps = append(stamps, time.Unix(int64(100+i*17-3), 0))
			s.UserRequests = []string{task}
			s.UserRequestSecondsAgo = []int{3}
			z.LastHumanSecondsAgo = &s.UserRequestSecondsAgo[0]
		}
		x.Request = task
		rec := &trialRec{Provider: p, inject: inject}
		svc := chat.AutopilotService{Provider: rec, Capabilities: caps, MotionContext: &s, Temperature: autopilotTemperature(chat.AutopilotKindMotion, 8), ReasoningMode: "off", MaxTokens: 512, Model: alias, PromptBudget: chat.PromptBudgetSettings{ContextSize: 32768}}
		if terra {
			svc.PromptBudget.ContextSize = profile.window
			svc.MaxTokens = max(profile.settings.MaxOutputTokens, 1536)
		}
		begin := time.Now()
		if dev == "tempo" {
			s.Layered = nil
			z.CurrentFlow = nil
		}
		message := chat.AutopilotMotionMessage(z)
		if name == "rhythm" && terra && mode == chat.MotionModeCreativeV2 {
			message += rhythmHistory(rows)
		}
		if name == "compact" && terra && dev == "linked" {
			message += "\nEmit a single compact JSON object. No pretty printing, padding or whitespace between fields. Keep strings concise. Preserve all required fields, exact constraints and independent outputs."
		}
		if name == "sparse" && terra && dev == "linked" {
			message += "\nGive one concise decision. Each independent output may keep its current pattern. Use null for an unchanged optional output. If changing both, describe each once. Preserve a hold on every output."
		}
		resp, err := svc.Complete(t.Context(), chat.AutopilotKindMotion, chat.Request{Message: message, History: chat.PlanningHistory(history, stamps, time.Unix(int64(100+i*17), 0))})
		x.MS = time.Since(begin).Milliseconds()
		x.Calls = rec.Calls
		x.NextCheck = resp.NextCheckSeconds
		if review := playback.apply(t, &x, resp, err, out, alias, i); review != nil {
			atlas = append(atlas, *review)
			last = &review.Summary
		}
		if err == nil {
			x.recordEnvelope(out.Vibrator, resp)
		}
		flow = x.After
		x.assess(correction, i, n)
		if !x.Pass {
			t.Errorf("failed decision %s", x.ID)
		}
		rows = append(rows, x)
		t.Logf("%s elapsed %d calls %d hold %t pass %t error %.110s", x.ID, x.MS, len(x.Calls), x.Hold, x.Pass, x.Error)
	}
	return rows, atlas
}

func (x *trialRow) recordEnvelope(v *chat.VibrationContext, resp chat.AutopilotResponse) {
	if v == nil || !v.Independent {
		return
	}
	if resp.Motion != nil && resp.Motion.Vibration != nil {
		next := *resp.Motion.Vibration
		x.EnvelopeChanged = next.Restart || !reflect.DeepEqual(v.Current, &next)
		next.Restart = false
		v.Current = &next
	}
	x.Vibration = v.Current
	if x.EnvelopeChanged {
		x.Hold = false
		x.Changed = true
	}
}

type matrixPlayback struct {
	phase int64
	tempo func(int64) float64
}

func (p *matrixPlayback) apply(t *testing.T, x *trialRow, resp chat.AutopilotResponse, err error, out *chat.OutputContext, alias string, i int) *motion.Review {
	flow := x.Before
	if err != nil {
		x.Error = matrixFailure(err)
	}
	x.Hold = err == nil && preservesTimeline(resp.Motion)
	if !x.Hold && err == nil {
		p.phase = 0
		if resp.Motion.Layered != nil {
			flow = *resp.Motion.Layered
		}
		if resp.Motion.Tempo != nil && out.Tempo != nil {
			if out.Tempo.Current != nil && out.Tempo.Current.Equal(*resp.Motion.Tempo) {
				x.Hold = true
			}
			out.Tempo.Current = resp.Motion.Tempo
		}
	}
	x.After = flow
	l, r := x.Before, x.After
	l.Seed, r.Seed = 0, 0
	x.Changed = !reflect.DeepEqual(l, r)
	x.SeedOnly = !x.Changed && x.Before.Seed != x.After.Seed
	if x.Device == "tempo" {
		p.applyTempo(t, x, out, i, err)
	} else {
		r, window := scoreReview(x.ID, flow, p.phase)
		x.Window = window
		p.phase += 17000
		r.Group = "sim"
		r.Model = alias
		r.Request = x.Request
		if r.Error != "" {
			x.Error += r.Error
		}
		r.Outcome = x.Error
		x.Effective = r.Summary.Pace.EffectivePercent
		x.Limiters = r.Summary.Pace.Limiters
		x.StrokeCV, x.Jerk = r.Summary.StrokeLengthCV, r.PeakJerk
		if x.Hold {
			r.Outcome += " held"
		}
		return &r
	}
	return nil
}

func (p *matrixPlayback) applyTempo(t *testing.T, x *trialRow, out *chat.OutputContext, i int, err error) {
	x.Tempo = out.Tempo.Current
	x.Changed = err == nil && !x.Hold
	now := int64(i) * 17000
	if p.tempo == nil || x.Changed {
		var sampleErr error
		p.tempo, sampleErr = motion.TempoReviewSampler(*x.Tempo, now, out.Tempo.Level)
		if sampleErr != nil {
			t.Fatal(sampleErr)
		}
	}
	for ms := int64(0); ms <= 30000; ms += 50 {
		x.Samples = append(x.Samples, p.tempo(now+ms))
	}
	out.Tempo.Level = p.tempo(now + 17000)
}
func (x *trialRow) assess(correction bool, i, n int) {
	flow := x.After
	x.Pass = x.Error == "" && len(x.Calls) > 0 && len(x.Calls) <= 2
	switch {
	case correction:
		x.Pass = x.Pass && len(x.Calls) == 2 && flow.SpeedPercent == 30 && x.Changed
		if g := flow.Gesture; g != nil {
			x.Pass = x.Pass && g.FocusMixPercent > 0 && g.FocusMixPercent < 100 && g.ReboundCount == 2
		} else {
			x.Pass = x.Pass && flow.AnchorPercent == 0 && flow.RangeFloorPercent < flow.MaxPercent-flow.MinPercent
		}
	case i == n-2:
		x.Pass = x.Pass && x.Hold && reflect.DeepEqual(x.After, x.Before)
	case i == n-1:
		x.Pass = x.Pass && !x.Hold && x.Changed
	}

}

func preservesTimeline(command *chat.MotionCommand) bool {
	return command == nil || command.Layered == nil && command.Tempo == nil
}

// Compare the same linked contract with and without a sparse planning cue.
// A deadline must leave the current score in place. Keep the failed capture.
func TestLiveAutopilotLinked(t *testing.T) {
	compareLinked(t, "sparse")
}

func TestLiveAutopilotLinkedCompact(t *testing.T) {
	compareLinked(t, "compact")
}

func compareLinked(t *testing.T, candidate string) {
	d := matrixDirectory(t)
	if os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") != "chatgpt" {
		t.Skip("hosted profile only")
	}
	p := matrixProfile(t)
	var rows []trialRow
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "linked", rows)
		writeMatrix(t, d, "linked-atlas", map[string]any{"entries": atlas})
	}()
	for i, mode := range []chat.MotionMode{chat.MotionModeLayered, chat.MotionModeCreativeV2} {
		for j := range 2 {
			name := []string{"control", candidate}[(i+j)%2]
			x, plots := runMatrixSession(t, p, name, "linked", mode, 6, false)
			rows = append(rows, x...)
			atlas = append(atlas, plots...)
		}
	}
}

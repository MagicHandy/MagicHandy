package chat

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

const rejectedWidths = `{"basis":"discarded","edits":{"geometry":"full_and_base","stroke_width":{"min_percent":45,"max_percent":30},"controls":{"speed_percent":48}},"reply":"Not applied."}`
const correctedWidths = `{"basis":"preserve speed","edits":{"geometry":"full_and_base"},"reply":"Mixed reach."}`
const rejectedRebounds = `{"basis":"discarded","edits":[{"rebounds":{"count":2,"retained_width_percent":60}},{"inertia_percent":55}],"reply":"Not applied."}`
const correctedRebounds = `{"basis":"enable local strokes","edits":[{"focus":{"mix_percent":75,"position_percent":80,"roam_percent":10,"width_percent":40}},{"rebounds":{"count":2,"retained_width_percent":60}}],"reply":"Mixed reach."}`

func compactPlanningFixture(mode MotionMode, p llm.Provider) AutopilotService {
	score := DefaultLayeredScore(30)
	if mode == MotionModeCreativeV2 {
		score = FreshCreativeV2Score(30)
		score.Gesture.FocusMixPercent = 0
	}
	return AutopilotService{Provider: p, Model: "managed", MaxTokens: 512, ReasoningMode: "off", Temperature: .81,
		PromptBudget: PromptBudgetSettings{ContextSize: 32768},
		Capabilities: Capabilities{Motion: true, LocalInference: true, ManagedGemma12B: true, IntermediateMotion: true, MotionMode: mode},
		MotionContext: &MotionContext{Running: true, Autopilot: true, MotionMode: mode, SpeedPercent: 30, SpeedMinPercent: 10, SpeedMaxPercent: 55, Layered: &score,
			UserRequests: []string{"Keep speed at 30."}, UserRequestSecondsAgo: []int{5},
			Outputs: &OutputContext{Vibrator: &VibrationContext{Ready: true, Follow: "depth", LevelControl: true, LevelPercent: 70, Motors: 2}}}}
}

func TestAutopilotCorrectsCoupledMotionOnce(t *testing.T) {
	for _, tc := range []struct {
		name                string
		mode                MotionMode
		bad, good, expected string
	}{
		{"inverted", MotionModeLayered, rejectedWidths, correctedWidths, "stroke_width requires both"},
		{"geometry", MotionModeLayered, `{"edits":{"geometry":"full_and_base","stroke_width":{"min_percent":100,"max_percent":100}},"reply":"No."}`, correctedWidths, "conflict"},
		{"envelope", MotionModeLayered, `{"edits":{"geometry":"wander","stroke_width":{"min_percent":10,"max_percent":95}},"reply":"No."}`, correctedWidths, "outer width"},
		{"floor", MotionModeLayered, `{"edits":{"stroke_width":{"min_percent":100,"max_percent":100}},"reply":"No."}`, correctedWidths, "range_floor_percent"},
		{"overlap", MotionModeLayered, `{"basis":"discarded","edits":{"layers":[{"axis":"pace","amount_percent":30}],"remove_layers":["pace"],"controls":{"speed_percent":55}},"reply":"No."}`, correctedWidths, "Choose each layer axis once"},
		{"rebounds", MotionModeCreativeV2, rejectedRebounds, correctedRebounds, "positive rebounds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &scriptedProvider{responses: []string{tc.bad, tc.good}}
			s := compactPlanningFixture(tc.mode, p)
			before := motion.CloneFlowSpec(s.MotionContext.Layered)
			res, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Plan now.", HistoryMessagesDropped: 7})
			if err != nil || !res.Repaired || len(p.requests) != 2 || res.Motion == nil || res.Motion.Layered == nil {
				t.Fatalf("calls %d result %+v err %v", len(p.requests), res, err)
			}
			checkAutonomousCorrection(t, p.requests[0], p.requests[1], tc.expected)
			checkWidthGuidance(t, tc.name, p.requests[1])
			next := res.Motion.Layered
			if !reflect.DeepEqual(before, s.MotionContext.Layered) || next.SpeedPercent != 30 || res.Motion.VibrationLevel != nil {
				t.Fatal("partial edits, vibration level or input mutation")
			}
			if tc.mode == MotionModeCreativeV2 {
				if next.Gesture.ReboundCount != 2 || next.Gesture.FocusMixPercent != 75 || next.Gesture.InertiaPercent == 55 {
					t.Fatalf("incorrect merged gesture %+v", next.Gesture)
				}
			} else if next.AnchorPercent != 0 || next.RangeFloorPercent != 20 || (next.RangeCeilingPercent != 0 && next.RangeCeilingPercent != next.MaxPercent-next.MinPercent) {
				t.Fatal("incorrect full/local geometry")
			}
		})
	}
}

func checkWidthGuidance(t *testing.T, scenario string, retry llm.ChatRequest) {
	t.Helper()
	var want string
	switch scenario {
	case "inverted", "floor", "envelope":
		want = "Omit stroke_width entirely"
		if !strings.Contains(retry.Messages[len(retry.Messages)-1].Content, "Do not use remove_layers") {
			t.Fatal("width retry can still suggest deleting the geometry layer")
		}
	case "overlap":
		want = "Choose each layer axis once"
	case "geometry":
		want = "Do not use remove_layers"
	case "rebounds":
		want = "shorter local width"
	default:
		t.Fatalf("unknown scenario %s", scenario)
	}
	if !strings.Contains(retry.Messages[len(retry.Messages)-1].Content, want) {
		t.Fatalf("missing correction guidance %q", want)
	}
}

func checkAutonomousCorrection(t *testing.T, first, retry llm.ChatRequest, expected string) {
	t.Helper()
	if !first.CompactJSON || !retry.CompactJSON || !reflect.DeepEqual(first.JSONSchema, retry.JSONSchema) || retry.Temperature != 0 || retry.ReasoningBudgetTokens != 0 || retry.HistoryMessagesDropped != 7 {
		t.Fatal("repair lost schema, history, or compact sampling")
	}
	last := len(first.Messages) - 1
	if len(retry.Messages) != last+1 || !reflect.DeepEqual(first.Messages[:last], retry.Messages[:last]) {
		t.Fatal("unexpected role or prefix change")
	}
	tail := retry.Messages[last].Content
	if !strings.HasPrefix(tail, first.Messages[last].Content) || strings.Contains(tail, "discarded") || !strings.Contains(tail, expected) || strings.Contains(first.Messages[last].Content, "validator_error") {
		t.Errorf("incorrect correction feedback: %s", tail)
	}
}

func TestAutopilotRejectedReplacementCannotChangeMotion(t *testing.T) {
	for _, tc := range []struct {
		name    string
		initial string
		kind    AutopilotKind
		calls   int
		setup   func(*AutopilotService)
	}{
		{"second failure", rejectedWidths, AutopilotKindMotion, 2, nil},
		{"extra planning disabled", strings.Replace(rejectedWidths, `"basis":"discarded",`, "", 1), AutopilotKindMotion, 2, func(s *AutopilotService) { s.DisableIntermediatePlanning = true }},
		{"speech", rejectedWidths, AutopilotKindSpeech, 1, nil},
		{"cosmetic retry", rejectedWidths, AutopilotKindMotion, 1, func(s *AutopilotService) { s.SingleAttempt = true }},
		{"initial admission", rejectedWidths, AutopilotKindMotion, 1, func(s *AutopilotService) { s.MotionContext.Running = false }},
		{"paused", rejectedWidths, AutopilotKindMotion, 1, func(s *AutopilotService) { s.MotionContext.Paused = true }},
		{"standing hold", rejectedWidths, AutopilotKindMotion, 1, func(s *AutopilotService) { s.MotionContext.StandingHold = true }},
		{"unavailable", rejectedWidths, AutopilotKindMotion, 1, func(s *AutopilotService) { s.MotionContext.Outputs.Vibrator.Ready = false }},
		{"hosted", rejectedWidths, AutopilotKindMotion, 1, func(s *AutopilotService) {
			s.Capabilities.PreserveConversationText = true
			s.Capabilities.LocalInference = false
		}},
		{"unknown", `{"unknown":true}`, AutopilotKindMotion, 1, nil},
		{"unauthorized action", strings.Replace(rejectedWidths, "{", `{"action":"stop",`, 1), AutopilotKindMotion, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &scriptedProvider{responses: []string{tc.initial, rejectedWidths, correctedWidths}}
			s := compactPlanningFixture(MotionModeLayered, p)
			if tc.setup != nil {
				tc.setup(&s)
			}
			res, err := s.Complete(t.Context(), tc.kind, Request{Message: "Plan now."})
			if err == nil || res.Motion != nil || len(p.requests) != tc.calls {
				t.Fatalf("result=%+v err=%v calls=%d", res, err, len(p.requests))
			}
		})
	}
}

func TestAutopilotCorrectionKeepsAdmittedHistory(t *testing.T) {
	input := llm.ChatRequest{Messages: []llm.Message{{Role: "system", Content: "Contract"}, {Role: "user", Content: strings.Repeat("constraint ", 100)}, {Role: "user", Content: "Reconsider now."}}, MaxTokens: 512, HistoryMessagesDropped: 4}
	_, b, _ := llm.BudgetChatRequest(input, 32768)
	if _, err := boundedMotionCorrection(input, errStrokeWidthOrder, b.InputBytes+512+2048+10); err == nil {
		t.Fatal("repair displaced admitted history")
	}
	if _, err := boundedMotionCorrection(input, errStrokeWidthOrder, 512); err == nil {
		t.Fatal("unadmittable request was sent")
	}
	if input.Messages[2].Content != "Reconsider now." {
		t.Fatal("input modified")
	}
}

func TestTempoAutopilotSkipsIneligibleCorrection(t *testing.T) {
	const invalid = `{"tempo":null,"next":"unknown"}`
	for _, tc := range []struct {
		name, raw string
		err       error
	}{
		{"prose", "Cannot assist.", nil},
		{"truncated", invalid, llm.ErrOutputTruncated},
		{"provider", invalid, errors.New("unavailable")},
		{"malformed", "{", nil},
		{"oversize", invalid + strings.Repeat(" ", 64<<10), nil},
		{"already retried", invalid, nil},
		{"paused", invalid, nil},
		{"standing hold", invalid, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &scriptedProvider{responses: []string{tc.raw}, responseErrors: []error{tc.err}}
			s := compactPlanningFixture(MotionModeLayered, p)
			s.MotionContext = tempoTurnContext(true, false)
			s.MotionContext.Paused = tc.name == "paused"
			s.MotionContext.StandingHold = tc.name == "standing hold"
			s.SingleAttempt = tc.name == "already retried"
			got, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Plan now."})
			if err == nil || got.Motion != nil || len(p.requests) != 1 {
				t.Fatalf("result=%+v err=%v calls=%d", got, err, len(p.requests))
			}
		})
	}
}

// A hosted tempo reply that fails to parse is a cloud outcome that holds
// motion, whatever its shape, as it was before local corrections existed.
func TestHostedTempoAutopilotFailureStaysACloudOutcome(t *testing.T) {
	const invalid = `{"tempo":null,"next":"unknown"}`
	for _, tc := range []struct {
		name, raw string
		err       error
	}{
		{"invalid", invalid, nil},
		{"truncated", invalid, llm.ErrOutputTruncated},
		{"prose", "Cannot assist.", nil},
		{"malformed", "{", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &scriptedProvider{responses: []string{tc.raw}, responseErrors: []error{tc.err}}
			s := compactPlanningFixture(MotionModeLayered, p)
			s.MotionContext = tempoTurnContext(true, false)
			s.Capabilities.PreserveConversationText = true
			got, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Plan now."})
			var outcome *llm.CloudError
			if !errors.As(err, &outcome) || outcome.Kind != "incomplete" || got.Motion != nil || len(p.requests) != 1 {
				t.Fatalf("result=%+v err=%v calls=%d", got, err, len(p.requests))
			}
		})
	}
}

type cancelPlanningProvider struct {
	scriptedProvider
	cancel context.CancelFunc
	at     int
}

func (p *cancelPlanningProvider) StreamChat(ctx context.Context, q llm.ChatRequest, emit func(string) error) (string, error) {
	raw, err := p.scriptedProvider.StreamChat(ctx, q, emit)
	if len(p.requests) == p.at {
		p.cancel()
	}
	return raw, err
}

func TestAutopilotCancellationBeforeAndDuringCorrection(t *testing.T) {
	for _, tempo := range []bool{false, true} {
		for _, at := range []int{1, 2} {
			ctx, cancel := context.WithCancel(t.Context())
			p := &cancelPlanningProvider{cancel: cancel, at: at}
			p.responses = []string{rejectedWidths, correctedWidths}
			s := compactPlanningFixture(MotionModeLayered, p)
			if tempo {
				s.MotionContext = tempoTurnContext(true, false)
				p.responses = []string{`{"next":"unknown"}`, `{"intent":"hold","tempo":null,"air_steps":null,"next":"normal"}`}
			}
			res, err := s.Complete(ctx, AutopilotKindMotion, Request{Message: "Plan now."})
			cancel()
			if !errors.Is(err, context.Canceled) || res.Motion != nil || len(p.requests) != at {
				t.Fatalf("tempo=%v call %d err=%v result=%+v calls=%d", tempo, at, err, res, len(p.requests))
			}
		}
	}
}

func TestAutopilotRestatedAccentsSurviveOtherEdits(t *testing.T) {
	const keep = `{"basis":"keep the accents","edits":[{"sweep":{"faster_direction":"tip","contrast_percent":70}},{"rebounds":{"count":2,"retained_width_percent":75}},{"inertia_percent":70},{"variation_percent":30}],"reply":"Changed rhythm."}`
	const omit = `{"basis":"let accents fade","edits":[{"variation_percent":30}],"reply":"Changed rhythm."}`
	for _, tc := range []struct {
		name   string
		drafts []string
		keep   bool
	}{
		{"explicit", []string{keep}, true}, {"omitted", []string{omit}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &scriptedProvider{responses: tc.drafts}
			s := compactPlanningFixture(MotionModeCreativeV2, p)
			g := s.MotionContext.Layered.Gesture
			g.FasterDirection, g.ContrastPercent, g.InertiaPercent = "tip", 70, 70
			g.FocusWidthPercent, g.ReboundCount, g.ReboundDecayPercent = 45, 2, 75
			g.FocusMixPercent = 60
			before := *g
			res, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Keep the selected accents while varying rhythm."})
			if err != nil || res.Motion == nil || res.Motion.Layered == nil {
				t.Fatalf("missing authorized edit: %v", err)
			}
			next := res.Motion.Layered.Gesture
			if *g != before || next.VariationPercent != 30 {
				t.Fatal("lost edit or mutated active score")
			}
			if tc.keep {
				before.VariationPercent = 30
				if *next != before {
					t.Fatalf("restated accent faded: %+v", next)
				}
			} else if next.ContrastPercent >= 70 || next.InertiaPercent >= 70 {
				t.Fatal("omitted accent never faded")
			}
		})
	}
}

func TestAutopilotCorrectsInvisibleReboundWithoutChangingReach(t *testing.T) {
	const bad = `{"basis":"requested","edits":[{"rebounds":{"count":2,"retained_width_percent":40}},{"speed_percent":55}],"reply":"Discard me."}`
	const good = `{"basis":"same reach","edits":[{"rebounds":{"count":2,"retained_width_percent":80}}],"reply":"Two returns."}`
	for _, second := range []string{bad, good} {
		p := &scriptedProvider{responses: []string{bad, second}}
		s := compactPlanningFixture(MotionModeCreativeV2, p)
		s.MotionContext.Layered.Seed = 2315174745
		s.MotionContext.Layered.Gesture.FocusMixPercent = 40
		before := motion.CloneFlowSpec(s.MotionContext.Layered)
		response, err := s.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Give me two rebounds, same reach and speed."})
		if !reflect.DeepEqual(before, s.MotionContext.Layered) || len(p.requests) != 2 {
			t.Fatalf("mutated score or retried %d times", len(p.requests))
		}
		if second == bad {
			if err == nil || response.Motion != nil {
				t.Fatal("accepted ineffective replacement")
			}
			continue
		}
		if err != nil || !response.Repaired || response.Motion == nil || response.Motion.Layered == nil {
			t.Fatalf("missing correction: %v", err)
		}
		next := response.Motion.Layered
		if next.SpeedPercent != 30 || next.Gesture.FocusWidthPercent != 25 || !next.ReboundsAffectTravel() {
			t.Fatalf("incorrect replacement %+v", next)
		}
	}
}

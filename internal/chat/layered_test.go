package chat

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Focused parser tests use the same capability resolution as a live request.
func (s Service) parseLayeredResponse(raw string, current motion.FlowSpec, state MotionContext, limits config.MotionSettings, autoTiming bool) (AssistantResponse, error) {
	caps := s.capabilities()
	if !s.TrustedMotionInput {
		caps = caps.forInteractiveDialect(s.Prompt.ID, &state)
	}
	return s.parseLayeredProposal(caps, raw, current, state, limits, autoTiming)
}

func TestLayeredPartialEditsPreserveOtherAxesAndEvolveGeometry(t *testing.T) {
	limits := config.DefaultSettings().Motion
	before := DefaultLayeredScore(25)
	original := motion.CloneFlowSpec(&before)
	_, after, changed, err := ParseLayeredReply(`{"edits":{"layers":[{"axis":"pace","period_cycles":19}],"evolve":true},"reply":"Longer pace trend."}`, before, limits)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 2 || after.Seed == before.Seed || after.Layers[1].PeriodCycles != 19 {
		t.Fatalf("incomplete change: %+v %v", after, changed)
	}
	expected := motion.CloneFlowSpec(&before)
	expected.Seed = after.Seed
	expected.Layers[1].PeriodCycles = 19
	if !reflect.DeepEqual(after, *expected) || !reflect.DeepEqual(before, *original) {
		t.Fatal("partial edit changed unsupplied fields or aliased original")
	}
	_, relative, _, err := ParseLayeredReply(`{"edits":{"layers":[{"axis":"pace","period_change_cycles":4}]},"reply":"Longer trend."}`, before, limits)
	if err != nil || relative.Layers[1].PeriodCycles != before.Layers[1].PeriodCycles+4 {
		t.Fatal("relative timing did not add to the current period", err)
	}
	// A relative speed step past a saved limit goes as far as the limit allows.
	for raw, want := range map[string]int{
		`{"edits":{"change_by":{"speed_percent":-100}},"reply":"As slow as allowed."}`: limits.SpeedMinPercent,
		`{"edits":{"change_by":{"speed_percent":100}},"reply":"As fast as allowed."}`:  limits.SpeedMaxPercent,
	} {
		if _, clamped, _, err := ParseLayeredReply(raw, before, limits); err != nil || clamped.SpeedPercent != want {
			t.Fatalf("relative speed was not clamped to %d: %d %v", want, clamped.SpeedPercent, err)
		}
	}
	for _, raw := range []string{
		`{"edits":{"controls":{"turn_softness_percent":80}},"reply":"bad"}`,
		`{"edits":{"layers":[{"axis":"center","amount_percent":50},{"axis":"center","period_cycles":8}]},"reply":"bad"}`,
		`{"edits":{"layers":[{"axis":"pace","shape":"random"}]},"reply":"bad"}`,
		`{"edits":{"layers":[{"axis":"pace","period_cycles":8}],"remove_layers":["pace"]},"reply":"bad"}`,
		`{"edits":{"layers":[{"axis":"pace"}]},"reply":"bad"}`,
		`{"edits":{"layers":[{"axis":"pace","period_cycles":null}]},"reply":"bad"}`,
		`{"edits":{"evolve":null},"reply":"bad"}`,
		`{"edits":{"controls":null},"reply":"bad"}`,
		`{"edits":{"steps":[]},"reply":"bad"}`,
		`{"edits":{"layers":[{"axis":"pace","period_change_cycles":-30}]},"reply":"bad"}`,
		`{"edits":{"layers":[{"axis":"pace","period_cycles":8,"period_change_cycles":4}]},"reply":"bad"}`,
	} {
		_, got, _, err := ParseLayeredReply(raw, before, limits)
		if err == nil || !reflect.DeepEqual(got, before) || !reflect.DeepEqual(before, *original) {
			t.Fatalf("nontransactional rejection %s: %v", raw, err)
		}
	}
}

func TestFreshLayeredVariationKeepsTheAuthoredLimitsReplayable(t *testing.T) {
	base := DefaultLayeredScore(25)
	fresh := FreshLayeredScore(25)
	if fresh.Seed == 0 || fresh.Seed == base.Seed {
		t.Fatal("fresh conversation used the fixed fixture seed")
	}
	base.Seed = fresh.Seed
	if !reflect.DeepEqual(fresh, base) {
		t.Fatal("random realization changed authored controls")
	}
	for range 16 {
		next, err := ApplyLayeredEdit(LayeredEdit{Evolve: true}, fresh, config.DefaultSettings().Motion)
		if err != nil || next.Seed == 0 || next.Seed == fresh.Seed {
			t.Fatal("evolution repeated the current realization", err)
		}
		fresh.Seed = next.Seed
		if !reflect.DeepEqual(next, fresh) {
			t.Fatal("evolution changed limits or layer controls")
		}
	}
}

func TestLayeredGeometryExamplesAndSchema(t *testing.T) {
	limits := config.DefaultSettings().Motion
	before := DefaultLayeredScore(25)
	_, localized, _, err := ParseLayeredReply(`{"edits":{"stroke_width":{"min_percent":20,"max_percent":20},"layers":[{"axis":"center","amount_percent":100,"period_cycles":8,"shape":"alternate"}],"remove_layers":["range"]},"reply":"Alternate both ends."}`, before, limits)
	if err != nil {
		t.Fatal(err)
	}
	_, broadTip, _, err := ParseLayeredReply(`{"edits":{"stroke_width":{"min_percent":20,"max_percent":90},"controls":{"anchor_percent":100},"layers":[{"axis":"range","amount_percent":100,"period_cycles":8,"shape":"alternate"}],"remove_layers":["center"]},"reply":"Broad and tip."}`, localized, limits)
	if err != nil {
		t.Fatal(err)
	}
	if broadTip.Layers[0] != before.Layers[1] || broadTip.SpeedPercent != 25 || len(broadTip.Layers) != 2 {
		t.Fatal("geometry edit lost ongoing pace variation")
	}
	for _, spec := range []motion.FlowSpec{localized, broadTip} {
		if _, err := motion.FlowTarget(spec, limits); err != nil {
			t.Fatal(err)
		}
	}
	schema := string(LayeredResponseSchema(limits, true))
	if !json.Valid([]byte(schema)) || strings.Contains(schema, "turn_softness") || strings.Contains(schema, "steps") || !strings.Contains(schema, "alternate") {
		t.Fatal("incorrect schema")
	}
}

func TestLayeredGeometryOperationsAreAtomicAndKeepPace(t *testing.T) {
	limits := config.DefaultSettings().Motion
	before := DefaultLayeredScore(25)
	for _, geometry := range layeredGeometries {
		next, err := ApplyLayeredEdit(LayeredEdit{Geometry: geometry}, before, limits)
		if err != nil {
			t.Fatal(geometry, err)
		}
		if next.SpeedPercent != before.SpeedPercent || next.PaceVariationPercent != before.PaceVariationPercent {
			t.Fatal("geometry changed pace")
		}
		found := false
		for _, layer := range next.Layers {
			if layer == before.Layers[1] {
				found = true
			}
		}
		if !found {
			t.Fatal("geometry lost pace layer")
		}
		if _, err := motion.FlowTarget(next, limits); err != nil {
			t.Fatal(err)
		}
	}
	_, next, _, err := ParseLayeredReply(`{"edits":{"geometry":"alternate_ends","stroke_width":{"min_percent":20,"max_percent":90}},"reply":"bad"}`, before, limits)
	if err == nil || !reflect.DeepEqual(next, before) {
		t.Fatal("accepted contradictory geometry")
	}
	_, next, _, err = ParseLayeredReply(`{"edits":{"controls":{"min_percent":0,"max_percent":100},"geometry":"full_and_tip"},"reply":"Whole band."}`, before, limits)
	if err != nil || next.RangeCeilingPercent != 100 {
		t.Fatal("geometry did not adapt to the same-turn band edit", err)
	}
}

func TestLayeredGeometryJudgesLayersByEffect(t *testing.T) {
	limits := config.DefaultSettings().Motion
	before := DefaultLayeredScore(25)
	// Stilling the center layer is what base anchoring asks for, so it agrees.
	_, next, _, err := ParseLayeredReply(`{"edits":{"geometry":"base_anchor","controls":{"min_percent":0},"layers":[{"axis":"center","amount_percent":0}]},"reply":"Every stroke reaches the base."}`, before, limits)
	if err != nil || next.AnchorPercent != 0 || next.MinPercent != 0 {
		t.Fatal("rejected a still center layer under base anchoring", err)
	}
	for _, layer := range next.Layers {
		if layer.Axis == "center" && layer.AmountPercent != 0 {
			t.Fatal("still center layer gained movement")
		}
	}
	// A moving center layer still contradicts the anchor.
	_, next, _, err = ParseLayeredReply(`{"edits":{"geometry":"base_anchor","layers":[{"axis":"center","amount_percent":30}]},"reply":"bad"}`, before, limits)
	if err == nil || !reflect.DeepEqual(next, before) {
		t.Fatal("accepted a moving center layer under base anchoring")
	}
}

func TestLayeredAutopilotLeavesExactHoldsToTheModel(t *testing.T) {
	hold := "Keep this exact pattern repeating. No changes from now on."
	for _, tc := range []struct {
		raw  string
		held bool
	}{
		{`{"edits":{},"reply":"Keeping the exact score."}`, true},
		// A later judgment that the wish no longer applies is the model's to make.
		{`{"edits":{"evolve":true},"reply":"Fresh."}`, false},
	} {
		provider := &layeredTestProvider{raw: tc.raw}
		spec := DefaultLayeredScore(25)
		service := AutopilotService{Provider: provider, Capabilities: Capabilities{Motion: true, MotionMode: MotionModeLayered}, MotionContext: &MotionContext{Running: true, Layered: &spec, UserRequests: []string{hold}}}
		response, err := service.Complete(t.Context(), AutopilotKindMotion, Request{Message: "Continue"})
		if err != nil || (response.Motion == nil) != tc.held || provider.calls != 1 {
			t.Fatal("exact hold handling", tc.raw, response.Motion, err)
		}
		last := provider.request.Messages[len(provider.request.Messages)-1].Content
		if !strings.Contains(provider.request.Messages[0].Content, hold) || !strings.Contains(last, `asks for change, return "edits":{} with a brief reply and change nothing, not even speed: that wish outranks every other instruction in this turn`) {
			t.Fatal("the hold wish or the hold instruction did not reach the model")
		}
	}
}

type layeredTestProvider struct {
	raw     string
	calls   int
	request llm.ChatRequest
}

func (p *layeredTestProvider) Status(context.Context) llm.ProviderStatus {
	return llm.ProviderStatus{Available: true}
}
func (p *layeredTestProvider) StreamChat(_ context.Context, request llm.ChatRequest, _ func(string) error) (string, error) {
	p.calls++
	p.request = request
	return p.raw, nil
}

func TestLayeredSingleAttemptAuthority(t *testing.T) {
	for _, tc := range []struct {
		name, message, raw              string
		running, paused, reject, motion bool
	}{
		{"start", "Start moving gently.", `{"action":"start","edits":{},"reply":"Starting."}`, false, false, false, true},
		{"question", "What does the pace layer do?", `{"action":"none","edits":{},"reply":"It varies pace."}`, true, false, false, false},
		{"question edit", "What does the pace layer do?", `{"action":"none","edits":{"evolve":true},"reply":"Varying."}`, true, false, true, false},
		{"evolve", "Keep varying the motion.", `{"action":"update","edits":{"evolve":true},"reply":"Fresh details."}`, true, false, false, true},
		{"gentler", "Keep the current motion but make it gentler.", `{"action":"update","edits":{"change_by":{"speed_percent":-5}},"reply":"Five points slower."}`, true, false, false, true},
		{"paused", "Vary the motion.", `{"action":"update","edits":{"evolve":true},"reply":"Fresh details."}`, true, true, true, false},
		{"refusal", "Do not move.", `{"action":"none","edits":{"evolve":true},"reply":"Moving."}`, false, false, true, false},
		{"invalid", "Move gently.", `{"action":"update","edits":{"controls":{"turn_softness_percent":70}},"reply":"Moving."}`, true, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &layeredTestProvider{raw: tc.raw}
			spec := DefaultLayeredScore(25)
			service := Service{Provider: provider, SingleAttempt: true, Capabilities: &Capabilities{Motion: true, MotionMode: MotionModeLayered}, MotionContext: &MotionContext{Running: tc.running, Paused: tc.paused, Layered: &spec}}
			result, err := service.Complete(t.Context(), Request{Message: tc.message}, nil)
			if (err != nil) != tc.reject || (result.Response.Motion != nil) != tc.motion || result.Raw != tc.raw || provider.calls != 1 || result.Repaired || result.SemanticFallback {
				t.Fatalf("unexpected result %+v err=%v calls=%d", result, err, provider.calls)
			}
		})
	}
}

// Every example the contract shows the model must itself be a valid reply.
func TestLayeredContractExamplesParse(t *testing.T) {
	limits := config.DefaultSettings().Motion
	examples := 0
	for _, line := range strings.Split(layeredContract, "\n") {
		if !strings.HasPrefix(line, `{"edits":`) {
			continue
		}
		examples++
		if _, _, _, err := ParseLayeredReply(line, DefaultLayeredScore(25), limits); err != nil {
			t.Fatalf("contract example does not parse: %s: %v", line, err)
		}
	}
	if examples < 8 {
		t.Fatalf("found only %d contract examples", examples)
	}
}

// The contract promises variation around the speed. Honor that for a value the
// model chooses now, and leave an older score's own variation alone.
func TestChosenPaceVariationBreathesAroundTheSpeed(t *testing.T) {
	limits := config.DefaultSettings().Motion
	older := DefaultLayeredScore(30)
	older.PaceVariationPercent, older.PaceCentered = 12, false
	parse := func(raw string) motion.FlowSpec {
		t.Helper()
		_, next, _, err := ParseLayeredReply(raw, older, limits)
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	if next := parse(`{"edits":{"controls":{"anchor_percent":100}},"reply":"Tip."}`); next.PaceCentered || next.PaceVariationPercent != 12 {
		t.Fatal("an unrelated edit changed an older score's rhythm")
	}
	if next := parse(`{"edits":{"controls":{"pace_variation_percent":12}},"reply":"Same."}`); next.PaceCentered {
		t.Fatal("restating the value changed an older score's rhythm")
	}
	if next := parse(`{"edits":{"controls":{"pace_variation_percent":18}},"reply":"Looser."}`); !next.PaceCentered || next.PaceVariationPercent != 18 {
		t.Fatalf("a chosen variation still only slows: %+v", next)
	}
	if fresh := DefaultLayeredScore(30); !fresh.PaceCentered || fresh.PaceVariationPercent < 10 {
		t.Fatalf("a new score starts like a metronome: %+v", fresh)
	}
}

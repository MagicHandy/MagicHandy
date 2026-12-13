package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

func TestAutopilotDrivesRealEngineWithCuratedDecisions(t *testing.T) {
	fake := transport.NewFake()
	server := newTestServerWithRuntime(t, Runtime{
		Traces:          diagnostics.NewTraceRing(2048),
		Transport:       fake,
		MotionTransport: fake,
	})
	t.Cleanup(server.Close)

	manager, err := modes.NewManager(modes.Options{
		Ensure: func(context.Context) (modes.Engine, error) {
			engine, admission, err := server.motionEngineForStart()
			if err != nil {
				return nil, err
			}
			return admittedMotionEngine{Engine: engine, admission: admission}, nil
		},
		Current: func() modes.Engine {
			engine := server.currentMotionEngine()
			if engine == nil {
				return nil
			}
			return engine
		},
		Settings:           func() config.MotionSettings { s, _ := server.store.Snapshot(); return s.Motion },
		Traces:             server.traces,
		Tick:               5 * time.Millisecond,
		Seed:               42,
		MaxSegmentDuration: 80 * time.Millisecond,
		Decide: func(_ context.Context, input modes.DecisionInput) (modes.Decision, error) {
			// Alternate enabled builtins so each scripted check-in is a real
			// curation rather than an intentional no-op Hold.
			patternID := "flow-pace-wave"
			intensity := 33
			if input.SegmentIndex%2 == 1 {
				patternID = "flow-full-sweeps"
				intensity = 35
			}
			result := chat.Result{Response: chat.AssistantResponse{
				Motion: &chat.MotionCommand{Action: chat.MotionActionTarget, PatternID: patternID, Intensity: intPtr(intensity)},
			}}
			return server.mapAutopilotResult(result, input)
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	server.modes = manager
	t.Cleanup(manager.Shutdown)

	if _, err := manager.Start(t.Context(), modes.ModeAutopilot); err != nil {
		t.Fatalf("start autopilot: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := manager.Status()
		if status.SegmentIndex >= 2 && status.DecisionSource == "model" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	status := manager.Status()
	if status.Mode != modes.ModeAutopilot || status.SegmentIndex < 2 {
		t.Fatalf("autopilot did not cross segment boundaries: %+v", status)
	}
	if status.DecisionSource != "model" {
		t.Fatalf("decision source = %q, want model", status.DecisionSource)
	}

	// The curated decisions must ride the shared engine as retargets, never
	// per-segment restarts: exactly one play on the wire.
	plays := 0
	for _, command := range fake.Commands() {
		if command.PointsPlay != nil {
			plays++
		}
	}
	if plays != 1 {
		t.Fatalf("wire plays = %d, want exactly 1 continuous stream", plays)
	}
}

func TestAutopilotFallsBackWithoutConfiguredLLM(t *testing.T) {
	fake := transport.NewFake()
	server := newTestServerWithRuntime(t, Runtime{
		Traces:          diagnostics.NewTraceRing(1024),
		Transport:       fake,
		MotionTransport: fake,
	})
	t.Cleanup(server.Close)

	// The default server wiring injects the real LLM-backed decision step; with
	// no provider configured it must fail closed into the deterministic
	// planner, keeping motion alive and reporting the fallback honestly.
	if _, err := server.modes.Start(t.Context(), modes.ModeAutopilot); err != nil {
		t.Fatalf("start autopilot: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if server.modes.Status().DecisionSource == "fallback" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	status := server.modes.Status()
	if status.DecisionSource != "fallback" {
		t.Fatalf("decision source = %q, want fallback without an LLM", status.DecisionSource)
	}
	if status.SegmentIndex < 1 {
		t.Fatalf("fallback did not arm a segment: %+v", status)
	}
}

func TestAutopilotDecisionIncludesRecentConversation(t *testing.T) {
	provider := &scriptedLLMProvider{responses: []string{
		`{"intent":"hold the current phrase","motion":{"action":"none"},"next":"normal","variability":"settled"}`,
	}}
	server := newTestServerWithRuntime(t, Runtime{LLMProvider: provider})
	t.Cleanup(server.Close)
	if _, err := server.chatLog.Append(chat.MessageRoleUser, "Use the slower pattern next.", "client"); err != nil {
		t.Fatalf("append user context: %v", err)
	}
	if _, err := server.chatLog.Append(chat.MessageRoleAssistant, "I will keep that in mind.", ""); err != nil {
		t.Fatalf("append assistant context: %v", err)
	}

	decision, err := server.autopilotDecide(t.Context(), modes.DecisionInput{
		Style:            config.MotionStyleBalanced,
		SpeedMinPercent:  20,
		SpeedMaxPercent:  80,
		CurrentPatternID: motion.PatternStroke,
		CurrentSpeed:     30,
		CurrentAreaFocus: &motion.AreaFocus{MinPercent: 0, MaxPercent: 34},
	})
	if err != nil {
		t.Fatalf("autopilotDecide: %v", err)
	}
	if !decision.Hold || decision.Say != "" || decision.Next != modes.TimingNormal {
		t.Fatalf("decision = %+v, want silent motion hold", decision)
	}

	provider.mu.Lock()
	requests := append([]llm.ChatRequest(nil), provider.requests...)
	provider.mu.Unlock()
	if len(requests) != 1 {
		t.Fatalf("provider requests = %d, want 1", len(requests))
	}
	var contextText strings.Builder
	for _, message := range requests[0].Messages {
		contextText.WriteString(message.Content)
		contextText.WriteByte('\n')
	}
	for _, want := range []string{"Use the slower pattern next.", "I will keep that in mind.", "Autopilot motion decision", "an enabled catalog pattern at 30% speed in area \"base\""} {
		if !strings.Contains(contextText.String(), want) {
			t.Fatalf("provider context missing %q:\n%s", want, contextText.String())
		}
	}
}

// Continuous planning turns mark each human line with how long ago it was
// said, so an old "that's too much" is not read as a reaction to the pace
// chosen since. Catalog planning keeps the plain history.
func TestContinuousPlanningHistoryMarksHumanLineAges(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		marked bool
	}{{config.LLMMotionModeLayered, true}, {config.LLMMotionModeDynamic, false}} {
		provider := &scriptedLLMProvider{responses: []string{`{"edits":{},"reply":"Holding."}`}}
		server := newTestServerWithRuntime(t, Runtime{LLMProvider: provider})
		saveSettings(t, server.store, func(s config.Settings) config.Settings {
			s.LLM.MotionGenerationMode = tc.mode
			return s
		})
		if _, err := server.chatLog.Append(chat.MessageRoleUser, "that's too much", "client"); err != nil {
			t.Fatal(err)
		}
		if _, err := server.chatLog.Append(chat.MessageRoleAssistant, "Slowing down.", ""); err != nil {
			t.Fatal(err)
		}
		flow := chat.FreshLayeredScore(20)
		_, _ = server.autopilotDecide(t.Context(), modes.DecisionInput{CurrentFlow: &flow, CurrentSpeed: 20, SpeedMinPercent: 15, SpeedMaxPercent: 54})
		server.Close()
		provider.mu.Lock()
		messages := provider.requests[0].Messages
		provider.mu.Unlock()
		var human, assistant string
		for _, message := range messages {
			switch {
			case message.Role == chat.MessageRoleUser && strings.HasSuffix(message.Content, "that's too much"):
				human = message.Content
			case message.Role == chat.MessageRoleAssistant:
				assistant = message.Content
			}
		}
		// Continuous history replays assistant turns as speech, unmarked.
		if got := strings.HasPrefix(human, "[said ") && strings.Contains(human, " ago] "); got != tc.marked || (tc.marked && assistant != "Slowing down.") {
			t.Fatalf("%s planning history: human %q assistant %q, want marked=%t", tc.mode, human, assistant, tc.marked)
		}
	}
}

func TestAutopilotPromptContextCarriesCompiledFeel(t *testing.T) {
	definition := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{
		CenterPercent: 52, SpanPercent: 76, SpanMinPercent: 30,
		SpanProfile: motion.DynamicSpanProfileContrast, VariationPercent: 65,
		SegmentSeconds: 14,
	})
	perceptual := motion.PerceptualSummary{
		PositionMinPercent:             7.4,
		PositionMaxPercent:             96.6,
		CommandedMeanTravelPerSecond:   93.6,
		CommandedPeakVelocityPerSecond: 171.2,
		MeanStrokePercent:              48.7,
		MinimumLocalStrokeCV:           0.126,
		MinimumLocalStrokeRange:        18.4,
	}
	capabilities := chat.FullCapabilities()
	capabilities.MotionMode = chat.MotionModeDynamic
	context := autopilotPromptContext(modes.DecisionInput{
		CurrentDynamic: &definition, CurrentSpeed: 58, CurrentPerceptual: &perceptual,
		RecentPositionBands: []modes.PositionBand{{MinimumPercent: 26.4, MaximumPercent: 73.6}},
	}, capabilities)

	if context.CommandedPositionMin != 7 || context.CommandedPositionMax != 97 ||
		context.CommandedMeanTravel != 94 || context.CommandedPeakSpeed != 171 ||
		context.MeanStrokeLength != 49 || context.LocalStrokeCV != 13 || context.LocalStrokeRange != 18 {
		t.Fatalf("compiled prompt context = %+v", context)
	}
	if !reflect.DeepEqual(context.RecentPositionBands, []chat.PositionBand{{Minimum: 26, Maximum: 74}}) {
		t.Fatalf("recent position bands = %+v", context.RecentPositionBands)
	}
	message := chat.AutopilotMotionMessage(context)
	if !strings.Contains(message, "Compiled feel: position band 7-97%, about 94% travel per second on average") ||
		!strings.Contains(message, "least varied 12-second window has 18% length range with 13% coefficient of variation") {
		t.Fatalf("compiled feel missing from prompt:\n%s", message)
	}
}

// Advanced Layered planning sees the scores it just played, including models
// hosted locally. Simple and Intermediate keep their validated prompt bytes.
func TestAutopilotPromptContextShowsRecentScoresToAdvancedLayeredOnly(t *testing.T) {
	current, earlier := chat.DefaultLayeredScore(40), chat.DefaultLayeredScore(40)
	earlier.AnchorPercent = 100
	input := modes.DecisionInput{CurrentFlow: &current, CurrentSpeed: 40,
		RecentScores: []modes.EarlierScore{{Flow: &earlier, StartedSecondsAgo: 14, PlayedSeconds: 12}}}
	hosted := chat.FullCapabilities()
	hosted.MotionMode, hosted.AdvancedMotion = chat.MotionModeLayered, true
	context := autopilotPromptContext(input, hosted)
	if len(context.RecentScores) != 1 || context.RecentScores[0].Flow.AnchorPercent != 100 || context.RecentScores[0].StartedSecondsAgo != 14 {
		t.Fatalf("hosted recent scores = %+v", context.RecentScores)
	}
	if message := chat.AutopilotMotionMessage(context); !strings.Contains(message, `Scores played just before the current one, newest first: [{"started_seconds_ago":14,"played_seconds":12`) {
		t.Fatalf("recent scores missing from hosted planning prompt:\n%s", message)
	}
	for _, intermediate := range []bool{false, true} {
		local := hosted
		local.AdvancedMotion, local.IntermediateMotion = false, intermediate
		if context := autopilotPromptContext(input, local); len(context.RecentScores) != 0 ||
			strings.Contains(chat.AutopilotMotionMessage(context), "Scores played just before") {
			t.Fatalf("compact planning (intermediate=%t) received recent scores: %+v", intermediate, context.RecentScores)
		}
	}
}

func TestAutopilotMotionTemperatureFollowsChangeRateWithoutAffectingSpeech(t *testing.T) {
	low := autopilotTemperature(chat.AutopilotKindMotion, 1)
	balanced := autopilotTemperature(chat.AutopilotKindMotion, 4)
	high := autopilotTemperature(chat.AutopilotKindMotion, 8)
	if !(low < balanced && balanced < high) {
		t.Fatalf("motion temperatures are not ordered: low=%.2f balanced=%.2f high=%.2f", low, balanced, high)
	}
	if high > 0.85 || low < 0.25 {
		t.Fatalf("motion temperature bounds are too wide: low=%.2f high=%.2f", low, high)
	}
	if speech := autopilotTemperature(chat.AutopilotKindSpeech, 8); speech != 0.55 {
		t.Fatalf("motion change rate altered speech temperature: %.2f", speech)
	}
}

func TestAutopilotPerceptualCurationHoldsCosmeticGeometryButPreservesPace(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent = 1
	settings.SpeedMaxPercent = 100
	current := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{
		CenterPercent: 50, SpanPercent: 30, SpanMinPercent: 20,
		SpanProfile: motion.DynamicSpanProfileWander, VariationPercent: 45,
	})
	currentPlan := motion.NewMotionPlan("quality-current", motion.MotionTarget{
		SpeedPercent: 45, Dynamic: &current,
	}, settings, 0, 0, time.Unix(0, 0))
	input := modes.DecisionInput{
		CurrentSpeed: 45, CurrentDynamic: &current, CurrentPerceptual: &currentPlan.Perceptual,
	}
	cosmetic := current
	cosmetic.SpanPercent += 2
	cosmetic.PhraseSeed = 0
	cosmetic = motion.NormalizeDynamicDefinition(cosmetic)

	hold, rejected := curateAutopilotPerceptualChange(modes.Decision{
		Segment: modes.Segment{SpeedPercent: 45, Dynamic: &cosmetic},
		Next:    modes.TimingSoon, Variability: modes.VariabilityRestless,
	}, input, settings)
	if !rejected || !hold.Hold || hold.Next != modes.TimingSoon || hold.Variability != modes.VariabilityRestless {
		t.Fatalf("cosmetic geometry curation = %+v rejected=%t", hold, rejected)
	}

	pace, rejected := curateAutopilotPerceptualChange(modes.Decision{
		Segment: modes.Segment{SpeedPercent: 62, Dynamic: &cosmetic},
	}, input, settings)
	if !rejected || pace.Hold || pace.Segment.SpeedPercent != 62 || pace.Segment.Dynamic == nil ||
		!reflect.DeepEqual(*pace.Segment.Dynamic, current) {
		t.Fatalf("pace plus cosmetic geometry curation = %+v rejected=%t", pace, rejected)
	}

	broad := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{
		CenterPercent: 45, SpanPercent: 82, SpanMinPercent: 24,
		SpanProfile: motion.DynamicSpanProfileContrast, VariationPercent: 68,
	})
	changed, rejected := curateAutopilotPerceptualChange(modes.Decision{
		Segment: modes.Segment{SpeedPercent: 45, Dynamic: &broad},
	}, input, settings)
	if rejected || changed.Hold || changed.Segment.Dynamic == nil ||
		!reflect.DeepEqual(*changed.Segment.Dynamic, broad) {
		t.Fatalf("material geometry was rejected: %+v rejected=%t", changed, rejected)
	}
}

const cosmeticUpdate = `{"intent":"nudge the current wander","motion":{"action":"update","speed_percent":45,"center_percent":50,"span_percent":32,"span_min_percent":20,"span_profile":"wander","variation_percent":45,"segment_seconds":14},"next":"normal","variability":"normal"}`

func highRateDecision(t *testing.T, provider *scriptedLLMProvider) (modes.Decision, error) {
	t.Helper()
	server := newTestServerWithRuntime(t, Runtime{LLMProvider: provider})
	t.Cleanup(server.Close)
	saveSettings(t, server.store, func(settings config.Settings) config.Settings {
		settings.LLM.MotionGenerationMode = config.LLMMotionModeDynamic
		settings.Motion.SpeedMinPercent = 1
		settings.Motion.SpeedMaxPercent = 100
		return settings
	})
	settings, _ := server.store.Snapshot()
	current := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{
		CenterPercent: 50, SpanPercent: 30, SpanMinPercent: 20,
		SpanProfile: motion.DynamicSpanProfileWander, VariationPercent: 45,
	})
	plan := motion.NewMotionPlan("retry-current", motion.MotionTarget{
		SpeedPercent: 45, Dynamic: &current,
	}, settings.Motion, 0, 0, time.Unix(0, 0))
	return server.autopilotDecide(t.Context(), modes.DecisionInput{
		Style: config.MotionStyleBalanced, SpeedMinPercent: 1, SpeedMaxPercent: 100,
		CurrentSpeed: 45, CurrentDynamic: &current, CurrentPerceptual: &plan.Perceptual,
		MotionMinSeconds: 8, MotionMaxSeconds: 16, MotionChangeLevel: 8,
		SecondsAtCurrentPhrase: 48, DecisionsAtCurrentPhrase: 3, ConsecutiveHolds: 1,
	})
}

func TestAutopilotRetriesNeverStack(t *testing.T) {
	for _, tc := range []struct {
		name    string
		replies []string
	}{
		{"correction leads to cosmetic change", []string{"{", cosmeticUpdate}},
		{"cosmetic retry is invalid", []string{cosmeticUpdate, "{"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &scriptedLLMProvider{responses: tc.replies}
			got, err := highRateDecision(t, p)
			p.mu.Lock()
			defer p.mu.Unlock()
			if err != nil || !got.Hold || len(p.requests) != 2 {
				t.Fatalf("decision %+v err=%v calls=%d", got, err, len(p.requests))
			}
		})
	}
}

func TestAutopilotHighRateRetriesCosmeticGeometryWithoutChoosingAReplacement(t *testing.T) {
	provider := &scriptedLLMProvider{responses: []string{
		cosmeticUpdate,
		`{"intent":"a different travel character","motion":{"action":"update","speed_percent":45,"center_percent":45,"span_percent":82,"span_min_percent":24,"span_profile":"contrast","variation_percent":68,"segment_seconds":14},"next":"normal","variability":"restless"}`,
	}}
	decision, err := highRateDecision(t, provider)
	if err != nil {
		t.Fatalf("autopilotDecide: %v", err)
	}
	if decision.Hold || decision.Segment.Dynamic == nil || decision.Segment.Dynamic.SpanPercent != 82 ||
		decision.Segment.Dynamic.SpanProfile != motion.DynamicSpanProfileContrast {
		t.Fatalf("quality retry decision = %+v", decision)
	}
	provider.mu.Lock()
	requests := append([]llm.ChatRequest(nil), provider.requests...)
	provider.mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("provider requests = %d, want one decision plus one quality retry", len(requests))
	}
	lastUser := requests[1].Messages[len(requests[1].Messages)-1].Content
	for _, want := range []string{
		"Quality feedback:", "compiled as continuity", "Motion change rate is 8/8",
		"reconsider the motion concept", "nearby numerical variant of the same idea is still continuity",
	} {
		if !strings.Contains(lastUser, want) {
			t.Fatalf("quality retry prompt missing %q:\n%s", want, lastUser)
		}
	}
}

func TestAutopilotDecisionCanCurateMotionDespiteStopProhibition(t *testing.T) {
	provider := &scriptedLLMProvider{responses: []string{
		`{"intent":"settle into a firmer stroke","motion":{"action":"target","pattern_id":"flow-full-sweeps","intensity":45},"next":"soon","variability":"normal"}`,
	}}
	server := newTestServerWithRuntime(t, Runtime{LLMProvider: provider})
	t.Cleanup(server.Close)

	decision, err := server.autopilotDecide(t.Context(), modes.DecisionInput{
		Style:           config.MotionStyleBalanced,
		SpeedMinPercent: 20,
		SpeedMaxPercent: 80,
	})
	if err != nil {
		t.Fatalf("autopilotDecide: %v", err)
	}
	if decision.Hold || decision.Pattern == nil || decision.Segment.PatternID != motion.PatternFullSweeps || decision.Segment.SpeedPercent != 45 {
		t.Fatalf("Autopilot target was stripped: %+v", decision)
	}
}

func TestAutopilotSpeechUsesIndependentChatOnlyContractByDefault(t *testing.T) {
	provider := &scriptedLLMProvider{responses: []string{
		`{"reply":"Still here with you.","motion":{"action":"target","speed_percent":45},"next":"later"}`,
	}}
	server := newTestServerWithRuntime(t, Runtime{LLMProvider: provider})
	t.Cleanup(server.Close)

	decision, err := server.autopilotDecideSpeech(t.Context(), modes.DecisionInput{
		Style:            config.MotionStyleBalanced,
		SpeedMinPercent:  20,
		SpeedMaxPercent:  80,
		CurrentPatternID: motion.PatternStroke,
		CurrentSpeed:     30,
	})
	if err != nil {
		t.Fatalf("autopilotDecideSpeech: %v", err)
	}
	if !decision.Hold || decision.Say != "Still here with you." || decision.Next != modes.TimingLater {
		t.Fatalf("chat-only speech decision = %+v", decision)
	}
}

func TestAutopilotAnnouncementIsDiscoverableByChatPlayback(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	startSpeakingTTS(t, server, true)

	announcement := server.autopilotAnnounce(t.Context(), "Shown and spoken autonomously.", modes.SpeechSource{Provider: "ollama", Model: "test-model"})
	messages, _, _ := getChatMessages(t, server, "")
	if len(messages) != 1 || messages[0].Content != "Shown and spoken autonomously." {
		t.Fatalf("autopilot message missing from chat: %+v", messages)
	}
	requestID := messages[0].SpeechRequestID
	if requestID == "" {
		t.Fatal("autopilot message has no speech request ID for browser playback")
	}
	if !announcement.Published || !announcement.AwaitPlayback || announcement.RequestID != requestID {
		t.Fatalf("announcement = %+v, request = %q", announcement, requestID)
	}
	pending, ok := server.voice.Request(requestID)
	if !ok || pending.Text() != messages[0].Content {
		t.Fatalf("speech request %q does not match displayed message", requestID)
	}
	waitForVoiceRequestDone(t, server, requestID)
	recorder := httptest.NewRecorder()
	request := withController(httptest.NewRequest(
		http.MethodPost,
		"/api/voice/requests/"+requestID+"/played",
		nil,
	))
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"acknowledged":false`) {
		t.Fatalf("playback acknowledgement = %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestAutopilotPreferencesEndpointPersistsValidatedSettings(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	preferences := config.DefaultAutopilotSettings()
	preferences.MotionCadence = config.AutopilotMotionSteady
	preferences.SpeechCadence = config.AutopilotSpeechQuiet
	preferences.SpeechMotionAuthority = config.AutopilotSpeechMotionStyle
	body, err := json.Marshal(preferences)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	request := withController(httptest.NewRequest(
		http.MethodPut,
		"/api/modes/autopilot/preferences",
		strings.NewReader(string(body)),
	))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	saved, _ := server.store.Snapshot()
	if saved.Autopilot != preferences {
		t.Fatalf("saved preferences = %+v", saved.Autopilot)
	}

	preferences.MotionMinSeconds = 7
	body, _ = json.Marshal(preferences)
	request = withController(httptest.NewRequest(
		http.MethodPut,
		"/api/modes/autopilot/preferences",
		strings.NewReader(string(body)),
	))
	recorder = httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestAutopilotAnnouncementCarriesSessionMood(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	sessionID, err := server.chatLog.ActiveSessionID()
	if err != nil {
		t.Fatalf("active session: %v", err)
	}
	if _, err := server.chatLog.AppendTo(sessionID, chat.MessageRoleAssistant, "Prior reply.", "", &chat.MessageDiagnostics{Mood: chat.MoodLoving}); err != nil {
		t.Fatalf("seed mood: %v", err)
	}

	server.autopilotAnnounce(t.Context(), "Autonomous follow-up.", modes.SpeechSource{Provider: "ollama", Model: "test-model"})
	messages, _, _ := getChatMessages(t, server, "")
	last := messages[len(messages)-1]
	if last.Diagnostics == nil || last.Diagnostics.Mood != chat.MoodLoving {
		t.Fatalf("autopilot diagnostics = %+v, want carried mood", last.Diagnostics)
	}
}

func TestAutopilotAnnouncementCarriesPersonaProvenance(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	set, err := server.personalization.prompts.Create("Autopilot persona", "Keep this persona voice.")
	if err != nil {
		t.Fatalf("create prompt set: %v", err)
	}
	created := createPersonaVia(t, server, "Rowan")
	recorder, _ := personaRequest(t, server, http.MethodPatch, "/api/personas/"+created.ID,
		map[string]any{"prompt_set_id": set.ID})
	if recorder.Code != http.StatusOK {
		t.Fatalf("configure persona: status %d body %s", recorder.Code, recorder.Body.String())
	}
	_, payload := personaRequest(t, server, http.MethodGet, "/api/personas", nil)
	recorder, _ = personaRequest(t, server, http.MethodPut,
		"/api/chat/sessions/"+payload.ActiveSessionID+"/persona",
		map[string]any{"persona_id": created.ID})
	if recorder.Code != http.StatusOK {
		t.Fatalf("bind persona: status %d body %s", recorder.Code, recorder.Body.String())
	}

	server.autopilotAnnounce(t.Context(), "Autonomous follow-up.", modes.SpeechSource{Provider: "ollama", Model: "test-model"})
	messages, _, _ := getChatMessages(t, server, "")
	last := messages[len(messages)-1]
	if last.Diagnostics == nil ||
		last.Diagnostics.PersonaID != created.ID ||
		last.Diagnostics.PersonaName != "Rowan" ||
		last.Diagnostics.PromptSet != set.ID {
		t.Fatalf("autopilot persona diagnostics = %+v", last.Diagnostics)
	}
}

func TestAutopilotAnnouncementDoesNotDeepenSpeechBacklog(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	startSpeakingTTS(t, server, true)

	pending, err := server.voice.Submit(voice.RoleTTS, voice.Request{
		Type:        voice.RequestSpeak,
		Text:        "Already speaking.",
		DelayMillis: 1000,
	})
	if err != nil {
		t.Fatalf("submit existing speech: %v", err)
	}
	t.Cleanup(func() { server.voice.Worker(voice.RoleTTS).Cancel(pending) })
	deadline := time.Now().Add(time.Second)
	for !autopilotSpeechBacklogged(server.voice.Worker(voice.RoleTTS).Status()) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !autopilotSpeechBacklogged(server.voice.Worker(voice.RoleTTS).Status()) {
		t.Fatal("existing speech never became active or queued")
	}

	server.autopilotAnnounce(t.Context(), "Visible while speech is busy.", modes.SpeechSource{Provider: "ollama", Model: "test-model"})
	messages, _, _ := getChatMessages(t, server, "")
	if len(messages) != 1 || messages[0].Content != "Visible while speech is busy." {
		t.Fatalf("autopilot message missing from chat: %+v", messages)
	}
	if messages[0].SpeechRequestID != "" {
		t.Fatalf("busy speech queue received another request: %+v", messages[0])
	}
	if requests := server.voice.Requests(); len(requests) != 1 || requests[0].ID != pending.ID {
		t.Fatalf("voice requests = %+v, want only existing request %q", requests, pending.ID)
	}
}

func TestCanceledAutopilotAnnouncementNeverEntersChat(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	server.autopilotAnnounce(ctx, "Do not publish this.", modes.SpeechSource{Provider: "ollama", Model: "test-model"})
	messages, _, _ := getChatMessages(t, server, "")
	if len(messages) != 0 {
		t.Fatalf("canceled announcement entered chat: %+v", messages)
	}
}

func autopilotMapInput() modes.DecisionInput {
	return modes.DecisionInput{
		CurrentPatternID: motion.PatternStroke,
		CurrentSpeed:     30,
		CurrentAreaFocus: &motion.AreaFocus{MinPercent: 0, MaxPercent: 34},
	}
}

func TestMapAutopilotResultHoldsNonChanges(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	input := autopilotMapInput()

	hold, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{Reply: "just talking"}}, input)
	if err != nil || !hold.Hold || hold.Say != "just talking" {
		t.Fatalf("nil motion => %+v, %v; want hold with say", hold, err)
	}

	stop, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{
		Reply:  "stopping",
		Motion: &chat.MotionCommand{Action: chat.MotionActionStop},
	}}, input)
	if err != nil || !stop.Hold {
		t.Fatalf("model stop => %+v, %v; want hold (user owns stop)", stop, err)
	}

	noOp, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{
		Motion: &chat.MotionCommand{Action: chat.MotionActionTarget},
	}}, input)
	if err != nil || !noOp.Hold {
		t.Fatalf("unchanged target => %+v, %v; want hold", noOp, err)
	}

	disabled, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{
		Reply:  "hm",
		Motion: &chat.MotionCommand{Action: chat.MotionActionTarget, PatternID: "not-a-pattern", Intensity: intPtr(45)},
	}}, input)
	if err != nil || !disabled.Hold {
		t.Fatalf("unknown pattern => %+v, %v; want hold", disabled, err)
	}
}

func TestMapAutopilotResultAppliesPartialChanges(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	input := autopilotMapInput()
	input.CurrentPatternID = motion.PatternFullSweeps

	curated, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{
		Reply:  "picking up",
		Motion: &chat.MotionCommand{Action: chat.MotionActionTarget, PatternID: "flow-full-sweeps", Intensity: intPtr(45)},
	}}, input)
	if err != nil {
		t.Fatalf("curated: %v", err)
	}
	if curated.Hold || string(curated.Segment.PatternID) != "flow-full-sweeps" || curated.Segment.SpeedPercent != 45 ||
		curated.Pattern == nil || !sameAreaFocus(curated.Segment.AreaFocus, input.CurrentAreaFocus) {
		t.Fatalf("curated => %+v; want resolved stroke segment preserving the live area", curated)
	}

	areaOnly, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{
		Reply:  "opening up",
		Motion: &chat.MotionCommand{Action: chat.MotionActionTarget, Area: chat.AreaZoneFull},
	}}, input)
	if err != nil || areaOnly.Hold || areaOnly.Segment.PatternID != motion.PatternFullSweeps ||
		areaOnly.Segment.SpeedPercent != 30 || areaOnly.Segment.AreaFocus != nil {
		t.Fatalf("area-only result => %+v, %v; want current pattern and speed at full area", areaOnly, err)
	}
}

func TestMapAutopilotResultBuildsDynamicSegmentWithoutPatternFallback(t *testing.T) {
	server := newTestServer(t)
	t.Cleanup(server.Close)
	saveSettings(t, server.store, func(settings config.Settings) config.Settings {
		settings.LLM.MotionGenerationMode = config.LLMMotionModeDynamic
		return settings
	})
	current := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{
		CenterPercent: 50, SpanPercent: 70, SpanMinPercent: 34,
		SpanProfile: motion.DynamicSpanProfileWander, VariationPercent: 10, SegmentSeconds: 12,
	})
	input := modes.DecisionInput{
		CurrentSpeed: 30, CurrentDynamic: &current, MotionMinSeconds: 4, MotionMaxSeconds: 60,
	}
	center, span, spanMin, variation, seconds := 35, 50, 24, 30, 18
	decision, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{
		Motion: &chat.MotionCommand{
			Action: chat.MotionActionUpdate, CenterPercent: &center, SpanPercent: &span,
			SpanMinPercent: &spanMin, SpanProfile: chat.DynamicSpanProfileContrast,
			VariationPercent: &variation, SegmentSeconds: &seconds,
		},
	}}, input)
	if err != nil || decision.Hold || decision.Segment.PatternID != "" || decision.Pattern != nil || decision.Segment.Dynamic == nil {
		t.Fatalf("dynamic decision = %+v, %v", decision, err)
	}
	if dynamic := decision.Segment.Dynamic; dynamic.CenterPercent != center || dynamic.SpanPercent != span ||
		dynamic.SpanMinPercent != spanMin || dynamic.SpanProfile != motion.DynamicSpanProfileContrast || dynamic.PhraseSeed == 0 ||
		dynamic.VariationPercent != variation || dynamic.SegmentSeconds != seconds {
		t.Fatalf("dynamic segment = %+v", dynamic)
	}

	hold, err := server.mapAutopilotResult(chat.Result{Response: chat.AssistantResponse{
		Motion: &chat.MotionCommand{Action: chat.MotionActionUpdate},
	}}, input)
	if err != nil || !hold.Hold {
		t.Fatalf("unchanged dynamic target = %+v, %v; want hold", hold, err)
	}
}

func TestDynamicPhraseMappingPreservesAndCollapsesSectionsDeliberately(t *testing.T) {
	center, span, floor, variation := 68, 54, 24, 62
	command := &chat.MotionCommand{
		Action: chat.MotionActionUpdate,
		Sections: []chat.DynamicSectionCommand{
			{
				Anchors: []string{"base", "middle", "tip"}, SpanMinPercent: intPtr(30),
				VariationPercent: intPtr(48), Cycles: 4,
			},
			{
				CenterPercent: &center, SpanPercent: &span, SpanMinPercent: &floor,
				SpanProfile: chat.DynamicSpanProfileContrast, VariationPercent: &variation, Cycles: 3,
			},
		},
	}
	definition := dynamicDefinitionFromCommand(command, nil)
	if len(definition.Sections) != 2 || definition.PhraseSeed == 0 ||
		len(definition.Sections[0].Anchors) != 3 ||
		definition.Sections[0].SpanProfile != motion.DynamicSpanProfileWander {
		t.Fatalf("mapped section phrase = %+v", definition)
	}
	replaced := dynamicDefinitionFromCommand(command, &definition)
	if replaced.PhraseSeed == definition.PhraseSeed || sameDynamicDefinition(replaced, definition) {
		t.Fatalf("explicit phrase replacement did not refresh micro-motion: %d -> %d",
			definition.PhraseSeed, replaced.PhraseSeed)
	}

	speedOnly := dynamicDefinitionFromCommand(&chat.MotionCommand{
		Action: chat.MotionActionUpdate, SpeedPercent: intPtr(35),
	}, &definition)
	if len(speedOnly.Sections) != 2 || !sameDynamicDefinition(speedOnly, definition) {
		t.Fatalf("speed-only update changed phrase: before=%+v after=%+v", definition, speedOnly)
	}

	newVariation := 35
	collapsed := dynamicDefinitionFromCommand(&chat.MotionCommand{
		Action: chat.MotionActionUpdate, VariationPercent: &newVariation,
	}, &definition)
	if len(collapsed.Sections) != 0 || collapsed.VariationPercent != newVariation ||
		len(collapsed.Anchors) != len(definition.Sections[0].Anchors) {
		t.Fatalf("scalar correction did not collapse to the effective section: %+v", collapsed)
	}
}

func TestDynamicAutopilotSingleReplacementRefreshesMicroMotionOnly(t *testing.T) {
	current := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{
		CenterPercent: 50, SpanPercent: 38, SpanMinPercent: 20,
		SpanProfile: motion.DynamicSpanProfileWander, VariationPercent: 62,
		SegmentSeconds: 14,
	})
	center, span, floor, variation := 44, 42, 22, 70
	decision := mapDynamicAutopilotCommand(&chat.MotionCommand{
		Action: chat.MotionActionUpdate, CenterPercent: &center, SpanPercent: &span,
		SpanMinPercent: &floor, SpanProfile: chat.DynamicSpanProfileContrast,
		VariationPercent: &variation,
	}, modes.DecisionInput{CurrentDynamic: &current, CurrentSpeed: 58}, "", modes.TimingNormal, modes.VariabilityRestless)
	if decision.Hold || decision.Segment.Dynamic == nil {
		t.Fatalf("single replacement mapped to hold: %+v", decision)
	}
	next := decision.Segment.Dynamic
	if next.PhraseSeed == 0 || next.PhraseSeed == current.PhraseSeed {
		t.Fatalf("single replacement did not refresh micro-motion: %d -> %d",
			current.PhraseSeed, next.PhraseSeed)
	}

	speed := 64
	paceOnly := mapDynamicAutopilotCommand(&chat.MotionCommand{
		Action: chat.MotionActionUpdate, SpeedPercent: &speed,
	}, modes.DecisionInput{CurrentDynamic: next, CurrentSpeed: 58}, "", modes.TimingNormal, modes.VariabilityNormal)
	if paceOnly.Hold || paceOnly.Segment.Dynamic == nil || paceOnly.Segment.Dynamic.PhraseSeed != next.PhraseSeed {
		t.Fatalf("pace-only update changed or discarded single phrase seed: %+v", paceOnly)
	}

	copied := mapDynamicAutopilotCommand(&chat.MotionCommand{
		Action:        chat.MotionActionUpdate,
		CenterPercent: &next.CenterPercent, SpanPercent: &next.SpanPercent,
		SpanMinPercent: &next.SpanMinPercent, SpanProfile: next.SpanProfile,
		VariationPercent: &next.VariationPercent,
	}, modes.DecisionInput{CurrentDynamic: next, CurrentSpeed: speed}, "", modes.TimingNormal, modes.VariabilityNormal)
	if !copied.Hold {
		t.Fatalf("copied single geometry manufactured novelty instead of holding: %+v", copied)
	}
}

func TestAutopilotDecisionMessageFramesTheContract(t *testing.T) {
	message := chat.AutopilotDecisionMessage(chat.AutopilotContext{
		Style:            "balanced",
		SegmentIndex:     2,
		RecentPatternIDs: []string{"stroke", "pulse"},
		SpeedMinPercent:  20,
		SpeedMaxPercent:  80,
		LastSay:          "previous line",
		CurrentPatternID: "stroke",
		CurrentSpeed:     30,
		CurrentArea:      chat.AreaZoneBase,
		AreaFocusEnabled: true,
	})
	for _, want := range []string{
		"Autopilot motion decision 3",
		"balanced",
		"20-80%",
		"current catalog may omit recently played patterns",
		"Current motion: a recently played catalog pattern at 30% speed in area \"base\"",
		"Area changes available now: tip, shaft, full",
		"Suggested spatial contrast for this stretch:",
		"omit area to deliberately keep \"base\"",
		"Never use action \"start\" or \"stop\"",
		"Set next to soon, normal, or later",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("decision message missing %q:\n%s", want, message)
		}
	}
	if strings.Contains(message, "stroke, pulse") || strings.Contains(message, `pattern "stroke"`) {
		t.Fatalf("temporarily unavailable pattern IDs leaked into the motion prompt:\n%s", message)
	}
}

func TestAutopilotDecisionMessageOffersFocusedAlternativesFromFull(t *testing.T) {
	message := chat.AutopilotDecisionMessage(chat.AutopilotContext{
		CurrentPatternID: "stroke",
		CurrentSpeed:     30,
		CurrentArea:      chat.AreaZoneFull,
		AreaFocusEnabled: true,
	})
	if !strings.Contains(message, "Area changes available now: tip, shaft, base") ||
		strings.Contains(message, "Area changes available now: tip, shaft, base, full") {
		t.Fatalf("full-area alternatives are not explicit:\n%s", message)
	}
}

func intPtr(value int) *int { return &value }

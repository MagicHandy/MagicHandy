package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

type automaticEdgeTestProvider struct {
	scriptedLLMProvider
	action  string
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *automaticEdgeTestProvider) StreamChat(_ context.Context, req llm.ChatRequest, _ func(string) error) (string, error) {
	schema := string(req.JSONSchema)
	switch {
	case strings.Contains(schema, `"edge_action"`):
		if p.entered != nil {
			p.once.Do(func() { close(p.entered); <-p.release })
		}
		return `{"edge_action":"` + p.action + `"}`, nil
	case strings.Contains(schema, `"hold_seconds"`):
		return `{"hold_seconds":60,"resume_speed_percent":24,"resume_style":"gentle"}`, nil
	case strings.Contains(schema, `"gentler"`):
		return `{"gentler":16,"faster":23}`, nil
	default:
		return `{"intent":"Continue","motion":{"action":"none"},"next":"normal","variability":"settled","next_check_seconds":10}`, nil
	}
}

func TestAutopilotCannotApplyAButtonAfterPermissionChanges(t *testing.T) {
	p := &automaticEdgeTestProvider{action: chat.EdgePause, entered: make(chan struct{}), release: make(chan struct{})}
	fake := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{LLMProvider: p, Transport: fake, MotionTransport: fake, MotionSimulated: true})
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
		c.LLM.LlamaCPPContextSize, c.LLM.MaxOutputTokens = 65536, 1024
		return c
	})
	var release sync.Once
	unblock := func() { release.Do(func() { close(p.release) }) }
	defer unblock()
	startAutopilotEdgeFixture(t, s, true)
	select {
	case <-p.entered:
	case <-time.After(4 * time.Second):
		t.Fatal("planner did not receive opted-in control")
	}
	cfg, _ := s.store.Snapshot()
	cfg.Autopilot.AllowEdgeControls = false
	body, err := json.Marshal(cfg.Autopilot)
	if err != nil {
		t.Fatal(err)
	}
	response := personalizationRequest(t, s, http.MethodPut, "/api/modes/autopilot/preferences", string(body))
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	unblock()
	s.modes.Stop("fixture_complete")
	state := s.currentMotionEngine().Snapshot()
	if state.StillHold || state.Paused || !state.Running {
		t.Fatal("revoked proposal changed motion", state.Target)
	}
	stopMotion(t, s)
}

func TestAdvancedPauseAliasesPreserveTerminalStop(t *testing.T) {
	s := newTestServer(t)
	if res := personalizationRequest(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":70}`); res.Code != 200 {
		t.Fatal(res.Body.String())
	}
	cfg, _ := s.store.Snapshot()
	cfg.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
	for _, word := range []string{"Pause", "pause motion now", "pausa", "暂停", "一時停止"} {
		if !isChatStopMessage(word) || !s.usesReversibleChatPause(cfg, chatStreamRequest{Message: word}) {
			t.Fatal(word)
		}
	}
	for _, word := range []string{"Stop", "Emergency stop", "stop everything now", "停止"} {
		if !isChatStopMessage(word) || s.usesReversibleChatPause(cfg, chatStreamRequest{Message: word}) {
			t.Fatal(word)
		}
	}
	stopMotion(t, s)
}

func startAutopilotEdgeFixture(t *testing.T, s *Server, enabled bool) {
	t.Helper()
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.Autopilot.AllowEdgeControls = enabled
		c.Autopilot.SpeechCadence = config.AutopilotSpeechOff
		c.Autopilot.MotionCadence = config.AutopilotMotionCustom
		c.Autopilot.MotionMinSeconds, c.Autopilot.MotionMaxSeconds = 8, 8
		c.Motion.SpeedMinPercent, c.Motion.SpeedMaxPercent = 1, 100
		return c
	})
	for _, step := range []struct{ path, body string }{{"/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":70}`}, {"/api/modes/start", `{"mode":"autopilot"}`}} {
		resp := personalizationRequest(t, s, http.MethodPost, step.path, step.body)
		if resp.Code != 200 {
			t.Fatal(resp.Body.String())
		}
	}
}

func awaitAutopilotEdge(t *testing.T, s *Server, action string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		state := s.currentMotionEngine().Snapshot()
		held := s.modes.Status().EdgeHold
		if (action == chat.EdgeNow && held != nil && held.Active && state.Running && state.Target.Source == "edge") || (action == chat.EdgePause && state.StillHold && state.Paused && !state.Running) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("autopilot did not apply %s: mode=%+v engine=%+v", action, s.modes.Status(), s.currentMotionEngine().Snapshot().Target)
}

func TestAutopilotEdgeChoiceUsesRunningButtonPath(t *testing.T) {
	for _, action := range []string{chat.EdgeNow, chat.EdgePause} {
		t.Run(action, func(t *testing.T) {
			fake := transport.NewFake()
			s := newTestServerWithRuntime(t, Runtime{LLMProvider: &automaticEdgeTestProvider{action: action}, Transport: fake, MotionTransport: fake, MotionSimulated: true})
			saveSettings(t, s.store, func(c config.Settings) config.Settings {
				c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
				c.LLM.LlamaCPPContextSize, c.LLM.MaxOutputTokens = 65536, 1024
				return c
			})
			startAutopilotEdgeFixture(t, s, true)
			awaitAutopilotEdge(t, s, action, 15*time.Second)
			session, _ := s.chatLog.ActiveSessionIDContext(t.Context())
			if obs, err := s.chatLog.LatestEdge(t.Context(), session); err != nil || obs != nil {
				t.Fatal("autonomous choice became human evidence", obs, err)
			}
			if err := s.applyAutopilotEdge(t.Context(), action, "obsolete-plan", 0); err != modes.ErrEdgeChanged {
				t.Fatal("accepted stale choice", err)
			}
			stopMotion(t, s)
		})
	}
}

// Autopilot is offered an Edge control only when the parsed answer and the
// application would both accept it. Edge now also needs a planner that can
// choose the hold's return; the Decisions planner cannot, so it gets Pause only.
func TestAutopilotEdgeOfferedOnlyWhenApplicable(t *testing.T) {
	s := newTestServer(t)
	post := personalizationRequest(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":70}`)
	if post.Code != 200 {
		t.Fatal(post.Body.String())
	}
	defer stopMotion(t, s)
	base, _ := s.store.Snapshot()
	base.Autopilot.AllowEdgeControls = true
	hosted := config.ModelConnection{ID: "hosted", Name: "Hosted", Provider: config.LLMProviderOpenRouter, Model: "hosted-model"}
	studio := config.ModelConnection{ID: "studio", Name: "Studio", Provider: config.LLMProviderCompatible, Model: "small", CapabilityLevel: config.ModelCapabilityIntermediate}
	for _, row := range []struct {
		name       string
		edit       func(*config.Settings)
		now, pause bool
	}{
		{"advanced local model", func(c *config.Settings) { c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced }, true, true},
		{"simple local model", func(c *config.Settings) { c.LLM.LocalCapabilityLevel = config.ModelCapabilitySimple }, false, false},
		{"hosted conversation with a simple local planner", func(c *config.Settings) {
			c.LLM.Connections, c.LLM.ConversationConnectionID = []config.ModelConnection{hosted}, hosted.ID
			c.LLM.MotionPlanner.Provider = config.MotionPlannerLocal
		}, false, false},
		{"simple conversation with a ChatGPT planner", func(c *config.Settings) {
			c.LLM.MotionPlanner.Provider, c.LLM.MotionPlanner.Model = config.MotionPlannerChatGPT, "planner-model"
		}, true, true},
		{"intermediate planner connection", func(c *config.Settings) {
			c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
			c.LLM.Connections = []config.ModelConnection{studio}
			c.LLM.MotionPlanner.Provider, c.LLM.MotionPlanner.ConnectionID = "connection", studio.ID
		}, false, false},
		// The Decisions service is advanced whatever the conversation model
		// is, so a simple local chat model must not withhold its Pause.
		{"Decisions planner with a simple conversation model", func(c *config.Settings) {
			c.LLM.LocalCapabilityLevel = config.ModelCapabilitySimple
			c.LLM.MotionPlanner.Provider = config.MotionPlannerDecisions
		}, false, true},
		{"Decisions planner with an advanced conversation model", func(c *config.Settings) {
			c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
			c.LLM.MotionPlanner.Provider = config.MotionPlannerDecisions
		}, false, true},
		{"Decisions planner not opted in", func(c *config.Settings) {
			c.LLM.MotionPlanner.Provider = config.MotionPlannerDecisions
			c.Autopilot.AllowEdgeControls = false
		}, false, false},
		{"not opted in", func(c *config.Settings) {
			c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
			c.Autopilot.AllowEdgeControls = false
		}, false, false},
		{"motion generation off", func(c *config.Settings) {
			c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
			c.LLM.MotionGenerationMode = config.LLMMotionModeOff
		}, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			cfg := base
			cfg.LLM.Connections = nil
			row.edit(&cfg)
			plan := s.autopilotEdgePlan(cfg)
			if (plan != "") != (row.now || row.pause) {
				t.Fatalf("offered plan %q, want controls now=%t pause=%t", plan, row.now, row.pause)
			}
			offered := map[string]bool{}
			for _, choice := range autopilotEdgeChoices(autopilotEdgeControlsFor(cfg)) {
				offered[choice.Value] = true
			}
			for action, want := range map[string]bool{chat.EdgeNow: row.now, chat.EdgePause: row.pause} {
				if offered[action] != want {
					t.Errorf("%s offered=%t, want %t", action, offered[action], want)
				}
				_, err := mapAutopilotEdgeResponse(chat.AutopilotResponse{EdgeAction: action, EdgePlanID: "plan"}, cfg)
				if (err == nil) != want {
					t.Errorf("%s accepted=%t, want %t (%v)", action, err == nil, want, err)
				}
			}
		})
	}
}

func TestAutonomousEdgeDefaultsOffAndRequiresAdvanced(t *testing.T) {
	s := newTestServer(t)
	post := personalizationRequest(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":70}`)
	if post.Code != 200 {
		t.Fatal(post.Body.String())
	}
	cfg, _ := s.store.Snapshot()
	cfg.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
	if cfg.Autopilot.AllowEdgeControls || s.autopilotEdgePlan(cfg) != "" {
		t.Fatal("automatic Edge enabled by default")
	}
	cfg.Autopilot.AllowEdgeControls = true
	if s.autopilotEdgePlan(cfg) == "" {
		t.Fatal("missing opted-in button")
	}
	for _, tier := range []string{config.ModelCapabilitySimple, config.ModelCapabilityIntermediate, config.ModelCapabilityAdvancedNoReasoning} {
		cfg.LLM.LocalCapabilityLevel = tier
		if s.autopilotEdgePlan(cfg) != "" {
			t.Fatal("wrong planning capability", tier)
		}
	}
	stopMotion(t, s)
	cfg.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
	if s.autopilotEdgePlan(cfg) != "" {
		t.Fatal("stopped engine offered autonomous buttons")
	}
}

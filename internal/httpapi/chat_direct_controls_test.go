package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/estim"
	"github.com/mapledaemon/MagicHandy/internal/handyble"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func TestExactChatPauseInterruptsAReplyAndRetainsTheResumeTarget(t *testing.T) {
	provider := &stubbornLLMProvider{started: make(chan struct{}), release: make(chan struct{})}
	fake := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{Transport: fake, MotionTransport: fake, LLMProvider: provider})
	var once sync.Once
	unblock := func() { once.Do(func() { close(provider.release) }) }
	defer unblock()
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
		c.LLM.LlamaCPPContextSize, c.LLM.MaxOutputTokens = 65536, 1024
		return c
	})
	callMotion(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":42}`)
	request := func(body string, epoch string, controller bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/chat/stream", strings.NewReader(body))
		if controller {
			r = withController(r)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(stopSequenceHeader, epoch)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct {
		body, epoch string
		controller  bool
	}{
		{`{"message":"Pause","session_id":"old"}`, "0", true},
		{`{"message":"Pause"}`, "5", true},
		{`{"message":"Pause"}`, "0", false},
	} {
		if res := request(tc.body, tc.epoch, tc.controller); res.Code == http.StatusOK || !s.currentMotionEngine().Snapshot().Running {
			t.Fatal("unadmitted Pause changed the running session", res.Code)
		}
	}
	older := make(chan *httptest.ResponseRecorder, 1)
	go func() { older <- request(`{"message":"Pause if you think a break would help."}`, "0", true) }()
	select {
	case <-provider.started:
	case <-time.After(3 * time.Second):
		t.Fatal("conditional Pause did not reach the model")
	}
	actionsBefore := len(fake.Commands())
	for i := 0; i < 2; i++ {
		ack := request(`{"message":"Pause"}`, "0", true)
		assertDirectPauseReceipt(t, ack)
		if !s.currentMotionEngine().Snapshot().StillHold || s.stopSequence.Load() != 0 {
			t.Fatal("direct Pause did not retain the paused session")
		}
	}
	stops := 0
	for _, command := range fake.Commands()[actionsBefore:] {
		if command.Kind == transport.CommandKindStop {
			stops++
		}
	}
	if stops != 1 {
		t.Fatalf("two Pause requests issued %d transport Stops", stops)
	}
	unblock()
	select {
	case res := <-older:
		if strings.Contains(res.Body.String(), `"ok":true`) || !s.currentMotionEngine().Snapshot().StillHold {
			t.Fatal("an interrupted model reply disturbed Pause", res.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("superseded reply did not finish")
	}
	if res := personalizationRequest(t, s, http.MethodPost, "/api/motion/edge/resume?style=still", "{}"); res.Code != http.StatusOK || s.currentMotionEngine().Snapshot().Target.SpeedPercent != 42 {
		t.Fatal("explicit resume lost the 42% target", res.Body.String())
	}
}

func assertDirectPauseReceipt(t *testing.T, ack *httptest.ResponseRecorder) {
	t.Helper()
	body := ack.Body.String()
	if ack.Code != http.StatusOK || !strings.Contains(body, `"state":"deterministic_pause"`) ||
		!strings.Contains(body, `"action":"hold_still"`) || !strings.Contains(body, `"ok":true`) {
		t.Fatal("missing direct Pause acknowledgement", ack.Code, body)
	}
}

func TestChatStopReachesPreparedHandyOutsideTheRunningEngine(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		calls         int
	}{
		{"direct", "Emergency stop", 0},
		{"model", "Call it a night and shut everything down for me.", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := handyble.NewSimulatedConnector()
			p := &scriptedLLMProvider{responses: []string{`{"reply":"Ending this session.","motion":{"action":"stop"}}`}}
			s := newTestServerWithRuntime(t, Runtime{NativeBluetoothConnector: c, CoyoteConnector: estim.NewSimulatedConnector(), LLMProvider: p})
			saveSettings(t, s.store, func(cfg config.Settings) config.Settings {
				cfg.Device.HSPDispatchOwner = config.DispatchOwnerNativeBluetooth
				cfg.Device = cfg.Device.WithPlaybackOutput(config.DeviceOutputHandyCoyote).WithPlaybackDevices([]string{config.DeviceOutputCoyote})
				cfg.Estim.SafetyAcknowledged = true
				cfg.LLM.MotionGenerationMode = config.LLMMotionModePattern
				return cfg
			})
			if w := nativeRequest(t, s, "connect", true); w.Code != http.StatusOK {
				t.Fatal(w.Body.String())
			}
			connectCoyote(t, s)
			engine, _, err := s.motionEngineForStart()
			if err != nil {
				t.Fatal(err)
			}
			cfg, _ := s.store.Snapshot()
			if _, err := engine.Start(t.Context(), motion.MotionTarget{PatternID: motion.PatternStroke, SpeedPercent: 30}, cfg.Motion); err != nil {
				t.Fatal(err)
			}
			before := len(c.LastLink().Writes())
			body := postChatStream(t, s, `{"message":"`+tc.message+`"}`)
			writes := c.LastLink().Writes()
			if !strings.Contains(body, `"ok":true`) || strings.Contains(body, "event: error") || s.stopSequence.Load() != 1 || p.callCount() != tc.calls || engine.Snapshot().Running {
				t.Fatal("global Stop was not acknowledged through chat", body)
			}
			if len(writes) <= before || !bytes.Contains(writes[len(writes)-1], []byte{0xda, 0x2c, 0x00}) {
				t.Fatal("chat Stop missed the prepared native Handy")
			}
		})
	}
}

func TestChatStopReportsMissingDeviceAcknowledgement(t *testing.T) {
	owner := &retiredStopOwner{transport.NewFake()}
	s := newTestServerWithRuntime(t, Runtime{Transport: owner, MotionTransport: owner})
	callMotion(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":30}`)
	result := postChatStream(t, s, `{"message":"stop"}`)
	if !strings.Contains(result, `"ok":false`) || !strings.Contains(result, "unconfirmed") || s.currentMotionEngine().Snapshot().Running {
		t.Fatal("unconfirmed device Stop was reported as successful", result)
	}
}

func TestModelStopInsideEdgeReportsItsOwnGlobalStop(t *testing.T) {
	p := &scriptedLLMProvider{responses: []string{
		`{"edge":{"choice":"stop","pace":0,"future":"none","next_pace":0,"quote":""},"response":{"reply":"Ending the session.","motion":{"action":"stop"}}}`,
	}}
	s, _ := newEdgeButtonFixture(t, p, config.ModelCapabilitySimple, "conversation")
	saveSettings(t, s.store, func(c config.Settings) config.Settings {
		c.LLM.LocalCapabilityLevel = config.ModelCapabilityAdvanced
		c.LLM.MotionGenerationMode = config.LLMMotionModeDynamic
		return c
	})
	ack := postChatStream(t, s, `{"message":"Please end the entire session for me."}`)
	if p.callCount() != 1 || !strings.Contains(ack, `"ok":true`) || strings.Contains(ack, "event: error") || !strings.Contains(ack, `"action":"stop"`) ||
		s.stopSequence.Load() != 1 || s.modes.Status().EdgeHold != nil || s.currentMotionEngine().Snapshot().Running {
		t.Fatal("the scoped Stop lost its receipt or its device effects", ack)
	}
}

func TestSupersededModelStopCannotInterruptFreshPlayback(t *testing.T) {
	fake := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{Transport: fake, MotionTransport: fake})
	callMotion(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":30}`)
	stale, retire := context.WithCancel(t.Context())
	retire()
	sequence := s.stopSequence.Load()
	dispatch, err := s.dispatchChatMotionAt(stale, &chat.MotionCommand{Action: chat.MotionActionStop}, &sequence)
	if err == nil || dispatch.Applied || !s.currentMotionEngine().Snapshot().Running || s.stopSequence.Load() != sequence {
		t.Fatal("a canceled model proposal crossed into a live session", dispatch, err)
	}
}

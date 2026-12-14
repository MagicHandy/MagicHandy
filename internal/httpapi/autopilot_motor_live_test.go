//go:build liveeval && magichandy_labs

package httpapi

import (
	"context"
	"encoding/json"
	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type matrixMotorRecorder struct {
	llm.Provider
	t     *testing.T
	calls atomic.Int32
}

func (c *matrixMotorRecorder) StreamChat(ctx context.Context, in llm.ChatRequest, emit func(string) error) (string, error) {
	n := c.calls.Add(1)
	for _, m := range in.Messages {
		if strings.Contains(m.Content, "last positive motor command has stayed unchanged") {
			c.t.Logf("decision=%d included linked motor hold feedback", n)
			break
		}
	}
	start := time.Now()
	raw, err := c.Provider.StreamChat(ctx, in, emit)
	c.t.Logf("decision=%d elapsed=%dms failed=%t canceled=%t limit=%d bytes=%d", n, time.Since(start).Milliseconds(), err != nil, ctx.Err() != nil, in.StructuredOutputByteLimit, len(raw))
	return raw, err
}

// Real scheduler, simulated Intiface server. No device address can be
// supplied. Poll more often than one command interval and copy every
// numbered write out of the bounded diagnostic ring.
type capturedMotorWrite struct {
	MS      int64                          `json:"ms"`
	Command uint64                         `json:"command"`
	Motors  []transport.VibratorMotorLevel `json:"motors"`
}

func TestLiveAutopilotMotors(t *testing.T) {
	d := matrixDirectory(t)
	hosted := os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") == "chatgpt"
	var p llm.Provider
	var model string
	variants := []string{"ready", "ready-v2", "resume"}
	if hosted {
		if os.Getenv("MAGICHANDY_HOSTED_DATA_DIR") == "" {
			t.Fatal("choose the signed-in profile explicitly")
		}
		p, model, _ = timingLiveProvider(t)
		variants = []string{"ready"}
		if os.Getenv("MAGICHANDY_AUTOPILOT_EXTENDED") == "1" {
			variants = []string{"ready", "ready-v2", "resume"}
		}
	} else {
		profile := matrixProfile(t)
		p, model = profile.provider, profile.settings.Model
	}
	duration := time.Minute
	if os.Getenv("MAGICHANDY_AUTOPILOT_LONG") == "1" {
		duration = 10 * time.Minute
	}
	for _, scenario := range variants {
		t.Run(scenario, func(t *testing.T) {
			s, capture, start := setupMotorTrial(t, p, model, scenario, hosted)
			runMotorTrial(t, s, capture, model, scenario, d, duration, start)
		})
	}
}

func setupMotorTrial(t *testing.T, p llm.Provider, model, scenario string, hosted bool) (*Server, *matrixMotorRecorder, func()) {
	playing := []string{config.DeviceVibrator}
	linked := os.Getenv("MAGICHANDY_AUTOPILOT_LINKED") == "1"
	if linked {
		playing = []string{config.DeviceOutputHandy, config.DeviceVibrator}
	}
	s := newVibratorTestServer(t, playing...)
	capture := &matrixMotorRecorder{Provider: p, t: t}
	s.llm.provider = capture
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.Motion.SpeedMinPercent = 1
		x.Motion.SpeedMaxPercent = 42
		if linked {
			x.Device.HSPDispatchOwner = config.DispatchOwnerIntiface
		}
		x.Vibration.Follow = "depth"
		x.Vibration.DepthEnd = "tip"
		x.Vibration.CeilingPercent = 40
		x.Vibration.MinimumPercent = 0
		x.LLM.Connections = []config.ModelConnection{{ID: "review-cloud", Name: "Review ChatGPT", Provider: config.LLMProviderChatGPT, Model: model, ReasoningEffort: "low"}}
		x.LLM.ConversationConnectionID = "review-cloud"
		if !hosted {
			x.LLM.ConversationConnectionID = "local"
			x.LLM.Connections = nil
			x.LLM.Provider = config.LLMProviderLlamaCPP
			if os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") == "ollama" {
				x.LLM.Provider = config.LLMProviderOllama
			}
			x.LLM.LlamaCPPMode = config.LlamaCPPModeManaged
			x.LLM.LocalCapabilityLevel = config.ModelCapabilityIntermediate
			x.LLM.Model = model
		}
		x.LLM.MotionGenerationMode = config.LLMMotionModeLayered
		if strings.Contains(scenario, "v2") {
			x.LLM.MotionGenerationMode = config.LLMMotionModeCreativeV2
		}
		x.LLM.LlamaCPPContextSize = 32768
		x.LLM.MaxOutputTokens = 512
		x.LLM.ReasoningMode = "off"
		x.LLM.MotionPlanner.Provider = "conversation"
		x.LLM.MotionPlanner.ContextPolicy = "conversation"
		x.Autopilot.MotionChangeLevel = 8
		x.Autopilot.IntermediatePlanning = true
		x.Autopilot.SpeechCadence = "off"
		x.Autopilot.SpeechMotionAuthority = "full_motion"
		return x
	})
	connectVibrator(t, s)
	call := func(path, body string) {
		code, _ := vibratorRequest(t, s, path, body, true, stopSequenceHeader, strconv.FormatUint(s.stopSequence.Load(), 10))
		if code != 200 {
			t.Fatalf("post %s returned %d", path, code)
		}
	}
	if linked {
		call("/api/transport/intiface/connect", "{}")
		call("/api/transport/intiface/select", `{"device_index":0,"actuator_index":0}`)
	}
	if !strings.Contains(scenario, "ready") {
		for _, reason := range []string{"controller_heartbeat_expired", "controller_takeover"} {
			if _, err := s.emergencyStop(t.Context(), reason); err != nil {
				t.Fatal(err)
			}
		}
	}
	if strings.Contains(scenario, "resume") {
		call("/api/transport/intiface/vibrator/resume", "{}")
	}
	return s, capture, func() { call("/api/modes/start", soloStart) }
}

func traceMotorPlans(t *testing.T, s *Server, begin time.Time, last uint64, waits int) (uint64, int) {
	for _, r := range s.traces.Rows() {
		if r.Sequence > last && r.Planner != nil {
			note := "other"
			if r.Reason == "start_waiting_for_model" {
				waits++
			}
			for _, candidate := range []string{"model chose continuity", "vibrator is not ready", "vibration is unavailable", "conflict", "no active", "context", "timed out", "rejected", "schema", "unavailable", "authorization"} {
				if strings.Contains(r.Planner.Note, candidate) {
					note = candidate
					break
				}
			}
			t.Logf("%dms event=%s failureCount=%d reason=%s", time.Since(begin).Milliseconds(), r.Reason, s.modes.Status().PlanningFailures, note)
		}
		last = max(last, r.Sequence)
	}
	return last, waits
}

func collectMotorWrites(t *testing.T, v *transport.IntifaceVibrator, begin time.Time, levels []capturedMotorWrite, lastWrite uint64) ([]capturedMotorWrite, uint64) {
	evs, _ := v.Events()
	for _, ev := range evs {
		if ev.Kind == "scalar_written" && ev.Command > lastWrite && len(ev.Levels) > 0 {
			if lastWrite > 0 && ev.Command != lastWrite+1 {
				t.Errorf("motor write gap %d -> %d", lastWrite, ev.Command)
			}
			stamp, _ := time.Parse(time.RFC3339Nano, ev.At)
			levels = append(levels, capturedMotorWrite{stamp.Sub(begin).Milliseconds(), ev.Command, ev.Levels})
			lastWrite = ev.Command
		}
	}
	return levels, lastWrite
}

func runMotorTrial(t *testing.T, s *Server, capture *matrixMotorRecorder, model, scenario, d string, duration time.Duration, start func()) {
	v, _ := s.currentVibrator()
	var atlas []motion.Review
	saveReview := func(tag string) {
		e := s.currentMotionEngine()
		if e == nil || !e.Snapshot().Running {
			return
		}
		target := e.Snapshot().Target
		cfg, _ := s.store.Snapshot()
		out := motion.ReviewMotionOutput(target, cfg.EffectiveMotion())
		out.ID = os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") + "-" + tag
		out.Name = out.ID
		out.Group = "llm-output"
		out.Model = model
		if out.Error != "" {
			t.Error("review: " + out.Error)
		}
		atlas = append(atlas, out)
	}
	begin := time.Now()
	defer func() { writeMatrix(t, d, scenario+"-atlas", map[string]any{"entries": atlas}) }()
	if scenario == "resume" && (v.Status().Suspended || v.Status().LevelPercent != 0 || s.modes.Status().Active) {
		t.Fatal("resume must be idle")
	}
	start()
	var activeAt time.Time
	var levels []capturedMotorWrite
	var lastWrite uint64
	var idx int
	lastPhase := ""
	var changes []map[string]any
	var last uint64
	waits := 0
	for time.Since(begin) < duration {
		time.Sleep(50 * time.Millisecond)
		status := s.modes.Status()
		last, waits = traceMotorPlans(t, s, begin, last, waits)
		if waits >= 2 || status.PlanningFailures >= 2 {
			break
		}
		if e := s.currentMotionEngine(); e != nil && e.Snapshot().Running {
			if activeAt.IsZero() {
				activeAt = time.Now()
			}
			st := e.Snapshot()
			levels, lastWrite = collectMotorWrites(t, v, begin, levels, lastWrite)
			spec, _ := json.Marshal(st.Target.Vibration)
			if (status.SegmentIndex > 0 && status.SegmentIndex != idx) || string(spec) != lastPhase {
				idx = status.SegmentIndex
				lastPhase = string(spec)
				changes = append(changes, map[string]any{"ms": time.Since(begin).Milliseconds(), "idx": idx, "spec": st.Target.Vibration, "source": status.DecisionSource, "previous_write_age_ms": v.Status().PositiveWriteAgeMS})
				saveReview(scenario + "-" + strconv.Itoa(len(changes)))
			}

		}
		if time.Since(begin) > 30*time.Second && activeAt.IsZero() {
			break
		}
	}
	finishMotorTrial(t, s, levels, changes, capture, model, scenario, d, waits)
}

func finishMotorTrial(t *testing.T, s *Server, levels []capturedMotorWrite, changes []map[string]any, capture *matrixMotorRecorder, model, scenario, d string, waits int) {
	v, _ := s.currentVibrator()
	status := s.modes.Status()
	running := s.currentMotionEngine() != nil && s.currentMotionEngine().Snapshot().Running
	high, nonzero := 0.0, 0
	for _, level := range levels {
		for _, motor := range level.Motors {
			if motor.Percent > 0 {
				nonzero++
			}
			high = max(high, motor.Percent)
		}
	}
	t.Logf("writes=%d peak=%.2f", len(levels), high)
	if !running || nonzero == 0 || high > 40.01 || waits >= 2 || status.PlanningFailures > 0 {
		t.Error("missing motion or exceeded ceiling")
	}
	if _, err := s.emergencyStop(t.Context(), "done"); err != nil {
		t.Fatal(err)
	}
	if s.modes.Status().Active || v.Status().LevelPercent != 0 || !v.Status().Suspended {
		t.Fatal("failed to stop simulated output")
	}
	events, dropped := v.Events()
	boundary := dropped + uint64(len(events))
	time.Sleep(300 * time.Millisecond)
	afterStop, lost := v.Events()
	if lost > boundary {
		t.Fatal("missing Stop history")
	}
	for i, event := range afterStop {
		if lost+uint64(i) >= boundary && event.Kind == "scalar_written" {
			t.Fatalf("late motor command %d after Stop: %v", event.Command, event.Levels)
		}
	}
	writeMatrix(t, d, scenario, map[string]any{"changes": changes, "levels": levels, "scenario": scenario, "model": model, "peak_command_percent": high, "failures": status.PlanningFailures, "final_stop": true, "calls": capture.calls.Load()})
}

// Isolate first-turn admission from the scheduler, lookahead and physical
// dispatch. The simulated server remains idle for all nine proposals.
func TestLiveAutopilotLinkedStarts(t *testing.T) {
	d := matrixDirectory(t)
	if os.Getenv("MAGICHANDY_AUTOPILOT_PROFILE") != "chatgpt" || os.Getenv("MAGICHANDY_HOSTED_DATA_DIR") == "" {
		t.Skip("requires a hosted test profile")
	}
	t.Setenv("MAGICHANDY_AUTOPILOT_LINKED", "1")
	p, model, _ := timingLiveProvider(t)
	s, _, _ := setupMotorTrial(t, p, model, "ready", true)
	cfg, _ := s.store.Snapshot()
	var rows []trialRow
	var atlas []motion.Review
	defer func() {
		writeMatrix(t, d, "starts", rows)
		writeMatrix(t, d, "starts-atlas", map[string]any{"entries": atlas})
	}()
	for i := range 9 {
		input := modes.DecisionInput{SpeedMinPercent: 1, SpeedMaxPercent: 42, Style: "balanced", SegmentIndex: 1, MotionChangeLevel: 8, SessionTracking: true}
		row := trialRow{ID: "start/" + strconv.Itoa(i), Device: "linked", Mode: "layered"}
		begin := time.Now()
		result, err := s.autopilotModelTurn(t.Context(), input, chat.AutopilotKindMotion)
		if err == nil {
			_, err = s.mapAutopilotResponse(result, input)
		}
		row.MS = time.Since(begin).Milliseconds()
		if err != nil {
			row.Error = matrixFailure(err)
		} else if result.Motion == nil || result.Motion.Layered == nil || result.Motion.Vibration == nil {
			row.Error = "missing linked start"
		} else {
			row.After = *result.Motion.Layered
			row.Vibration = result.Motion.Vibration
			r := motion.ReviewMotionOutput(motion.MotionTarget{Source: "autopilot", Flow: &row.After, SpeedPercent: row.After.SpeedPercent}, cfg.EffectiveMotion())
			r.ID, r.Name = row.ID, row.ID
			row.Error = r.Error
			atlas = append(atlas, r)
		}
		row.Pass = row.Error == ""
		rows = append(rows, row)
		if !row.Pass {
			t.Errorf("rejected %s: %s", row.ID, row.Error)
		}
	}
}

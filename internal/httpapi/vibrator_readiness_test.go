package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func soloPlanningServer(t *testing.T, responses ...string) (*Server, *scriptedLLMProvider) {
	t.Helper()
	s := newVibratorTestServer(t, config.DeviceVibrator)
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.Motion.SpeedMinPercent, x.Motion.SpeedMaxPercent = 1, 42
		x.Vibration.Follow, x.Vibration.DepthEnd = "depth", "tip"
		x.LLM.LocalCapabilityLevel = config.ModelCapabilityIntermediate
		x.LLM.MotionGenerationMode = config.LLMMotionModeLayered
		x.LLM.LlamaCPPContextSize, x.LLM.MaxOutputTokens = 32768, 512
		x.Autopilot.IntermediatePlanning = true
		return x
	})
	p := &scriptedLLMProvider{responses: responses}
	s.llm.provider = p
	return s, p
}

const soloStart = `{"mode":"autopilot"}`
const goodSoloPlan = `{"basis":"Start a steady rhythm.","edits":{"controls":{"speed_percent":30}},"reply":"Ready."}`

func assertSoloBlocked(t *testing.T, s *Server, p *scriptedLLMProvider, want string) {
	t.Helper()
	if got := s.intifaceSnapshot().SoloVibratorBlock; got != want {
		t.Fatalf("block = %q want %q", got, want)
	}
	for _, body := range []string{soloStart, `{"mode":"freestyle"}`} {
		if code, _ := vibratorRequest(t, s, "/api/modes/start", body, true); code != http.StatusConflict {
			t.Fatalf("block %s: %d", want, code)
		}
	}
	if _, _, err := s.motionEngineForStart(); err == nil {
		t.Fatal("ordinary start accepted silent output")
	}
	if decision, err := s.autopilotDecide(t.Context(), modes.DecisionInput{}); err != nil || !decision.Hold || !decision.Abstain {
		t.Fatal("preparation ignored mute")
	}
	if s.modes.Status().Active || p.callCount() != 0 {
		t.Fatal("blocked start scheduled a retry")
	}
	if f := s.lastPlanningFailure(t.Context()); f == nil || f.Reason != want || f.Attempts != 0 {
		t.Fatalf("diagnostic: %+v", f)
	}
}

func TestSoloVibratorAdmissionBeforePlanning(t *testing.T) {
	s, p := soloPlanningServer(t, goodSoloPlan)

	assertSoloBlocked(t, s, p, "not_connected")
	if code, _ := vibratorRequest(t, s, "/api/transport/intiface/connect", `{"device":"vibrator"}`, true); code != 200 {
		t.Fatal(code)
	}
	assertSoloBlocked(t, s, p, "not_selected")
	if code, _ := vibratorRequest(t, s, "/api/transport/intiface/vibrator/select", simulatedVibratorIndex, true); code != 200 {
		t.Fatal(code)
	}
	v, _ := s.currentVibrator()
	settings, _ := s.store.Snapshot()
	cfg := vibratorConfig(settings)
	for _, limit := range []float64{0, .01} {
		cfg.Ceiling = limit
		v.Configure(cfg)
		if limit == 0 {
			assertSoloBlocked(t, s, p, "max_zero")
		} else {
			assertSoloBlocked(t, s, p, "below_motor_step")
		}
	}
}

func TestSoloVibratorResumeAfterControllerLoss(t *testing.T) {
	s, p := soloPlanningServer(t, goodSoloPlan)
	connectVibrator(t, s)
	v, _ := s.currentVibrator()
	for _, reason := range []string{"controller_heartbeat_expired", "controller_takeover"} {
		if _, err := s.emergencyStop(t.Context(), reason); err != nil {
			t.Fatal(err)
		}
	}
	assertSoloBlocked(t, s, p, "stopped")
	seq := strconv.FormatUint(s.stopSequence.Load(), 10)
	if code, _ := vibratorRequest(t, s, "/api/transport/intiface/vibrator/test", "{}", true, stopSequenceHeader, seq); code != 200 {
		t.Fatal(code)
	}
	waitSolo(t, func() bool { return v.Status().LevelPercent > 0 })
	waitSolo(t, func() bool { return !v.Status().Testing })
	assertSoloBlocked(t, s, p, "stopped")
	if code, _ := vibratorRequest(t, s, "/api/transport/intiface/vibrator/resume", "{}", true, stopSequenceHeader, seq); code != 200 {
		t.Fatal(code)
	}
	if s.modes.Status().Active || v.Status().LevelPercent != 0 || v.Status().Suspended || p.callCount() != 0 {
		t.Fatal("resume alone started a retry")
	}
	if code, _ := vibratorRequest(t, s, "/api/modes/start", soloStart, true); code != 200 {
		t.Fatal(code)
	}
	waitSolo(t, func() bool { return v.Status().LevelPercent > 0 })
	if p.callCount() != 1 {
		t.Fatal("unexpected planning attempts")
	}
	if _, err := s.emergencyStop(t.Context(), "done"); err != nil {
		t.Fatal(err)
	}
	if !v.Status().Suspended || v.Status().LevelPercent != 0 {
		t.Fatal("Stop failed")
	}
}

func waitSolo(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for simulator state")
}

func TestSoloVibratorCorrectionAndArchive(t *testing.T) {
	s, p := soloPlanningServer(t, `{"basis":"Vary rhythm.","edits":{"geometry":"full_band","stroke_width":{"min_percent":15,"max_percent":90}},"reply":"private-marker"}`, goodSoloPlan)
	connectVibrator(t, s)
	if code, _ := vibratorRequest(t, s, "/api/modes/start", soloStart, true); code != 200 {
		t.Fatal(code)
	}
	waitSolo(t, func() bool { return s.lastPlanningFailure(t.Context()) != nil })
	failure := s.lastPlanningFailure(t.Context())
	if failure.Attempts != 1 || failure.Reason != "geometry" || failure.Capability != "intermediate" || failure.Mode != "layered" {
		t.Fatalf("failure: %+v", failure)
	}
	if s.modes.Status().PlanningFailureKind != "geometry" {
		t.Fatal("missing UI reason")
	}
	waitSolo(t, func() bool { return s.intifaceSnapshot().Vibrator.LevelPercent > 0 })
	if s.modes.Status().PlanningFailures != 0 || p.callCount() != 2 {
		t.Fatal("correction did not recover")
	}
	if _, err := s.emergencyStop(t.Context(), "done"); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	req := p.requests[1]
	p.mu.Unlock()
	var text strings.Builder
	for _, m := range req.Messages {
		text.WriteString(m.Content)
	}
	for _, want := range []string{`"linear_devices":0`, `"steps_under_max":8`, "full_band requires stroke_width 90..90", "Vibrator only", "Depth follow is strongest at 100"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("missing planning fact %q", want)
		}
	}
	if strings.Contains(text.String(), "private-marker") || strings.Contains(string(req.JSONSchema), "vibration_level") {
		t.Error("rejected text or live-only level entered planning")
	}
	assertPlanningArchive(t, s, failure)
}

func assertPlanningArchive(t *testing.T, s *Server, failure *planningFailure) {
	t.Helper()
	const file = "motion/last-planning-failure.json"
	if doc := diagnosticFiles(t, s, "?chat=none")[file]; !strings.Contains(doc, "geometry") || strings.Contains(doc, "private-marker") {
		t.Fatalf("archive: %q", doc)
	}
	if _, ok := diagnosticFiles(t, s, "?traces=false")[file]; ok {
		t.Error("traces opt-out ignored")
	}
	var data []byte
	waitSolo(t, func() bool {
		return s.store.Datastore().SQL().QueryRowContext(t.Context(), "SELECT value FROM app_kv WHERE key=?", lastPlanningFailureKey).Scan(&data) == nil
	})
	var saved planningFailure
	if json.Unmarshal(data, &saved) != nil || saved != *failure || strings.Contains(string(data), "private-marker") {
		t.Fatal("stored record failed round trip")
	}
}

func TestLinkedVibratorSuspensionDoesNotBlockOtherOutputs(t *testing.T) {
	s := independentVibrationServer(t)
	stopVibrationForResume(t, s)
	if s.intifaceSnapshot().SoloVibratorBlock != "" {
		t.Fatal("linked selection blocked")
	}
	if _, _, err := s.motionEngineForStart(); err != nil {
		t.Fatal(err)
	}
	if !s.intifaceSnapshot().Vibrator.Suspended {
		t.Fatal("linked admission lifted suspension")
	}
}

func TestVibratorBlockDistinguishesTestingAndStale(t *testing.T) {
	v := transport.IntifaceVibratorStatus{Selected: true, Testing: true, CeilingPercent: 40, EffectiveCeilingPercent: 40}
	if vibratorBlock(v) != "testing" {
		t.Fatal("test state")
	}
	v.PlaybackState = "stale"
	if vibratorBlock(v) != "stale" {
		t.Fatal("stale state")
	}
}

func TestSoloVibratorLevelZeroBlocksModeWithoutLockingOutChat(t *testing.T) {
	s, p := soloPlanningServer(t, goodSoloPlan)
	connectVibrator(t, s)
	v, _ := s.currentVibrator()
	if err := v.SetModelLevel(0, false); err != nil {
		t.Fatal(err)
	}
	if code, _ := vibratorRequest(t, s, "/api/modes/start", soloStart, true); code != http.StatusConflict || p.callCount() != 0 {
		t.Fatal("mode admitted with zero level")
	}
	if err := s.applyChatVibrationLevel(65); err != nil {
		t.Fatal(err)
	}
	if s.intifaceSnapshot().SoloVibratorBlock != "" || s.modes.Status().Active {
		t.Fatal("level change must allow a fresh start without starting playback")
	}
}

// A spoken check-in can carry motion authority, so it makes no provider call
// while the only output is muted, just as a motion decision does not.
func TestSoloVibratorCheckInHoldsWhileMuted(t *testing.T) {
	s, p := soloPlanningServer(t, `{"reply":"Keeping it going!","edits":{"controls":{"speed_percent":35}}}`)
	connectVibrator(t, s)
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.Autopilot.SpeechMotionAuthority = config.AutopilotSpeechMotionFull
		return x
	})
	v, _ := s.currentVibrator()
	if err := v.SetModelLevel(0, false); err != nil {
		t.Fatal(err)
	}
	decision, err := s.autopilotDecideSpeech(t.Context(), modes.DecisionInput{CurrentSpeed: 30, SpeedMinPercent: 1, SpeedMaxPercent: 42})
	if err != nil || !decision.Hold || !decision.Abstain || decision.Say != "" || decision.Segment.Flow != nil || p.callCount() != 0 {
		t.Fatalf("muted check-in = %+v, %v with %d provider calls", decision, err, p.callCount())
	}
}

func TestSoloVibratorMaxZeroClearsRetry(t *testing.T) {
	s, p := soloPlanningServer(t, `{"edits":{"geometry":"full_slider","stroke_width":{"min_percent":20,"max_percent":80}},"reply":"Invalid."}`)
	connectVibrator(t, s)
	if code, _ := vibratorRequest(t, s, "/api/modes/start", soloStart, true); code != 200 {
		t.Fatal(code)
	}
	waitSolo(t, func() bool { return s.modes.Status().PlanningFailures == 1 })
	before, _ := s.store.Snapshot()
	zero := before
	zero.Vibration.CeilingPercent = 0
	if err := s.applyVibratorSettingsTransition(t.Context(), before, zero); err != nil {
		t.Fatal(err)
	}
	if err := s.applyVibratorSettingsTransition(t.Context(), zero, before); err != nil {
		t.Fatal(err)
	}
	if s.modes.Status().Active || p.callCount() != 1 {
		t.Fatal("raising Max retained stale planning")
	}
}

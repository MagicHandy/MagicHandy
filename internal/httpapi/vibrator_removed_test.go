package httpapi

import (
	"errors"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/buttplugsim"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

func linkedRemovalFixture(t *testing.T, policy string) (*Server, *motion.Engine, *transport.Fake, *transport.IntifaceVibrator) {
	t.Helper()
	sim, err := buttplugsim.Start()
	if err != nil {
		t.Fatal(err)
	}
	handy := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: handy, MotionTransport: handy, IntifaceSimulatorAddress: sim.Address(), LLMProvider: &scriptedLLMProvider{}})
	t.Cleanup(func() { s.Close(); _ = sim.Close() })
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.Device, _ = x.Device.ChangeConnection(config.DeviceVibrator, "add")
		x.Device = x.Device.WithPlaybackDevices([]string{config.DeviceOutputHandy, config.DeviceVibrator})
		x.Device.LinkedFailurePolicy = policy
		x.Vibration.CeilingPercent = 70
		x.Vibration.Follow = "speed"
		return x
	})
	connectVibrator(t, s)
	v, err := s.currentVibrator()
	if err != nil {
		t.Fatal(err)
	}
	e := startFaultTestRun(t, s)
	until := time.Now().Add(4 * time.Second)
	for v.Status().AcknowledgedCount < 2 {
		if time.Now().After(until) {
			t.Fatalf("missing acknowledged playback: %+v", v.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err = sim.NotifyVibratorRemoved(t.Context()); err != nil {
		t.Fatal(err)
	}
	for v.Status().Selected {
		if time.Now().After(until) {
			t.Fatal("vibrator stayed selected")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return s, e, handy, v
}

func TestLinkedVibratorRemovalStopsAndExplains(t *testing.T) {
	s, e, handy, v := linkedRemovalFixture(t, config.LinkedFailureStopAll)
	waitForFault(t, s, e)
	if !s.intifaceSnapshot().Status.Connected {
		t.Fatal("the Intiface socket should still be live")
	}
	commands := handy.Commands()
	if len(commands) == 0 || commands[len(commands)-1].Kind != transport.CommandKindStop {
		t.Fatal("Handy did not stop")
	}
	fault := s.motionFaultValue()
	if fault.Kind != "vibrator_disconnected" {
		t.Errorf("fault=%s", fault.Kind)
	}
	r, ok, err := s.loadLastMotionFault(t.Context())
	if err != nil || !ok {
		t.Fatalf("archive=%v err=%v", ok, err)
	}
	found := false
	for _, ev := range r.Run.Trace.VibratorEvents {
		if ev.Kind == "device_removed" {
			found = true
		}
	}
	if !found {
		t.Error("missing removal event in archive")
	}
	checkWireFault(t, s, "vibrator_disconnected")
	checkLastFaultArchive(t, s, "vibrator_disconnected")
	if v.Status().Selected {
		t.Fatal("lost vibrator rearmed")
	}
}

func TestLinkedVibratorRemovalKeepsHealthyRunOnEdit(t *testing.T) {
	s, e, _, v := linkedRemovalFixture(t, config.LinkedFailureContinueHealthy)
	until := time.Now().Add(3 * time.Second)
	for !s.outsideLiveRun(config.DeviceVibrator) {
		if time.Now().After(until) {
			t.Fatalf("the run ignored the loss: %+v", e.Snapshot().LinkedSession)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !e.Snapshot().Running || s.motionFaultValue() != nil {
		t.Fatal("lost healthy run")
	}
	next, _, err := s.motionEngineForStart()
	if err != nil || next != e || !e.Snapshot().Running {
		t.Fatalf("admission after retirement replaced live run: %v", err)
	}
	current := next.Snapshot().Target
	current.SpeedPercent = 42
	updated, err := next.ApplyTarget(t.Context(), current, "test_after_retirement")
	if err != nil || !updated.Running || updated.Target.SpeedPercent != 42 {
		t.Fatalf("retarget failed: %v", err)
	}
	if v.Status().Selected {
		t.Fatal("vibrator was rearmed")
	}
	_, err = e.ApplyVibration(t.Context(), motion.VibrationSpec{Mode: "steady", MinPercent: 20, MaxPercent: 20}, e.AdmissionGeneration())
	if !errors.Is(err, transport.ErrVibrationUnavailable) || !e.Snapshot().Running {
		t.Fatal("retired device accepted an edit or stopped healthy playback")
	}
	_, _ = s.emergencyStop(t.Context(), "test")
	if e.Snapshot().Running {
		t.Fatal("emergency Stop did not stop healthy participant")
	}
	// This policy starts without a companion that is still missing, and says so.
	fresh, _, err := s.motionEngineForStart()
	if err != nil || fresh == e {
		t.Fatalf("a missing companion kept the next run from starting: %v", err)
	}
	if s.motionOwnerPlays(config.DeviceVibrator) {
		t.Fatal("a fresh run claims a device that is not there")
	}
}

func TestLinkedVibratorSessionDropKeepsHealthyRunOnEdit(t *testing.T) {
	sim, err := buttplugsim.Start()
	if err != nil {
		t.Fatal(err)
	}
	handy := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: handy, MotionTransport: handy, IntifaceSimulatorAddress: sim.Address(), LLMProvider: &scriptedLLMProvider{}})
	t.Cleanup(func() { s.Close(); _ = sim.Close() })
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.Device, _ = x.Device.ChangeConnection(config.DeviceVibrator, "add")
		x.Device = x.Device.WithPlaybackDevices([]string{config.DeviceOutputHandy, config.DeviceVibrator})
		x.Device.LinkedFailurePolicy = config.LinkedFailureContinueHealthy
		x.Vibration.CeilingPercent = 70
		x.Vibration.Follow = "speed"
		return x
	})
	connectVibrator(t, s)
	v, err := s.currentVibrator()
	if err != nil {
		t.Fatal(err)
	}
	e := startFaultTestRun(t, s)
	until := time.Now().Add(4 * time.Second)
	for v.Status().AcknowledgedCount < 2 {
		if time.Now().After(until) {
			t.Fatalf("missing acknowledged playback: %+v", v.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := sim.Close(); err != nil {
		t.Fatal(err)
	}
	for !s.outsideLiveRun(config.DeviceVibrator) {
		if time.Now().After(until) {
			t.Fatalf("no retirement after Intiface close: %+v", e.Snapshot().LinkedSession)
		}
		time.Sleep(10 * time.Millisecond)
	}
	next, _, err := s.motionEngineForStart()
	if err != nil || next != e || !e.Snapshot().Running {
		t.Fatalf("admission after session drop replaced live run: %v", err)
	}
	current := next.Snapshot().Target
	current.SpeedPercent = 38
	updated, err := next.ApplyTarget(t.Context(), current, "test_after_session_drop")
	if err != nil || !updated.Running || updated.Target.SpeedPercent != 38 {
		t.Fatalf("retarget after session drop failed: %v", err)
	}
}

func (s *Server) motionOwnerPlays(device string) bool {
	_, owner := s.currentMotionEngineWithOwner()
	return engineOwnerPlays(owner, device)
}

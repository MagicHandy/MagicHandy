package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/buttplugsim"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

type liveRunFixture struct {
	*Server
	t      *testing.T
	sim    *buttplugsim.Server
	handy  *transport.Fake
	engine *motion.Engine
	stops  int // Handy Stops before this run: starting a run resets the device
}

// newLiveRun saves the playback set and policy, connects the vibrator when
// Intiface is reachable, and starts motion.
func newLiveRun(t *testing.T, playing []string, policy string, intiface bool) *liveRunFixture {
	t.Helper()
	sim, err := buttplugsim.Start()
	if err != nil {
		t.Fatal(err)
	}
	if !intiface {
		_ = sim.Close()
	}
	handy := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: handy, MotionTransport: handy,
		IntifaceSimulatorAddress: sim.Address(), LLMProvider: &scriptedLLMProvider{}})
	t.Cleanup(func() { s.Close(); _ = sim.Close() })
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.Device, _ = x.Device.ChangeConnection(config.DeviceVibrator, "add")
		x.Device = x.Device.WithPlaybackDevices(playing)
		x.Device.LinkedFailurePolicy = policy
		x.Vibration.CeilingPercent = 70
		return x
	})
	if intiface {
		connectVibrator(t, s)
	}
	f := &liveRunFixture{Server: s, t: t, sim: sim, handy: handy}
	f.start()
	return f
}

func (f *liveRunFixture) start() {
	f.t.Helper()
	settings, _ := f.store.Snapshot()
	engine, admission, err := f.motionEngineForStart()
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := engine.StartAtGeneration(f.t.Context(), motion.MotionTarget{PatternID: motion.PatternStroke, SpeedPercent: 40}, settings.EffectiveMotion(), admission); err != nil {
		f.t.Fatal(err)
	}
	f.engine, f.stops = engine, f.handyStops()
}

func (f *liveRunFixture) handyStops() int {
	stops := 0
	for _, command := range f.handy.Commands() {
		if command.Kind == transport.CommandKindStop {
			stops++
		}
	}
	return stops
}

func (f *liveRunFixture) change(device, action string) {
	f.t.Helper()
	if w := handyAPI(f.t, f.Server, http.MethodPut, "/api/settings/device/connections", fmt.Sprintf(`{"device":%q,"action":%q}`, device, action)); w.Code != http.StatusOK {
		f.t.Fatalf("%s %s: %d %s", action, device, w.Code, w.Body.String())
	}
}

func (f *liveRunFixture) save(change func(*config.Settings)) {
	f.t.Helper()
	if _, _, err, runtime := f.updateSettingsAndRuntime(f.t.Context(), func(x config.Settings) (config.Settings, error) { change(&x); return x, nil }); err != nil || runtime != nil {
		f.t.Fatalf("save: %v %v", err, runtime)
	}
}

// keepsPlaying proves the same engine still runs, was never stopped, and
// accepts the next edit, as a chat reply or Autopilot step would make.
func (f *liveRunFixture) keepsPlaying(after string) {
	f.t.Helper()
	time.Sleep(300 * time.Millisecond)
	if !f.engine.Snapshot().Running {
		f.t.Fatalf("%s: the Handy stopped", after)
	}
	next, _, err := f.motionEngineForStart()
	if err != nil || next != f.engine {
		f.t.Fatalf("%s: the next edit replaced the run: %v", after, err)
	}
	target := next.Snapshot().Target
	target.SpeedPercent++
	if state, err := next.ApplyTarget(f.t.Context(), target, "after_change"); err != nil || !state.Running {
		f.t.Fatalf("%s: the run refused an edit: %v", after, err)
	}
	if f.handyStops() != f.stops {
		f.t.Fatalf("%s: the Handy received a Stop", after)
	}
}

func (f *liveRunFixture) vibratorSilent() bool {
	return f.intifaceSnapshot().Vibrator.LevelPercent == 0
}

// The reported case: only the Handy plays, and a vibrator sits in the list.
// Nothing done to that vibrator may end the session.
func TestUnusedVibratorNeverStopsTheHandy(t *testing.T) {
	handy := []string{config.DeviceOutputHandy}
	for name, intiface := range map[string]bool{"unreachable": false, "connected": true} {
		t.Run(name, func(t *testing.T) {
			f := newLiveRun(t, handy, config.LinkedFailureStopAll, intiface)
			f.save(func(x *config.Settings) { x.Device.LinkedFailurePolicy = config.LinkedFailureContinueHealthy })
			f.keepsPlaying("changing the failure policy")
			f.save(func(x *config.Settings) { x.Vibration.CeilingPercent = 30 })
			f.keepsPlaying("changing its Max")
			f.change(config.DeviceVibrator, "include")
			f.keepsPlaying("including it")
			if waiting, _ := f.motionStateValue()["waiting_devices"].([]string); !slices.Equal(waiting, []string{config.DeviceVibrator}) {
				t.Fatalf("the page is not told that it joins later: %v", waiting)
			}
			f.change(config.DeviceVibrator, "exclude")
			f.keepsPlaying("excluding it")
			vibratorRequest(t, f.Server, "/api/transport/intiface/connect", `{"device":"vibrator"}`, true)
			f.keepsPlaying("pressing Connect")
			if intiface {
				if err := f.sim.NotifyVibratorRemoved(t.Context()); err != nil {
					t.Fatal(err)
				}
				f.keepsPlaying("losing its Bluetooth link")
				_ = f.sim.Close()
				f.keepsPlaying("closing Intiface")
			}
			f.save(func(x *config.Settings) { x.Device.IntifaceServerAddress = "ws://127.0.0.1:12399" })
			f.keepsPlaying("changing the Intiface address")
			f.change(config.DeviceVibrator, "remove")
			f.keepsPlaying("removing it")
		})
	}
}

// Taking a companion out stops that companion only, under either policy. It
// joins again at the next start.
func TestCompanionChangesKeepTheHandyPlaying(t *testing.T) {
	both := []string{config.DeviceOutputHandy, config.DeviceVibrator}
	for name, act := range map[string]func(*testing.T, *liveRunFixture){
		"exclude": func(_ *testing.T, f *liveRunFixture) { f.change(config.DeviceVibrator, "exclude") },
		"remove":  func(_ *testing.T, f *liveRunFixture) { f.change(config.DeviceVibrator, "remove") },
		"disconnect": func(t *testing.T, f *liveRunFixture) {
			if code, _ := vibratorRequest(t, f.Server, "/api/transport/intiface/disconnect", `{"device":"vibrator"}`, true); code != http.StatusOK {
				t.Fatalf("disconnect = %d", code)
			}
		},
		"choose again": func(t *testing.T, f *liveRunFixture) {
			if code, _ := vibratorRequest(t, f.Server, "/api/transport/intiface/vibrator/select", simulatedVibratorIndex, true); code != http.StatusOK {
				t.Fatalf("select = %d", code)
			}
		},
		"change policy": func(_ *testing.T, f *liveRunFixture) {
			f.save(func(x *config.Settings) { x.Device.LinkedFailurePolicy = config.LinkedFailureContinueHealthy })
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newLiveRun(t, both, config.LinkedFailureStopAll, true)
			act(t, f)
			f.keepsPlaying(name)
			linked := f.engine.Snapshot().LinkedSession
			if name == "change policy" {
				if !linked.ContinueHealthy || len(linked.LeftDevices) != 0 {
					t.Fatalf("the policy did not reach the run: %+v", linked)
				}
				return
			}
			if !slices.Equal(linked.LeftDevices, []string{config.DeviceVibrator}) || linked.Status != "ready" || !f.vibratorSilent() {
				t.Fatalf("the vibrator did not leave quietly: %+v", linked)
			}
			if name != "choose again" {
				return
			}
			// Still included, so a new start plays both again.
			if _, err := f.engine.Stop(t.Context(), "test"); err != nil {
				t.Fatal(err)
			}
			f.start()
			if linked := f.engine.Snapshot().LinkedSession; linked == nil || len(linked.LeftDevices)+len(linked.RetiredDevices) != 0 {
				t.Fatalf("the vibrator did not rejoin at the next start: %+v", linked)
			}
		})
	}
}

// The run clock carries the timing, so the run cannot outlive it.
func TestRemovingTheMainDeviceStillStopsTheRun(t *testing.T) {
	f := newLiveRun(t, []string{config.DeviceOutputHandy, config.DeviceVibrator}, config.LinkedFailureContinueHealthy, true)
	f.change(config.DeviceOutputHandy, "exclude")
	if f.engine.Snapshot().Running || f.currentMotionEngine() == f.engine {
		t.Fatal("the run went on without its main device")
	}
}

// "Keep going on healthy devices" also covers a companion that is missing
// when motion starts; "stop everything" still asks for every device.
func TestMissingCompanionAtStartFollowsThePolicy(t *testing.T) {
	f := newLiveRun(t, []string{config.DeviceOutputHandy, config.DeviceVibrator}, config.LinkedFailureContinueHealthy, false)
	f.keepsPlaying("starting without the vibrator")
	if waiting, _ := f.motionStateValue()["waiting_devices"].([]string); !slices.Equal(waiting, []string{config.DeviceVibrator}) {
		t.Fatalf("the missing vibrator is not reported: %v", waiting)
	}
	if _, err := f.engine.Stop(t.Context(), "test"); err != nil {
		t.Fatal(err)
	}
	f.save(func(x *config.Settings) { x.Device.LinkedFailurePolicy = config.LinkedFailureStopAll })
	if _, _, err := f.motionEngineForStart(); err == nil || !strings.Contains(err.Error(), "vibrator") {
		t.Fatalf("stop-all started without a selected device: %v", err)
	}
	if err := f.playbackReadiness(); err == nil {
		t.Fatal("stop-all reports ready without a selected device")
	}
}

// A drop during play, a pause and the next edit must all leave the Handy
// alone. Before, the pause made the loss final and blocked the resume.
func TestVibratorDropSurvivesPauseAndResume(t *testing.T) {
	f := newLiveRun(t, []string{config.DeviceOutputHandy, config.DeviceVibrator}, config.LinkedFailureContinueHealthy, true)
	if err := f.sim.NotifyVibratorRemoved(t.Context()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !f.outsideLiveRun(config.DeviceVibrator) {
		if time.Now().After(deadline) {
			t.Fatal("the run ignored the loss")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if away := f.engine.Snapshot().LinkedSession.AwayDevices; !slices.Equal(away, []string{config.DeviceVibrator}) {
		t.Fatalf("away = %v", away)
	}
	f.keepsPlaying("a dropped vibrator")
	if _, err := f.engine.Pause(t.Context(), "test"); err != nil {
		t.Fatal(err)
	}
	settings, _ := f.store.Snapshot()
	if state, err := f.motion.life.Resume(context.Background(), f.engine, settings.EffectiveMotion); err != nil || !state.Running {
		t.Fatalf("a missing vibrator kept motion paused: %v", err)
	}
	if next, _, err := f.motionEngineForStart(); err != nil || next != f.engine {
		t.Fatalf("the next edit replaced the resumed run: %v", err)
	}
}

func (f *liveRunFixture) until(what string, done func() bool) {
	f.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatalf("%s: vibrator %q, modes %+v", what, f.intifaceSnapshot().Vibrator.PlaybackState, f.modes.Status())
		}
	}
}

func (f *liveRunFixture) running() bool {
	engine := f.currentMotionEngine()
	return engine != nil && engine.Snapshot().Running
}

func (f *liveRunFixture) dropVibrator() {
	f.t.Helper()
	if err := f.sim.NotifyVibratorRemoved(f.t.Context()); err != nil {
		f.t.Fatal(err)
	}
	f.until("the vibrator never dropped", func() bool { return !f.intifaceSnapshot().Vibrator.Selected })
}

func (f *liveRunFixture) returnVibrator() {
	f.t.Helper()
	if err := f.sim.NotifyVibratorReturned(context.Background()); err != nil {
		f.t.Fatal(err)
	}
	f.until("the vibrator was not prepared again", func() bool { return f.intifaceSnapshot().Vibrator.Selected })
}

// A dropped vibrator prepares itself when it returns, minutes or an hour later.
// Where its loss ended the run, that must not set anything moving: not the
// Handy beside it, not the vibrator alone, and not through a mode's own retry.
func TestReturnedVibratorStartsNothingByItself(t *testing.T) {
	for name, playing := range map[string][]string{
		"beside a Handy": {config.DeviceOutputHandy, config.DeviceVibrator},
		"alone":          {config.DeviceVibrator},
	} {
		t.Run(name, func(t *testing.T) {
			f := newLiveRun(t, playing, config.LinkedFailureStopAll, true)
			if _, err := f.engine.Stop(t.Context(), "test"); err != nil {
				t.Fatal(err)
			}
			if _, err := f.modes.Start(t.Context(), modes.ModeFreestyle); err != nil {
				t.Fatal(err)
			}
			f.until("Freestyle never played", func() bool { return f.running() && !f.vibratorSilent() })
			f.dropVibrator()
			f.until("losing the vibrator did not end the session", func() bool { return !f.running() && !f.modes.Status().Active })
			if fault := f.motionFaultValue(); fault == nil || fault.Kind != motion.FaultVibratorDisconnected || !fault.Active {
				t.Fatalf("the stop was not explained: %+v", fault)
			}
			f.returnVibrator()
			time.Sleep(300 * time.Millisecond)
			if f.running() || !f.vibratorSilent() {
				t.Fatal("motion started because the vibrator came back")
			}
			// It is ready for a start that a person makes.
			if _, err := f.modes.Start(t.Context(), modes.ModeFreestyle); err != nil {
				t.Fatal(err)
			}
			f.until("a person could not start again", func() bool { return f.running() && !f.vibratorSilent() })
		})
	}
}

// stopHook runs once when the previous engine sends its Stop.
type stopHook struct {
	*transport.Fake
	once atomic.Pointer[func()]
}

func (s *stopHook) Stop(ctx context.Context, command transport.StopCommand) (transport.CommandResult, error) {
	if hook := s.once.Swap(nil); hook != nil {
		(*hook)()
	}
	return s.Fake.Stop(ctx, command)
}

// Starting again stops the previous engine first, and a vibrator can come back
// in that moment. It either plays in a run that knows it, or waits. A run that
// drove it without listing it would leave it playing when a person takes it out.
func TestDeviceReadyWhileARunStartsIsNeverPlayedUnlisted(t *testing.T) {
	sim, err := buttplugsim.Start()
	if err != nil {
		t.Fatal(err)
	}
	handy := &stopHook{Fake: transport.NewFake()}
	s := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: handy, MotionTransport: handy,
		IntifaceSimulatorAddress: sim.Address(), LLMProvider: &scriptedLLMProvider{}})
	t.Cleanup(func() { s.Close(); _ = sim.Close() })
	saveSettings(t, s.store, func(x config.Settings) config.Settings {
		x.Device, _ = x.Device.ChangeConnection(config.DeviceVibrator, "add")
		x.Device = x.Device.WithPlaybackDevices([]string{config.DeviceOutputHandy, config.DeviceVibrator})
		x.Device.LinkedFailurePolicy = config.LinkedFailureContinueHealthy
		x.Vibration.CeilingPercent = 70
		return x
	})
	connectVibrator(t, s)
	f := &liveRunFixture{Server: s, t: t, sim: sim, handy: handy.Fake}
	f.start()
	f.dropVibrator()
	if _, err := f.engine.Stop(t.Context(), "test"); err != nil {
		t.Fatal(err)
	}
	back := f.returnVibrator
	handy.once.Store(&back)
	f.start()

	_, owner := s.currentMotionEngineWithOwner()
	linked := f.engine.Snapshot().LinkedSession
	if engineOwnerPlays(owner, config.DeviceVibrator) != (linked != nil) {
		t.Fatalf("the run %q does not describe its devices: %+v", owner, linked)
	}
	if waiting, _ := s.motionStateValue()["waiting_devices"].([]string); linked == nil && !slices.Equal(waiting, []string{config.DeviceVibrator}) {
		t.Fatalf("the page is not told that the vibrator joins later: %v", waiting)
	}
	f.change(config.DeviceVibrator, "exclude")
	f.keepsPlaying("taking the vibrator out")
	if !f.vibratorSilent() {
		t.Fatal("the vibrator kept playing after it was taken out")
	}
}

// A program that is just finishing takes no more edits. What follows is a new
// start for the saved devices, not more of the old run.
func TestFinishingRunDoesNotClaimTheNextStart(t *testing.T) {
	handy := &slowStop{Fake: transport.NewFake(), entered: make(chan struct{}), release: make(chan struct{})}
	s := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(128), Transport: handy, MotionTransport: handy, LLMProvider: &scriptedLLMProvider{}})
	t.Cleanup(s.Close)
	settings, _ := s.store.Snapshot()
	engine, admission, err := s.motionEngineForStart()
	if err != nil {
		t.Fatal(err)
	}
	program := &motion.ProgramDefinition{ID: "short", Name: "Short", DurationMillis: 400, Points: []motion.CurvePoint{{TimeMillis: 0, PositionPercent: 40}, {TimeMillis: 400, PositionPercent: 60}}}
	if _, err := engine.StartAtGeneration(t.Context(), motion.MotionTarget{ProgramID: program.ID, Program: program, SpeedPercent: 40}, settings.EffectiveMotion(), admission); err != nil {
		t.Fatal(err)
	}
	if _, live := s.liveRunKeepsEngine(settings.Device); !live {
		t.Fatal("a playing run was not recognized")
	}
	handy.block.Store(true)
	select {
	case <-handy.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the program never finished")
	}
	if state := engine.Snapshot(); !state.Completing {
		t.Fatalf("not finishing: %+v", state)
	}
	if owner, live := s.liveRunKeepsEngine(settings.Device); live {
		t.Fatalf("a finishing run still claims the next start as %q", owner)
	}
	close(handy.release)
}

// A companion on a bad connection can take seconds to answer its own Stop. The
// main device is still moving then, so Emergency Stop must not queue behind it.
func TestEmergencyStopDoesNotWaitForALeavingCompanion(t *testing.T) {
	handy := transport.NewFake()
	s := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(128), Transport: handy, MotionTransport: handy, LLMProvider: &scriptedLLMProvider{}})
	t.Cleanup(s.Close)
	slow := &slowStop{Fake: transport.NewFake(), entered: make(chan struct{}), release: make(chan struct{})}
	run := transport.NewLinkedSession([]transport.LinkedParticipant{{ID: config.DeviceOutputHandy, Label: "Handy", Transport: handy},
		{ID: config.DeviceVibrator, Label: "Vibrator", Transport: slow}}, false)
	engine, err := motion.NewEngine(motion.EngineOptions{Transport: run, Traces: diagnostics.NewTraceRing(128)})
	if err != nil {
		t.Fatal(err)
	}
	s.setMotionEngine(engine, "handy+vibrator/cloud_rest")
	settings, _ := s.store.Snapshot()
	if _, err := engine.Start(t.Context(), motion.MotionTarget{PatternID: motion.PatternStroke, SpeedPercent: 40}, settings.EffectiveMotion()); err != nil {
		t.Fatal(err)
	}
	slow.block.Store(true)
	left := make(chan error, 1)
	go func() {
		_, err := s.leaveLiveRun(context.Background(), config.DeviceVibrator)
		left <- err
	}()
	<-slow.entered
	stopped := make(chan struct{})
	go func() {
		_, _ = s.emergencyStop(context.Background(), "test")
		close(stopped)
	}()
	deadline := time.After(2 * time.Second)
	for halted := false; !halted; {
		select {
		case <-deadline:
			t.Fatal("Emergency Stop did not reach the Handy while a companion was leaving")
		case <-time.After(5 * time.Millisecond):
			commands := handy.Commands()
			halted = len(commands) > 0 && commands[len(commands)-1].Kind == transport.CommandKindStop && !engine.Snapshot().Running
		}
	}
	close(slow.release)
	<-stopped
	<-left
}

type slowStop struct {
	*transport.Fake
	block            atomic.Bool
	once             sync.Once
	entered, release chan struct{}
}

func (s *slowStop) Stop(ctx context.Context, command transport.StopCommand) (transport.CommandResult, error) {
	if s.block.Load() {
		s.once.Do(func() { close(s.entered) })
		select {
		case <-s.release:
		case <-ctx.Done():
		}
	}
	return s.Fake.Stop(ctx, command)
}

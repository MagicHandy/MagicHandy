package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// pausingDevice reports a playback state the test controls.
type pausingDevice struct {
	*transport.Fake
	mu    sync.Mutex
	state string
}

func (d *pausingDevice) Diagnostics() transport.TransportDiagnostics {
	d.mu.Lock()
	defer d.mu.Unlock()
	diagnostics := d.Fake.Diagnostics()
	diagnostics.PlaybackState = d.state
	return diagnostics
}

func (d *pausingDevice) set(state string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state = state
}

func startFaultTestRun(t *testing.T, server *Server) *motion.Engine {
	t.Helper()
	engine, admission, err := server.motionEngineForStart()
	if err != nil {
		t.Fatal(err)
	}
	settings, _ := server.store.Snapshot()
	definition := motion.NormalizeDynamicDefinition(motion.DynamicDefinition{CenterPercent: 50, SpanPercent: 40, SpanMinPercent: 20})
	if _, err := engine.StartAtGeneration(t.Context(), motion.MotionTarget{
		Source: "fault_test", Dynamic: &definition, SpeedPercent: 50,
	}, settings.Motion, admission); err != nil {
		t.Fatal(err)
	}
	return engine
}

func waitForFault(t *testing.T, server *Server, engine *motion.Engine) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for engine.Snapshot().Running || server.motionFaultValue() == nil {
		if time.Now().After(deadline) {
			t.Fatal("the engine did not stop and record a fault on the unhealthy device")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func faultIn(t *testing.T, state map[string]any) *motionFaultView {
	t.Helper()
	fault, _ := state["fault"].(*motionFaultView)
	return fault
}

func TestEngineFaultIsReportedArchivedAndSettled(t *testing.T) {
	device := &pausingDevice{Fake: transport.NewFake(), state: "playing"}
	server := newTestServerWithRuntime(t, Runtime{
		Traces: diagnostics.NewTraceRing(512), Transport: transport.NewFake(), MotionTransport: device,
	})
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/traces/last-fault", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("before any fault: status %d", recorder.Code)
	}

	engine := startFaultTestRun(t, server)
	device.set("paused")
	waitForFault(t, server, engine)
	device.set("playing")

	fault := faultIn(t, server.motionStateValue())
	if fault == nil || fault.Kind != motion.FaultDevicePaused || !fault.Active || fault.ID != 1 || fault.At == "" {
		t.Fatalf("motion state fault = %+v", fault)
	}
	checkWireFault(t, server, motion.FaultDevicePaused)
	checkLastFaultArchive(t, server, motion.FaultDevicePaused)

	// The next start replaces the faulted engine; the live run settles the fault.
	next := startFaultTestRun(t, server)
	if fault := faultIn(t, server.motionStateValue()); fault == nil || fault.Active {
		t.Fatalf("a later run must settle the fault: %+v", fault)
	}
	if _, err := next.Stop(t.Context(), "fault_test_done"); err != nil {
		t.Fatal(err)
	}
	if fault := faultIn(t, server.motionStateValue()); fault == nil || fault.Active || fault.ID != 1 {
		t.Fatalf("an ordinary stop must not revive the old fault: %+v", fault)
	}
}

func TestStopSettlesAnActiveFault(t *testing.T) {
	device := &pausingDevice{Fake: transport.NewFake(), state: "playing"}
	server := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: transport.NewFake(), MotionTransport: device})
	engine := startFaultTestRun(t, server)
	device.set("stopped")
	waitForFault(t, server, engine)
	if fault := faultIn(t, server.motionStateValue()); fault == nil || !fault.Active || fault.Kind != motion.FaultDeviceStopped {
		t.Fatalf("fault = %+v", fault)
	}
	if _, err := server.emergencyStop(t.Context(), "fault_test_stop"); err != nil {
		t.Fatal(err)
	}
	if fault := faultIn(t, server.motionStateValue()); fault == nil || fault.Active {
		t.Fatalf("Stop must settle the fault: %+v", fault)
	}
}

// A fault still unexplained when the app closed is explained again after it
// restarts (BUG-05); one that a Stop settled stays settled.
func TestActiveFaultIsRestoredAfterRestart(t *testing.T) {
	device := &pausingDevice{Fake: transport.NewFake(), state: "playing"}
	server := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: transport.NewFake(), MotionTransport: device})
	engine := startFaultTestRun(t, server)
	device.set("paused")
	waitForFault(t, server, engine)
	original := server.motionFaultValue()

	reopened := reopenFaultTestServer(t, server)
	restored := faultIn(t, reopened.motionStateValue())
	if restored == nil || !restored.Active || restored.Kind != motion.FaultDevicePaused || restored.At != original.At || restored.RunMillis != original.RunMillis {
		t.Fatalf("restored fault = %+v, want the active %+v", restored, original)
	}
	checkWireFault(t, reopened, motion.FaultDevicePaused)

	if _, err := reopened.emergencyStop(t.Context(), "fault_test_stop"); err != nil {
		t.Fatal(err)
	}
	settled := reopenFaultTestServer(t, reopened)
	if fault := faultIn(t, settled.motionStateValue()); fault != nil {
		t.Fatalf("a fault Stop settled must not return after a restart: %+v", fault)
	}

	// An unreadable record restores nothing rather than failing startup.
	settled.writeMotionFaultView(t.Context(), []byte(`{"schema_version":"motion_fault_view.v1","fault":{"kind":"","active":true}}`))
	if fault := faultIn(t, reopenFaultTestServer(t, settled).motionStateValue()); fault != nil {
		t.Fatalf("an invalid record must be ignored: %+v", fault)
	}
}

// strokeRejectingDevice fails stroke-window updates once told to, so a request
// such as a settings refresh ends the run through recovery.
type strokeRejectingDevice struct {
	*transport.Fake
	mu     sync.Mutex
	reject bool
}

func (d *strokeRejectingDevice) SetStrokeWindow(ctx context.Context, command transport.StrokeWindowCommand) (transport.CommandResult, error) {
	d.mu.Lock()
	reject := d.reject
	d.mu.Unlock()
	if reject {
		return transport.CommandResult{Kind: transport.CommandKindStrokeWindow, Error: "stroke window rejected"}, errors.New("stroke window rejected")
	}
	return d.Fake.SetStrokeWindow(ctx, command)
}

// A recovery reached from a request archives its fault after releasing the
// engine, so an Emergency Stop can drain the engine and settle the latest
// fault first. The late fault must then arrive settled, not active, and must
// not come back after a restart.
func TestStopSettlesARecoveryFaultArchivedAfterIt(t *testing.T) {
	device := &strokeRejectingDevice{Fake: transport.NewFake()}
	server := newTestServerWithRuntime(t, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: transport.NewFake(), MotionTransport: device})
	archiving := make(chan struct{})
	release := make(chan struct{})
	engine, err := motion.NewEngine(motion.EngineOptions{
		Transport: device,
		Traces:    server.traces,
		ArchiveFault: func(fault motion.Fault, firstSequence uint64) {
			close(archiving)
			<-release
			server.persistMotionFault(fault, firstSequence)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	server.motion.life.Install(engine, "handy/fake")
	settings, _ := server.store.Snapshot()
	if _, err := engine.Start(t.Context(), motion.MotionTarget{
		Label: "Manual", Source: motion.TargetSourceManualUI, PatternID: motion.PatternID("flow-full-sweeps"), SpeedPercent: 50,
	}, settings.EffectiveMotion()); err != nil {
		t.Fatal(err)
	}
	device.mu.Lock()
	device.reject = true
	device.mu.Unlock()

	refreshed := make(chan struct{})
	go func() {
		defer close(refreshed)
		next := settings.EffectiveMotion()
		next.StrokeMinPercent, next.StrokeMaxPercent = 20, 80
		_, _ = engine.RefreshSettings(context.Background(), next, "settings_saved")
	}()
	select {
	case <-archiving:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the refresh did not end the run through recovery")
	}
	if _, err := server.emergencyStop(t.Context(), "fault_test_stop"); err != nil {
		close(release)
		t.Fatal(err)
	}
	close(release)
	<-refreshed

	if fault := server.motionFaultValue(); fault == nil || fault.Kind != motion.FaultStrokeWindow || fault.Active {
		t.Fatalf("a fault archived after Stop must arrive settled: %+v", fault)
	}
	if fault := faultIn(t, reopenFaultTestServer(t, server).motionStateValue()); fault != nil {
		t.Fatalf("a fault settled by Stop must not return after a restart: %+v", fault)
	}
}

func reopenFaultTestServer(t *testing.T, server *Server) *Server {
	t.Helper()
	dir := server.store.DataDir()
	server.Close()
	store, err := config.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return newTestServerWithStore(t, store, Runtime{Traces: diagnostics.NewTraceRing(512), Transport: transport.NewFake(), MotionTransport: transport.NewFake()})
}

func checkWireFault(t *testing.T, server *Server, kind string) {
	t.Helper()
	encoded, err := json.Marshal(server.motionStateValue())
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Fault struct {
			Kind   string `json:"kind"`
			Active bool   `json:"active"`
		} `json:"fault"`
	}
	if err := json.Unmarshal(encoded, &wire); err != nil || wire.Fault.Kind != kind || !wire.Fault.Active {
		t.Fatalf("wire fault = %s", encoded)
	}
}

func checkLastFaultArchive(t *testing.T, server *Server, kind string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/traces/last-fault", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("last fault status %d: %s", recorder.Code, recorder.Body.String())
	}
	var archive motionFaultArchive
	if err := json.Unmarshal(recorder.Body.Bytes(), &archive); err != nil {
		t.Fatal(err)
	}
	if archive.SchemaVersion != lastMotionFaultSchema || archive.Fault.Kind != kind || len(archive.Run.Trace.Rows) == 0 {
		t.Fatalf("archive = %+v", archive)
	}
}

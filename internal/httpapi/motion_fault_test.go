package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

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

package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/motion"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

type heldObservationDiagnostics struct {
	*transport.Fake
	blocked atomic.Bool
	entered chan struct{}
	resume  chan struct{}
	once    sync.Once
}

func (d *heldObservationDiagnostics) Diagnostics() transport.TransportDiagnostics {
	if d.blocked.Load() {
		d.once.Do(func() { close(d.entered) })
		<-d.resume
	}
	return d.Fake.Diagnostics()
}

func serveObservationRequest(s *Server, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, withController(httptest.NewRequest(http.MethodGet, path, nil)))
	return w
}

func TestPauseWakesViewersAndReplacesCachedPlayback(t *testing.T) {
	for _, route := range []string{"/api/motion/pause", "/api/motion/edge?style=still"} {
		t.Run(route, func(t *testing.T) {
			fake := transport.NewFake()
			s := newTestServerWithRuntime(t, Runtime{Transport: fake, MotionTransport: fake, MotionSimulated: true})
			callMotion(t, s, http.MethodPost, "/api/motion/start", `{"pattern":"flow-full-sweeps","speed_percent":42}`)
			first, second := s.observations.nextMotionChange(), s.observations.nextMotionChange()
			playing := s.motionObservation(true)
			if !playing["engine"].(motion.ActiveMotionState).Running {
				t.Fatal("expected a running stream")
			}
			callMotion(t, s, http.MethodPost, route, "{}")
			for _, viewer := range []<-chan struct{}{first, second} {
				select {
				case <-viewer:
				default:
					t.Fatal("viewer is waiting for another ordinary tick after Pause")
				}
			}
			capture := s.motionObservation(true)
			paused := capture["engine"].(motion.ActiveMotionState)
			if !paused.Paused || paused.StrokePlayback != nil || capture["observation"].(observationStamp).Revision <= playing["observation"].(observationStamp).Revision {
				t.Fatal("a viewer can still animate an old running capture", paused)
			}
			select {
			case <-s.observations.nextMotionChange():
				t.Fatal("a new subscriber immediately replays an old wake-up")
			default:
			}
		})
	}
}

func TestMotionStreamSharesConcurrentCapturesWithoutRepeatingTheNextTick(t *testing.T) {
	s := newTestServer(t)
	revision := func() uint64 {
		return s.motionObservation(true)["observation"].(observationStamp).Revision
	}
	setCaptureAge := func(age time.Duration) {
		s.observations.motionMu.Lock()
		s.observations.motionCaptured = time.Now().Add(-age)
		s.observations.motionMu.Unlock()
	}
	first := revision()
	setCaptureAge(5 * time.Millisecond)
	if got := revision(); got != first {
		t.Fatal("nearby subscribers did not share a capture", first, got)
	}
	// A dispatch that ran 25 ms late precedes the next scheduled 125 ms
	// tick by only 100 ms. Its frozen playback cursor cannot serve both.
	setCaptureAge(motionEventInterval - 25*time.Millisecond)
	second := revision()
	if second <= first {
		t.Fatal("the next stream tick repeated the earlier playback cursor", first, second)
	}
	setCaptureAge(5 * time.Millisecond)
	s.stopSequence.Add(1)
	if got := revision(); got <= second {
		t.Fatal("a Stop inside the sharing window did not invalidate the old observation")
	}
}

func TestSlowFullStateDoesNotBlockMotionObservationAndRetainsCaptureOrder(t *testing.T) {
	diagnostics := &heldObservationDiagnostics{Fake: transport.NewFake(), entered: make(chan struct{}), resume: make(chan struct{})}
	s := newTestServerWithRuntime(t, Runtime{Transport: diagnostics, MotionTransport: transport.NewFake()})
	diagnostics.blocked.Store(true)
	fullDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { fullDone <- serveObservationRequest(s, "/api/state") }()
	released := false
	defer func() {
		if !released {
			close(diagnostics.resume)
		}
	}()
	select {
	case <-diagnostics.entered:
	case <-time.After(time.Second):
		t.Fatal("full snapshot did not reach the blocked diagnostics read")
	}
	motionDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { motionDone <- serveObservationRequest(s, "/api/motion/state") }()
	var motionResult *httptest.ResponseRecorder
	select {
	case motionResult = <-motionDone:
	case <-time.After(time.Second):
		t.Fatal("slow full-state diagnostics blocked the independent motion observation")
	}
	close(diagnostics.resume)
	released = true
	var fullResult *httptest.ResponseRecorder
	select {
	case fullResult = <-fullDone:
	case <-time.After(time.Second):
		t.Fatal("full snapshot did not finish after diagnostics were released")
	}
	var complete struct {
		Observation observationStamp `json:"observation"`
		Motion      struct {
			Observation observationStamp `json:"observation"`
		} `json:"motion"`
	}
	var independent struct {
		Observation observationStamp `json:"observation"`
	}
	if err := json.Unmarshal(fullResult.Body.Bytes(), &complete); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(motionResult.Body.Bytes(), &independent); err != nil {
		t.Fatal(err)
	}
	if complete.Observation.Epoch == "" || complete.Observation.Epoch != independent.Observation.Epoch ||
		complete.Motion.Observation.Epoch != complete.Observation.Epoch {
		t.Fatal("observation channels do not share the server boot identity")
	}
	if complete.Observation.Revision >= independent.Observation.Revision || independent.Observation.Revision >= complete.Motion.Observation.Revision {
		t.Fatalf("capture revisions follow response completion instead of observation order: app=%d independent=%d embedded=%d",
			complete.Observation.Revision, independent.Observation.Revision, complete.Motion.Observation.Revision)
	}
	if complete.Observation.ObservedAt.IsZero() || independent.Observation.ObservedAt.IsZero() {
		t.Fatal("observation timestamp omitted")
	}
	for _, response := range []*httptest.ResponseRecorder{motionResult, fullResult} {
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("snapshot response can be cached or failed: %d %+v", response.Code, response.Header())
		}
	}
}

func TestControllerObservationsOrderRenewalWithinAnOwnershipGeneration(t *testing.T) {
	c := newControllerRuntime()
	actor := controllerIdentity{clientID: "tab", sessionKey: "session"}
	first := c.Heartbeat(actor, 0)
	observed := c.Observe(actor)
	renewed := c.Heartbeat(actor, first.Generation)
	if first.Generation != observed.Generation || observed.Generation != renewed.Generation {
		t.Fatal("ordinary observation unexpectedly changed ownership")
	}
	if first.Revision == 0 || first.Revision >= observed.Revision || observed.Revision >= renewed.Revision {
		t.Fatal("controller snapshots lack monotonic read revisions")
	}
}

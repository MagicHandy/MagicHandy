package motion

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// starvingTransport is a Cloud-like owner: it pauses on starvation, reports
// its play state, and answers playhead reads.
type starvingTransport struct {
	*playbackStateTransport
	resumes   bool
	clockMu   sync.Mutex
	playhead  func(time.Time) int64
	readState string
	readDelay time.Duration
	readErr   error
	reads     int
}

func newStarvingTransport(resumes bool) *starvingTransport {
	return &starvingTransport{playbackStateTransport: newPlaybackStateTransport("playing"), resumes: resumes}
}

func (t *starvingTransport) MotionTimingCapabilities() transport.MotionTimingCapabilities {
	return transport.MotionTimingCapabilities{ResumesAfterStarvation: t.resumes}
}

func (t *starvingTransport) ReadPlaybackClock(ctx context.Context) (transport.PlaybackClockReading, transport.CommandResult, error) {
	t.clockMu.Lock()
	t.reads++
	delay, readState, playhead, readErr := t.readDelay, t.readState, t.playhead, t.readErr
	t.clockMu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return transport.PlaybackClockReading{}, transport.CommandResult{Kind: transport.CommandKindHSPState, Status: "cancelled"}, ctx.Err()
		}
	}
	result := transport.CommandResult{Kind: transport.CommandKindHSPState, OK: readErr == nil, Status: "http_200"}
	if readErr != nil {
		return transport.PlaybackClockReading{}, result, readErr
	}
	if readState == "" {
		readState = "playing"
	}
	reading := transport.PlaybackClockReading{PlaybackState: readState}
	if playhead != nil {
		reading.StreamMillis = playhead(time.Now())
	}
	return reading, result, nil
}

func (t *starvingTransport) setClock(playhead func(time.Time) int64, err error) {
	t.clockMu.Lock()
	defer t.clockMu.Unlock()
	t.playhead, t.readErr = playhead, err
}

func (t *starvingTransport) setClockRead(state string, delay time.Duration, playhead func(time.Time) int64) {
	t.clockMu.Lock()
	defer t.clockMu.Unlock()
	t.readState, t.readDelay, t.playhead, t.readErr = state, delay, playhead, nil
}

func (t *starvingTransport) readCount() int {
	t.clockMu.Lock()
	defer t.clockMu.Unlock()
	return t.reads
}

type faultRecorder struct {
	mu     sync.Mutex
	faults []Fault
	firsts []uint64
}

func (r *faultRecorder) archive(fault Fault, first uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.faults = append(r.faults, fault)
	r.firsts = append(r.firsts, first)
}

func (r *faultRecorder) recorded() ([]Fault, []uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Fault(nil), r.faults...), append([]uint64(nil), r.firsts...)
}

func startStarvingEngine(t *testing.T, owner transport.Transport, traces *diagnostics.TraceRing, faults *faultRecorder) *Engine {
	t.Helper()
	options := EngineOptions{Transport: owner, Traces: traces, ChunkSize: 4, SampleInterval: 25 * time.Millisecond,
		DispatchInterval: 200 * time.Millisecond, StreamIDPrefix: "starve"}
	if faults != nil {
		options.ArchiveFault = faults.archive
	}
	engine, err := NewEngine(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = engine.Stop(context.Background(), "cleanup") })
	return engine
}

// engineLastError reads the unredacted cause; snapshots redact it.
func engineLastError(engine *Engine) string {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	return engine.lastError
}

func engineAnchor(engine *Engine) time.Time {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	return engine.startedAt
}

func TestStarvationClassification(t *testing.T) {
	for _, state := range []string{"starving", "starved", "hsp_starving", "hsp_state_starving", "hsp_paused_on_starving", " Starving "} {
		if !playbackStateIsStarvation(state) || playbackFaultKind(state) != FaultStarved {
			t.Errorf("%q is starvation", state)
		}
	}
	for state, kind := range map[string]string{"paused": FaultDevicePaused, "hsp_state_paused": FaultDevicePaused,
		"stopped": FaultDeviceStopped, "not_initialized": FaultDeviceStopped, "rejected": FaultDeviceUnavailable, "stale": FaultDeviceUnavailable} {
		if playbackStateIsStarvation(state) || playbackFaultKind(state) != kind {
			t.Errorf("%q: starvation=%t kind=%q, want %q", state, playbackStateIsStarvation(state), playbackFaultKind(state), kind)
		}
	}
	media := &Engine{resumesAfterStarvation: true}
	media.plan.Target.Media = &MediaTimelineDefinition{}
	if media.resumesThroughStarvationLocked() {
		t.Fatal("clock-locked media must keep fail-stop on starvation")
	}
}

func TestStarvationReanchorsToTheDevicePlayheadAndKeepsRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newStarvingTransport(true)
		traces := diagnostics.NewTraceRing(512)
		engine := startStarvingEngine(t, owner, traces, nil)
		time.Sleep(3 * time.Second)
		synctest.Wait()

		// The device paused 900 ms of stream time behind the engine clock.
		original := engineAnchor(engine)
		owner.setClock(func(now time.Time) int64 { return now.Sub(original).Milliseconds() - 900 }, nil)
		before := engine.Snapshot().RunningMillis
		owner.SetPlaybackState("starving")
		time.Sleep(300 * time.Millisecond)
		synctest.Wait()

		state := engine.Snapshot()
		if !state.Running || state.Fault != nil {
			t.Fatalf("a brief starvation ended the run: %+v", state)
		}
		if shift := engineAnchor(engine).Sub(original); shift != 900*time.Millisecond {
			t.Fatalf("clock re-anchored by %v, want 900ms", shift)
		}
		if after := state.RunningMillis; after < before || after > before+400 {
			t.Fatalf("run timer jumped from %d to %d ms across the resync", before, after)
		}
		if owner.readCount() != 1 || !hasTraceAnnotationPrefix(traces.Rows(), "starvation_resynced", "shift_ms=900;") {
			t.Fatalf("reads=%d, want one resync trace", owner.readCount())
		}

		// A healthy report closes the episode; staying healthy keeps running.
		owner.SetPlaybackState("playing")
		time.Sleep(starvationPersistLimit + time.Second)
		synctest.Wait()
		if !engine.Snapshot().Running || owner.readCount() != 1 {
			t.Fatal("a healthy device after one starvation must keep playing without more reads")
		}
	})
}

func TestStarvationThatDoesNotClearStillStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newStarvingTransport(true)
		faults := &faultRecorder{}
		engine := startStarvingEngine(t, owner, diagnostics.NewTraceRing(512), faults)
		time.Sleep(time.Second)
		synctest.Wait()
		owner.SetPlaybackState("starving")
		time.Sleep(starvationPersistLimit - time.Second)
		synctest.Wait()
		if !engine.Snapshot().Running {
			t.Fatal("the run stopped before the persist limit")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		state := engine.Snapshot()
		if state.Running || state.Fault == nil || state.Fault.Kind != FaultStarved || !strings.Contains(engineLastError(engine), "stayed") {
			t.Fatalf("persistent starvation: %+v", state)
		}
		recorded, firsts := faults.recorded()
		if len(recorded) != 1 || recorded[0].Kind != FaultStarved || firsts[0] == 0 || recorded[0].RunMillis <= 0 {
			t.Fatalf("fault archive = %+v %v", recorded, firsts)
		}
	})
}

func TestRecurringStarvationStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newStarvingTransport(true)
		engine := startStarvingEngine(t, owner, diagnostics.NewTraceRing(1024), nil)
		original := engineAnchor(engine)
		owner.setClock(func(now time.Time) int64 { return now.Sub(original).Milliseconds() }, nil)
		for episode := 1; episode <= maxStarvationEpisodes+1; episode++ {
			owner.SetPlaybackState("starving")
			time.Sleep(400 * time.Millisecond)
			synctest.Wait()
			owner.SetPlaybackState("playing")
			time.Sleep(400 * time.Millisecond)
			synctest.Wait()
			if running := engine.Snapshot().Running; running != (episode <= maxStarvationEpisodes) {
				t.Fatalf("after episode %d running=%t", episode, running)
			}
		}
		state := engine.Snapshot()
		if state.Fault == nil || state.Fault.Kind != FaultStarved || !strings.Contains(engineLastError(engine), "episodes") {
			t.Fatalf("recurring starvation: %+v", state)
		}
	})
}

func TestStarvationFailStopsWhenTheDeviceCannotResume(t *testing.T) {
	for _, tc := range []struct {
		name    string
		resumes bool
		state   string
		kind    string
	}{
		{"paused by someone else", true, "paused", FaultDevicePaused},
		{"owner without pause-on-starving", false, "starving", FaultStarved},
		{"device stopped", true, "stopped", FaultDeviceStopped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				owner := newStarvingTransport(tc.resumes)
				engine := startStarvingEngine(t, owner, diagnostics.NewTraceRing(512), nil)
				time.Sleep(time.Second)
				synctest.Wait()
				owner.SetPlaybackState(tc.state)
				time.Sleep(300 * time.Millisecond)
				synctest.Wait()
				state := engine.Snapshot()
				if state.Running || state.Fault == nil || state.Fault.Kind != tc.kind || owner.readCount() != 0 {
					t.Fatalf("state=%+v reads=%d, want an immediate %s stop", state, owner.readCount(), tc.kind)
				}
			})
		})
	}
}

func TestStarvationResyncFallsBackSafely(t *testing.T) {
	t.Run("read failure keeps the clock", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			owner := newStarvingTransport(true)
			traces := diagnostics.NewTraceRing(512)
			engine := startStarvingEngine(t, owner, traces, nil)
			time.Sleep(time.Second)
			synctest.Wait()
			original := engineAnchor(engine)
			owner.setClock(nil, errors.New("state read failed"))
			owner.SetPlaybackState("starving")
			time.Sleep(300 * time.Millisecond)
			synctest.Wait()
			if !engine.Snapshot().Running || !engineAnchor(engine).Equal(original) ||
				!hasTraceAnnotationPrefix(traces.Rows(), "starvation_continued", "resync=read_failed") {
				t.Fatal("a failed read must leave the clock alone and keep running")
			}
		})
	})
	t.Run("implausible playhead stops", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			owner := newStarvingTransport(true)
			engine := startStarvingEngine(t, owner, diagnostics.NewTraceRing(512), nil)
			time.Sleep(time.Second)
			synctest.Wait()
			owner.setClock(func(time.Time) int64 { return 0 }, nil)
			time.Sleep(time.Duration(maxStarvationResyncMillis+1000) * time.Millisecond)
			synctest.Wait()
			owner.SetPlaybackState("starving")
			time.Sleep(300 * time.Millisecond)
			synctest.Wait()
			state := engine.Snapshot()
			if state.Running || state.Fault == nil || !strings.Contains(engineLastError(engine), "disagreed") {
				t.Fatalf("a playhead 30 s off must stop: %+v", state)
			}
		})
	})
}

func TestNextStartClearsTheFault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newStarvingTransport(true)
		engine := startStarvingEngine(t, owner, diagnostics.NewTraceRing(512), nil)
		time.Sleep(time.Second)
		synctest.Wait()
		owner.SetPlaybackState("paused")
		time.Sleep(300 * time.Millisecond)
		synctest.Wait()
		if engine.Snapshot().Fault == nil {
			t.Fatal("the paused device did not record a fault")
		}
		owner.SetPlaybackState("playing")
		if _, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
			t.Fatal(err)
		}
		if state := engine.Snapshot(); state.Fault != nil || !state.Running {
			t.Fatalf("a new run kept the old fault: %+v", state)
		}
	})
}

func TestStarvationClockReadStopsWhenDeviceReportsPausedOrStopped(t *testing.T) {
	for _, tc := range []struct {
		readState string
		wantKind  string
	}{
		{"paused", FaultDevicePaused},
		{"stopped", FaultDeviceStopped},
		{"not_initialized", FaultDeviceStopped},
	} {
		t.Run(tc.readState, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				owner := newStarvingTransport(true)
				engine := startStarvingEngine(t, owner, diagnostics.NewTraceRing(512), nil)
				time.Sleep(time.Second)
				synctest.Wait()
				original := engineAnchor(engine)
				owner.setClockRead(tc.readState, 0, func(now time.Time) int64 { return now.Sub(original).Milliseconds() - 500 })
				owner.SetPlaybackState("starving")
				time.Sleep(300 * time.Millisecond)
				synctest.Wait()
				state := engine.Snapshot()
				if state.Running || state.Fault == nil || state.Fault.Kind != tc.wantKind {
					t.Fatalf("clock read state %q: got %+v, want stopped with %q", tc.readState, state, tc.wantKind)
				}
				if !engineAnchor(engine).Equal(original) {
					t.Fatalf("paused/stopped clock read must not re-anchor clock: shifted by %v", engineAnchor(engine).Sub(original))
				}
			})
		})
	}
}

func TestStarvationClockReadNeverLeavesEngineBehindWithRoundTripDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newStarvingTransport(true)
		engine := startStarvingEngine(t, owner, diagnostics.NewTraceRing(512), nil)
		time.Sleep(3 * time.Second)
		synctest.Wait()

		// The device is 900 ms behind and samples its playhead at the end of a
		// 300 ms round trip. Anchoring at request send time must keep the
		// engine at or ahead of the device (here +300 ms), never behind.
		original := engineAnchor(engine)
		devicePlayhead := func(now time.Time) int64 { return now.Sub(original).Milliseconds() - 900 }
		owner.setClockRead("playing", 300*time.Millisecond, devicePlayhead)
		owner.SetPlaybackState("starving")
		time.Sleep(600 * time.Millisecond)
		synctest.Wait()

		engine.mu.Lock()
		drift := engine.estimatedPlaybackMillisLocked(engine.now()) - devicePlayhead(time.Now())
		engine.mu.Unlock()
		if !engine.Snapshot().Running || drift < 300 || drift > 350 {
			t.Fatalf("running=%t drift=%d ms, want running with engine ~300 ms ahead of device", engine.Snapshot().Running, drift)
		}
	})
}

func TestStopWaitsForRecoveringLoopAndFaultArchive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		owner := newStarvingTransport(true)
		entered := make(chan struct{})
		release := make(chan struct{})
		archived := make(chan struct{})
		engine, err := NewEngine(EngineOptions{
			Transport: owner, Traces: diagnostics.NewTraceRing(512),
			ChunkSize: 4, SampleInterval: 25 * time.Millisecond, DispatchInterval: 200 * time.Millisecond,
			ArchiveFault: func(Fault, uint64) {
				close(entered)
				<-release
				close(archived)
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engine.Start(t.Context(), testTarget(), config.DefaultSettings().Motion); err != nil {
			t.Fatal(err)
		}
		owner.SetPlaybackState("paused")
		<-entered

		stopped := make(chan error, 1)
		go func() {
			_, stopErr := engine.Stop(context.Background(), "emergency")
			stopped <- stopErr
		}()
		synctest.Wait()
		select {
		case <-stopped:
			t.Fatal("Stop returned while the recovering loop was still finishing ArchiveFault")
		default:
		}

		close(release)
		<-archived
		if err := <-stopped; err != nil {
			t.Fatalf("Stop: %v", err)
		}
	})
}

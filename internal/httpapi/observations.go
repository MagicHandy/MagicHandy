package httpapi

import (
	"bytes"
	"encoding/json"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// motionIdleHeartbeat is how often a stream resends an unchanged observation
// while no run is live. The stream still looks every motionEventInterval, so
// a start, a Stop, a fault or a readiness change goes out at once.
const motionIdleHeartbeat = time.Second

// motionStreamFrame remembers what one motion stream last sent, without the
// per-capture stamp, so an idle stream can skip unchanged frames.
type motionStreamFrame struct {
	encoded []byte
	sentAt  time.Time
}

// due reports whether observation goes out now, and the frame to remember if
// it does. A live run always goes out: its playback cursor moves every tick.
func (f motionStreamFrame) due(observation any, now time.Time, force bool) (bool, motionStreamFrame) {
	value, _ := observation.(map[string]any)
	if motionObservationLive(value) {
		return true, motionStreamFrame{sentAt: now}
	}
	encoded := unstampedMotionObservation(value)
	if !force && f.encoded != nil && bytes.Equal(encoded, f.encoded) && now.Sub(f.sentAt) < motionIdleHeartbeat {
		return false, f
	}
	return true, motionStreamFrame{encoded: encoded, sentAt: now}
}

func motionObservationLive(value map[string]any) bool {
	state, ok := value["engine"].(motion.ActiveMotionState)
	return ok && (state.Running || state.Starting || state.Paused || state.Completing)
}

// unstampedMotionObservation encodes an observation without its capture
// stamp, which changes on every capture even when nothing else does.
func unstampedMotionObservation(value map[string]any) []byte {
	if value == nil {
		return nil
	}
	unstamped := maps.Clone(value)
	delete(unstamped, "observation")
	encoded, err := json.Marshal(unstamped)
	if err != nil {
		return nil
	}
	return encoded
}

// Revisions order backend observations, not client arrival times. Independent
// capture locks cover only in-memory snapshots; no network/database operation
// or response write may retain one of these locks.
type observationRuntime struct {
	settingsMu     sync.Mutex
	motionMu       sync.Mutex
	motionCaptured time.Time
	motionStop     uint64
	motionValue    map[string]any
	motionChanged  chan struct{}
	devicesMu      sync.Mutex
	sequence       atomic.Uint64
}

func (o *observationRuntime) nextMotionChange() <-chan struct{} {
	o.motionMu.Lock()
	defer o.motionMu.Unlock()
	if o.motionChanged == nil {
		o.motionChanged = make(chan struct{})
	}
	return o.motionChanged
}

// A confirmed change of playback state makes an earlier animation window
// stale for every viewer, including observers on other tabs or phones.
func (o *observationRuntime) notifyMotionChange() {
	o.motionMu.Lock()
	defer o.motionMu.Unlock()
	o.motionValue = nil
	if o.motionChanged != nil {
		close(o.motionChanged)
		o.motionChanged = nil
	}
}

type observationStamp struct {
	Epoch      string    `json:"epoch"`
	Revision   uint64    `json:"revision"`
	ObservedAt time.Time `json:"observed_at"`
}

func (s *Server) observationStamp() observationStamp {
	return observationStamp{Epoch: s.controller.epoch, Revision: s.observations.sequence.Add(1), ObservedAt: time.Now().UTC()}
}

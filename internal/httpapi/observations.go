package httpapi

import (
	"sync"
	"sync/atomic"
	"time"
)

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

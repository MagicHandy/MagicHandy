package motion

import (
	"testing"
	"time"
)

func TestRefillLeadBudgetsDeliveryWithoutExtendingEditOrMediaLead(t *testing.T) {
	e := &Engine{dispatchInterval: 200 * time.Millisecond, minimumBufferedLeadMillis: 1500,
		minimumMediaBufferedLeadMillis: 10000, refillArrivalMarginMillis: 2500}
	// The arrival margin is kept in full; only the latency allowance is capped,
	// so one slow command cannot inflate the interactive horizon without bound.
	// Edit lead keeps its own 2 s interactive ceiling.
	for _, tc := range []struct{ latency, want, edit int64 }{
		{0, 2700, 1500}, {150, 2850, 1500}, {750, 3450, 1500}, {1000, 3700, 1500}, {5000, 3700, 2000},
	} {
		e.latencyMillis = []int64{tc.latency}
		if got := e.refillLeadMillisLocked(); got != tc.want || e.leadMillisLocked() != tc.edit {
			t.Fatalf("latency %d: refill %d, edit lead %d", tc.latency, got, e.leadMillisLocked())
		}
	}
	e.plan.Target.Media = &MediaTimelineDefinition{}
	if e.refillLeadMillisLocked() != 10000 {
		t.Fatal("interactive arrival margin changed fixed-media buffering")
	}
	e.plan.Target.Media = nil
	e.refillArrivalMarginMillis = 0
	e.latencyMillis = nil
	if e.refillLeadMillisLocked() != 1500 {
		t.Fatal("owner without an arrival margin changed")
	}
}

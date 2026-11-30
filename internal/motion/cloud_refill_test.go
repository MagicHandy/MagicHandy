package motion

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/transport"
)

// In-process HSP peer. The eighth playing append reaches the owner after the
// injected delay. The peer models pause_on_starving: its playhead stops at the
// accepted tail and resumes from it when a late append lands. That append is
// answered with play_state 4, later requests with 1, and hsp/state reports
// current_time. Acknowledged points, play_state and Stop travel through the
// production Cloud encoder and the engine's normal ticker and recovery path.
type refillPeer struct {
	delay          time.Duration
	entered        chan struct{}
	playingSince   time.Time
	tail           int64
	activeAdds     int
	movementWrites int
	atArrival      int64
	laterMargin    int64
	starvedReplies int
	clockReads     int
	stopCount      int
	state          int
}

func (p *refillPeer) playhead(now time.Time) int64 {
	if p.playingSince.IsZero() {
		return 0
	}
	return min(now.Sub(p.playingSince).Milliseconds(), p.tail)
}

func (p *refillPeer) RoundTrip(r *http.Request) (*http.Response, error) {
	body := "{}"
	switch strings.Trim(r.URL.Path, "/") {
	case "servertime":
		body = fmt.Sprintf(`{"server_time":%d}`, time.Now().UnixMilli())
	case "slider/state":
		body = `{"result":{"position":0,"position_absolute":0,"speed_absolute":0}}`
	case "slider/stroke":
		body = `{"result":{"min":0,"max":1,"min_absolute":0,"max_absolute":110}}`
	case "hsp/stop":
		p.stopCount++
		p.state, p.playingSince = 2, time.Time{}
	case "hsp/setup":
		p.tail, p.state = 0, 2
	case "hsp/play":
		p.movementWrites++
		p.playingSince, p.state = time.Now(), 1
	case "hsp/state":
		p.clockReads++
		body = fmt.Sprintf(`{"result":{"play_state":%d,"current_time":%d}}`, p.state, p.playhead(time.Now()))
	case "hsp/add":
		p.movementWrites++
		var add struct{ Points []transport.CloudHSPPoint }
		if err := json.NewDecoder(r.Body).Decode(&add); err != nil {
			return nil, err
		}
		if len(add.Points) == 0 {
			return nil, fmt.Errorf("empty HSP append")
		}
		reply := p.state
		if !p.playingSince.IsZero() {
			p.activeAdds++
			if p.activeAdds == 8 {
				close(p.entered)
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-time.After(p.delay):
				}
			}
			now := time.Now()
			margin := p.tail - now.Sub(p.playingSince).Milliseconds()
			if p.activeAdds == 8 {
				p.atArrival = margin
			} else if p.activeAdds > 8 {
				p.laterMargin = min(p.laterMargin, margin)
			}
			if margin < 0 {
				// pause_on_starving held the device at its tail until now.
				p.playingSince = now.Add(-time.Duration(p.tail) * time.Millisecond)
				p.starvedReplies++
				reply = 4
			}
		}
		p.tail = add.Points[len(add.Points)-1].T
		body = fmt.Sprintf(`{"result":{"play_state":%d}}`, reply)
	default:
		return nil, fmt.Errorf("unexpected Cloud path %s", r.URL.Path)
	}
	if body == "{}" {
		body = fmt.Sprintf(`{"result":{"play_state":%d}}`, p.state)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
}

// TestCloudRefillArrivalAndStop delays one playing refill. Up to the 2.5 s
// arrival margin the device never runs dry. Beyond it the device pauses on
// starvation, the engine re-anchors to current_time, and the run continues
// without a second stall (ADR 0077). Emergency Stop still cancels a held append.
func TestCloudRefillArrivalAndStop(t *testing.T) {
	for _, tc := range []struct {
		delay   time.Duration
		starves bool
	}{{time.Second, false}, {1800 * time.Millisecond, false}, {2400 * time.Millisecond, false}, {3200 * time.Millisecond, true}, {time.Hour, false}} {
		t.Run(tc.delay.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				peer := &refillPeer{delay: tc.delay, entered: make(chan struct{}), state: 2, laterMargin: math.MaxInt64}
				engine, target := startRefillEngine(t, peer)
				defer func() { _, _ = engine.Stop(context.Background(), "cleanup") }()
				select {
				case <-peer.entered:
				case <-time.After(time.Minute):
					t.Fatal("eighth playing refill never reached peer")
				}
				if tc.delay <= 1800*time.Millisecond {
					retargetDuringCloudRefill(t, engine, target, tc.delay)
				}
				if tc.delay == time.Hour {
					before := time.Now()
					if _, err := engine.Stop(t.Context(), "emergency"); err != nil || time.Since(before) > 200*time.Millisecond {
						t.Fatalf("Stop waited for the delayed append: %v", err)
					}
				} else {
					time.Sleep(tc.delay + 6*time.Second)
					synctest.Wait()
					checkRefillOutcome(t, engine, peer, tc.starves)
				}
				writes := peer.movementWrites
				time.Sleep(8 * time.Second)
				synctest.Wait()
				if peer.state != 2 || peer.stopCount == 0 || peer.movementWrites != writes || engine.Snapshot().Running {
					t.Fatal("movement continued after Stop")
				}
			})
		})
	}
}

func startRefillEngine(t *testing.T, peer *refillPeer) (*Engine, MotionTarget) {
	t.Helper()
	owner, err := transport.NewCloudRESTTransport(transport.CloudPrerequisites{
		ApplicationID: "fixture", ConnectionKey: "inertPeer", FirmwareMajor: 4, APIMajor: 3, HSPAvailable: true,
	}, transport.CloudBuildOptions{}, transport.CloudEndpointConfig{BaseURL: "http://127.0.0.1/"}, &http.Client{Transport: peer})
	if err != nil {
		t.Fatal(err)
	}
	engine, err := NewEngine(EngineOptions{Transport: owner})
	if err != nil {
		t.Fatal(err)
	}
	target := MotionTarget{PatternID: PatternFullSweeps, SpeedPercent: 25}
	if _, err = engine.Start(t.Context(), target, config.DefaultSettings().Motion); err != nil {
		t.Fatal(err)
	}
	return engine, target
}

// checkRefillOutcome asserts the run survived the delayed refill, starved only
// when the delay exceeded the margin, re-anchored once if it did, and left the
// engine clock at or just ahead of the device playhead. It then stops the run.
func checkRefillOutcome(t *testing.T, engine *Engine, peer *refillPeer, starves bool) {
	t.Helper()
	t.Logf("previous-tail margin at acceptance: %d ms, later minimum: %d ms, starved replies: %d, clock reads: %d",
		peer.atArrival, peer.laterMargin, peer.starvedReplies, peer.clockReads)
	if (peer.atArrival < 0) != starves || !engine.Snapshot().Running {
		t.Fatal("refill arrival disagrees with the margin, or starvation ended the run")
	}
	if starves && (peer.starvedReplies != 1 || peer.clockReads != 1 || peer.laterMargin < 0) {
		t.Fatal("recovery must re-anchor once and never starve the device again")
	}
	if !starves && (peer.starvedReplies != 0 || peer.clockReads != 0) {
		t.Fatal("a refill inside the margin must not starve or read the clock")
	}
	engine.mu.Lock()
	drift := engine.estimatedPlaybackMillisLocked(engine.now()) - peer.playhead(time.Now())
	engine.mu.Unlock()
	if drift < 0 || drift > 50 {
		t.Fatalf("engine clock is %d ms from the device playhead; it must be at or just ahead", drift)
	}
	if _, err := engine.Stop(t.Context(), "done"); err != nil {
		t.Fatal(err)
	}
}

func retargetDuringCloudRefill(t *testing.T, engine *Engine, target MotionTarget, delay time.Duration) {
	t.Helper()
	edited := make(chan error, 1)
	target.SpeedPercent = 35
	go func() {
		_, err := engine.ApplyTarget(t.Context(), target, "new pace")
		edited <- err
	}()
	synctest.Wait()
	select {
	case err := <-edited:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(delay + 200*time.Millisecond):
		t.Fatal("retarget stalled behind an acknowledged refill")
	}
	engine.mu.Lock()
	handoff := engine.plan.HandoffMillis - engine.estimatedPlaybackMillisLocked(engine.now())
	bound := engine.refillLeadMillisLocked() + int64(engine.chunkSize)*engine.sampleInterval.Milliseconds()
	engine.mu.Unlock()
	if engine.Snapshot().Target.SpeedPercent != 35 || handoff > bound {
		t.Fatalf("retarget missed the bounded interactive handoff: lead=%d bound=%d", handoff, bound)
	}
}

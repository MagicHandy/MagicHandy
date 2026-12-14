package motion

import (
	"math"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

func followStroke(low, high float64) func(int64) float64 {
	return func(ms int64) float64 {
		return low + (high-low)*(1-math.Cos(2*math.Pi*float64(ms)/1000))/2
	}
}

// A 15-45% follow range under a 40% Max spans about two steps of a
// 20-step motor. A narrow mid-band stroke then rounds to one level, as in
// the linked Creative v2 simulation that held one level for 24.8 s.
func TestFollowPreviewFindsARangeThatRoundsFlat(t *testing.T) {
	depth := VibrationResolution{Steps: 20, MaxPercent: 40,
		Profile: vibration.Profile{Follow: vibration.FollowDepth, DepthEnd: vibration.DepthTip}}
	narrow := VibrationSpec{Mode: "follow", MinPercent: 15, MaxPercent: 45}
	wide := VibrationSpec{Mode: "follow", MinPercent: 0, MaxPercent: 100}
	if got := depth.followPreview(narrow, 30000, followStroke(40, 62)); got != 1 {
		t.Fatalf("narrow depth follow previews %d levels, want 1", got)
	}
	if got := depth.followPreview(wide, 30000, followStroke(5, 95)); got < 5 {
		t.Fatalf("wide depth follow previews %d levels", got)
	}
	// Even near the tip the narrow range stays on one step. Only a stroke
	// across most of the depth crosses steps with it.
	if got := depth.followPreview(narrow, 30000, followStroke(70, 100)); got != 1 {
		t.Fatalf("tip-side follow previews %d levels", got)
	}
	if got := depth.followPreview(narrow, 30000, followStroke(5, 95)); got < 2 {
		t.Fatalf("full-depth narrow follow previews %d levels", got)
	}
	low, high := FollowSpeedBand(config.DefaultSettings().Motion)
	speed := depth
	speed.Profile = vibration.Profile{Follow: vibration.FollowSpeed, SpeedLow: low, SpeedHigh: high}
	if flat, full := speed.followPreview(narrow, 30000, followStroke(10, 90)), speed.followPreview(wide, 30000, followStroke(10, 90)); full <= flat {
		t.Fatalf("speed follow preview: narrow %d, wide %d", flat, full)
	}
	for name, preview := range map[string]int{
		"not follow":     depth.followPreview(VibrationSpec{Mode: "wave", MinPercent: 15, MaxPercent: 45, PeriodSeconds: 2}, 30000, followStroke(5, 95)),
		"model level":    depth.followPreview(VibrationSpec{Mode: "follow"}, 30000, followStroke(5, 95)),
		"unknown motor":  VibrationResolution{MaxPercent: 40}.followPreview(wide, 30000, followStroke(5, 95)),
		"no stroker":     depth.followPreview(wide, 30000, nil),
		"session start":  depth.followPreview(narrow, 0, followStroke(40, 62)) - 1,
		"out of the box": depth.followPreview(narrow, 30000, func(int64) float64 { return 140 }) - 1,
	} {
		if preview != 0 {
			t.Errorf("%s: preview %d", name, preview)
		}
	}
}

func TestRecentVibrationPreviewsFollowFromThePlayingStroke(t *testing.T) {
	settings := config.DefaultSettings().Motion
	spec := DefaultFlowSpec()
	spec.MinPercent, spec.MaxPercent, spec.RangeFloorPercent = 42, 62, 10
	target, err := FlowTarget(spec, settings)
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{running: true, startedAt: time.Unix(0, 0), now: func() time.Time { return time.Unix(30, 0) }}
	e.plan = NewMotionPlan("narrow", target, settings, 0, 0, time.Unix(0, 0))
	e.SetVibrationResolution(VibrationResolution{Steps: 20, MaxPercent: 40,
		Profile: vibration.Profile{Follow: vibration.FollowDepth, DepthEnd: vibration.DepthTip}})
	e.setVibrationLocked(VibrationSpec{Mode: "follow", MinPercent: 15, MaxPercent: 45}, 0)
	if r := e.RecentVibration(); len(r) != 1 || r[0].PreviewLevels != 1 {
		t.Fatalf("narrow follow history %+v", r)
	}
	// History keeps the estimate made against the stroke it played over.
	e.setVibrationLocked(VibrationSpec{Mode: "follow", MinPercent: 0, MaxPercent: 100}, 20000)
	wide, err := FlowTarget(DefaultFlowSpec(), settings)
	if err != nil {
		t.Fatal(err)
	}
	e.plan = NewMotionPlan("wide", wide, settings, 0, 0, time.Unix(0, 0))
	r := e.RecentVibration()
	if len(r) != 2 || r[0].PreviewLevels != 1 || r[1].PreviewLevels < 2 {
		t.Fatalf("follow history %+v", r)
	}
	// Without a stroker path there is nothing to preview.
	e.plan = MotionPlan{}
	if r := e.RecentVibration(); r[len(r)-1].PreviewLevels != 0 {
		t.Fatalf("previewed without a stroker: %+v", r)
	}
}

package transport

import (
	"errors"
	"math"

	"github.com/mapledaemon/MagicHandy/internal/companion"
)

// MaxVibrationFramePoints bounds one engine-sampled vibration envelope frame.
// 128 points covers up to 5.5 s ahead plus 0.5 s behind at 50 ms step so linked
// Cloud sessions keep the vibrator buffered across Cloud REST latency spikes.
const MaxVibrationFramePoints = 128

// The engine supplies already-sampled drive. The owner never creates a pattern.
func vibrationFrameTimeline(frame *VibrationFrame) (companion.Timeline, error) {
	var next companion.Timeline
	if frame == nil {
		return next, nil
	}
	if len(frame.Points) > MaxVibrationFramePoints || (!frame.Follow && len(frame.Points) < 2) || (frame.Follow && len(frame.Points) != 0) {
		return next, errors.New("invalid vibration frame size")
	}
	if !validFollowRange(frame) {
		return next, errors.New("vibration follow range must satisfy 0 <= min <= max <= 100")
	}
	points := make([]companion.Point, len(frame.Points))
	for i, point := range frame.Points {
		if math.IsNaN(point.LevelPercent) || math.IsInf(point.LevelPercent, 0) || point.LevelPercent < 0 || point.LevelPercent > 100 {
			return next, errors.New("vibration frame level must be finite and within 0..100")
		}
		if point.TimeMillis < 0 || (i > 0 && point.TimeMillis <= frame.Points[i-1].TimeMillis) {
			return next, errors.New("vibration frame times must be nonnegative and strictly increasing")
		}
		points[i] = companion.Point{TimeMillis: point.TimeMillis, Position: point.LevelPercent}
	}
	if !frame.Follow {
		if err := next.Append(points); err != nil {
			return next, err
		}
	}
	return next, nil
}

func (v *IntifaceVibrator) applyVibrationFrameLocked(frame *VibrationFrame, next companion.Timeline) {
	if frame == nil {
		return
	}
	if frame.Revision != v.stream.vibrationRevision {
		v.invalidateOutputLocked()
		v.addEventLocked("envelope_changed", 0, nil)
	}
	v.stream.vibrationRevision = frame.Revision
	v.stream.independent = !frame.Follow
	v.stream.followRange = frame.Follow && frame.FollowMaxPercent > 0
	v.stream.followLow, v.stream.followHigh = frame.FollowMinPercent/100, frame.FollowMaxPercent/100
	v.stream.vibration = next
	v.signalLocked()
}

// validFollowRange accepts a follow frame's range in percent of Max; other
// frames carry none.
func validFollowRange(frame *VibrationFrame) bool {
	low, high := frame.FollowMinPercent, frame.FollowMaxPercent
	if math.IsNaN(low) || math.IsNaN(high) || low < 0 || high > 100 || low > high {
		return false
	}
	return frame.Follow || (low == 0 && high == 0)
}

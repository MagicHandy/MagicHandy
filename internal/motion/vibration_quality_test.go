package motion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/companion"
	"github.com/mapledaemon/MagicHandy/internal/vibration"
)

// Capture the engine's actual frame and the renderer's motor steps. Inert
// timeline only. No pacer, network or second pattern generator.
type vibrationReview struct {
	Spec    VibrationSpec `json:"spec"`
	Ceiling int           `json:"ceiling_percent"`
	PhaseMS int           `json:"tick_offset_ms"`
	Drive   []float64     `json:"drive_percent_of_max"`
	Steps   []int         `json:"motor_steps"`
}

func TestIndependentVibrationResolution(t *testing.T) {
	var rows []vibrationReview
	for _, mode := range []string{"wave", "pulse"} {
		for _, period := range []float64{.5, 1, 2, 4, 8} {
			for _, band := range [][2]int{{40, 50}, {20, 60}, {10, 90}} {
				spec := VibrationSpec{Mode: mode, MinPercent: band[0], MaxPercent: band[1], PeriodSeconds: period}
				for _, ceiling := range []int{20, 40, 80} {
					for _, offset := range []int{0, 50} {
						rows = append(rows, reviewVibrationSteps(t, spec, ceiling, offset))
					}
				}
			}
		}
	}
	if path := os.Getenv("MAGICHANDY_VIBRATION_RESOLUTION_REPORT"); path != "" {
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = root.Close() }()
		if err := root.WriteFile(filepath.Base(path), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func reviewVibrationSteps(t *testing.T, spec VibrationSpec, ceiling, offset int) vibrationReview {
	t.Helper()
	return reviewMotorResolution(t, spec, ceiling, offset, 20, 20000)
}

func reviewMotorResolution(t *testing.T, spec VibrationSpec, ceiling, offset, motorSteps, duration int) vibrationReview {
	t.Helper()
	row := vibrationReview{Spec: spec, Ceiling: ceiling, PhaseMS: offset}
	e := &Engine{}
	e.setVibrationLocked(spec, 0)
	var timeline companion.Timeline
	renderer := vibration.NewRenderer(vibration.Profile{})
	renderer.Restart(0)
	limit := float64(ceiling) / 100
	last := -1
	distinct := map[int]bool{}
	for ms := 0; ms < duration; ms += 100 {
		if ms%1000 == 0 {
			timeline.Prune(int64(ms) - 2000)
			frame := e.vibrationFrameLocked(int64(ms))
			points := make([]companion.Point, len(frame.Points))
			for i, p := range frame.Points {
				points[i] = companion.Point{TimeMillis: p.TimeMillis, Position: p.LevelPercent}
			}
			if err := timeline.Append(points); err != nil {
				t.Fatal(err)
			}
		}
		drive, ok := renderer.DriveEnvelope(&timeline, float64(ms+offset))
		if !ok {
			t.Fatal("missing vibration coverage")
		}
		step := vibration.Quantize(drive*limit, motorSteps, last, limit)
		if step < 0 || step*100 > ceiling*motorSteps {
			t.Fatalf("motor step %d outside Max %d", step, ceiling)
		}
		row.Drive = append(row.Drive, drive*100)
		row.Steps = append(row.Steps, step)
		last = step
		if ms >= vibration.FadeMillis {
			distinct[step] = true
		}
	}
	if ceiling >= 40 && spec.MaxPercent-spec.MinPercent >= 40 && spec.PeriodSeconds >= 2 && len(distinct) < 2 {
		t.Fatalf("broad envelope collapsed: %+v at Max %d", spec, ceiling)
	}
	return row
}

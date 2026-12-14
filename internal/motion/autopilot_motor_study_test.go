//go:build magichandy_labs

package motion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Exercise the production envelope, smoothing and quantizer. Keep the
// test clock synthetic so a ten-minute replay needs no wall-clock wait.
func TestAutopilotMotorResolution(t *testing.T) {
	path := os.Getenv("MAGICHANDY_AUTOPILOT_MOTORS")
	if path == "" {
		t.Skip("set MAGICHANDY_AUTOPILOT_MOTORS to a fresh report file")
	}
	var rows []motorStudyRow
	measure := func(s VibrationSpec, limit, offset, steps, ms int) {
		t.Helper()
		if err := s.Validate(); err != nil {
			t.Fatal(err)
		}
		v := reviewMotorResolution(t, s, limit, offset, steps, ms)
		report := motorStudyRow{Vibration: v, Resolution: steps, AccentSurvived: true}
		report.measurePeaks(s, v, steps, limit)
		report.measurePlateau(t, s, v)
		resolution := VibrationResolution{Steps: steps, MaxPercent: limit}
		record := resolution.summarize(&vibrationPlan{spec: s}, int64(min(ms, 30000)))
		report.MergeWarning = record.AccentMerged
		report.EstimatedPositiveMS = record.PositivePlateauMS
		report.PreviewLevels = record.PreviewLevels
		settled := map[int]bool{}
		first := max(30, int(s.PeriodSeconds*20))
		for _, value := range v.Steps[first:] {
			settled[value] = true
		}
		report.SettledLevels = len(settled)
		if s.Mode == "wave" && s.MaxPercent == 50 && len(settled) == 1 && record.PreviewLevels != 1 {
			t.Errorf("missed steady wave %v under %d at %d steps", s, limit, steps)
		}
		rows = append(rows, report)
	}
	runMotorCombinations(measure)
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	f, err := root.OpenFile(filepath.Base(path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := json.NewEncoder(f).Encode(rows); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d quantized outputs", len(rows))
}

type motorStudyRow struct {
	PreviewLevels, SettledLevels   int
	MergeWarning                   bool
	EstimatedPositiveMS            int
	Vibration                      vibrationReview
	Resolution                     int
	Peaks                          []int
	Missed, PlateauMS, LargestJump int
	AccentSurvived                 bool
}

func (x *motorStudyRow) measurePeaks(s VibrationSpec, v vibrationReview, steps, limit int) {
	period := int(s.PeriodSeconds * 10)
	active := period * (100 - s.RestPercent) / 100
	beat := active / max(1, s.Beats)
	floor := steps * limit * s.MinPercent / 10000
	for i := 1; i <= 5; i++ {
		x.LargestJump = max(x.LargestJump, max(v.Steps[i]-v.Steps[i-1], v.Steps[i-1]-v.Steps[i]))
	}
	for i := period; i < period+active; i += beat {
		peak := 0
		for _, q := range v.Steps[i : i+beat] {
			peak = max(peak, q)
		}
		if peak <= floor {
			x.Missed++
		}
		if n := len(x.Peaks); n > 0 {
			prev := x.Peaks[n-1]
			switch s.Accent {
			case "build":
				x.AccentSurvived = x.AccentSurvived && prev < peak
			case "fade":
				x.AccentSurvived = x.AccentSurvived && prev > peak
			case "first":
				x.AccentSurvived = x.AccentSurvived && (n == 1 && prev > peak || n > 1 && prev == peak)
			}
		}
		x.Peaks = append(x.Peaks, peak)
	}

}
func (x *motorStudyRow) measurePlateau(t *testing.T, s VibrationSpec, v vibrationReview) {
	period := int(s.PeriodSeconds * 10)
	active := period * (100 - s.RestPercent) / 100
	plateau := 0
	for i := period; i < len(v.Steps); i++ {
		if i%period >= active {
			if s.MinPercent == 0 && v.Steps[i] != 0 {
				t.Errorf("nonzero commanded rest at %d: %v", i, s)
				break
			}
			plateau = 0
			continue
		}
		if v.Steps[i] == 0 || v.Steps[i] != v.Steps[i-1] {
			plateau = 0
		}
		if v.Steps[i] > 0 {
			plateau += 100
		}
		x.PlateauMS = max(x.PlateauMS, plateau)
	}

}
func runMotorCombinations(measure func(VibrationSpec, int, int, int, int)) {
	for _, limit := range []int{20, 40} {
		for _, steps := range []int{20, 100} {
			for _, offset := range []int{0, 25, 50, 75} {
				for _, mode := range []string{"pulse", "wave"} {
					for _, accent := range []string{"even", "first", "build", "fade"} {
						for _, beats := range []int{1, 2, 3, 4, 5, 6} {
							if beats == 1 && accent != "even" {
								continue
							}
							for _, rise := range []int{20, 50, 80} {
								measure(VibrationSpec{Mode: mode, MinPercent: 10, MaxPercent: 80, Beats: beats, Accent: accent, RisePercent: rise, PeriodSeconds: float64(beats)}, limit, offset, steps, 20000)
							}
						}
					}
				}
				measure(VibrationSpec{Mode: "pulse", MaxPercent: 55, PeriodSeconds: 2, Beats: 2, RestPercent: 50}, limit, offset, steps, 20000)
				measure(VibrationSpec{Mode: "wave", MinPercent: 10, MaxPercent: 90, PeriodSeconds: 8}, limit, offset, steps, 20000)
				for _, period := range []float64{2, 4, 6, 8, 12} {
					for _, floor := range []int{10, 25, 35} {
						measure(VibrationSpec{Mode: "wave", MinPercent: floor, MaxPercent: 50, PeriodSeconds: period}, limit, offset, steps, 60000)
					}
				}
				for _, accent := range []string{"build", "fade"} {
					measure(VibrationSpec{Mode: "pulse", MinPercent: 10, MaxPercent: 80, Beats: 3, Accent: accent, PeriodSeconds: 4, RestPercent: 25}, limit, offset, steps, 600000)
				}
			}
		}
	}

}

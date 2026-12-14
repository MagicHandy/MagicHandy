package motion

import (
	"math"
	"testing"
	"time"
)

func TestVibrationPhrases(t *testing.T) {
	for _, mode := range []string{"wave", "pulse"} {
		for _, accent := range []string{"even", "build", "fade", "first"} {
			for _, rise := range []int{20, 50, 80} {
				s := VibrationSpec{Mode: mode, MinPercent: 10, MaxPercent: 90, Beats: 3, Accent: accent, PeriodSeconds: 4, RestPercent: 25, RisePercent: rise}
				if err := s.Validate(); err != nil {
					t.Fatal(err)
				}
				plan := vibrationPlan{spec: s}
				var peaks [3]float64
				for i := range peaks {
					if v := plan.LevelAt(int64(i * 1000)); v != 10 {
						t.Fatal("missed floor", v)
					}
					peaks[i] = plan.LevelAt(int64(i*1000 + rise*10))
				}
				want := map[string][3]float64{"even": {90, 90, 90}, "build": {42, 66, 90}, "fade": {90, 66, 42}, "first": {90, 54, 54}}[accent]
				for i := range peaks {
					if math.Abs(peaks[i]-want[i]) > 1e-8 {
						t.Fatalf("wrong peaks for %+v: %v", s, peaks)
					}
				}
				for ms := int64(0); ms <= 4000; ms += 5 {
					y := plan.LevelAt(ms)
					if y < 10 || y > 90 || math.IsNaN(y) || (ms >= 3000 && y != 10) || math.Abs(y-plan.LevelAt(ms+4000)) > 1e-9 {
						t.Fatalf("bad group %+v at %d: %g", s, ms, y)
					}
				}
			}
		}
	}
}

func TestVibrationPhraseRejectsImpossibleTimingAndUnsupportedControls(t *testing.T) {
	for _, s := range []VibrationSpec{
		{Mode: "wave", PeriodSeconds: 1, Beats: 3},
		{Mode: "pulse", PeriodSeconds: 2, Beats: 2, RestPercent: 51},
		{Mode: "pulse", PeriodSeconds: 3, Beats: -1},
		{Mode: "pulse", PeriodSeconds: 30, Beats: 7},
		{Mode: "wave", PeriodSeconds: 4, RestPercent: -1},
		{Mode: "wave", PeriodSeconds: 4, RestPercent: 76},
		{Mode: "pulse", PeriodSeconds: 2, RisePercent: 19},
		{Mode: "pulse", PeriodSeconds: 2, RisePercent: 81},
		{Mode: "wave", PeriodSeconds: 4, Accent: "first"},
		{Mode: "wave", PeriodSeconds: 4, Accent: "invented"},
		{Mode: "off", Restart: true}, {Mode: "follow", Beats: 2}, {Mode: "steady", RestPercent: 20},
	} {
		if s.Validate() == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}

func TestVibrationPhaseAndHistory(t *testing.T) {
	for _, offset := range []int{-300, 0, 300} {
		e := &Engine{running: true, startedAt: time.Unix(0, 0), now: func() time.Time { return time.Unix(45, 0) }}
		e.SetVibrationResolution(VibrationResolution{Steps: 20, MaxPercent: 40, OffsetMillis: offset})
		wave := VibrationSpec{Mode: "wave", MinPercent: 10, MaxPercent: 75, PeriodSeconds: 4}
		pulse := VibrationSpec{Mode: "pulse", MinPercent: 10, MaxPercent: 75, PeriodSeconds: 3}
		e.setVibrationLocked(wave, 0)
		e.setVibrationLocked(pulse, 6000+int64(offset))
		if q := e.vibrationResolution.step(e.vibration.LevelAt(6000), -1); q != 6 {
			t.Fatalf("abrupt peak loss with offset %d: %d", offset, q)
		}
		active := e.vibration
		e.setVibrationLocked(pulse, 7500)
		if active != e.vibration {
			t.Fatal("echo restarted pattern")
		}
		pulse.Restart = true
		e.setVibrationLocked(pulse, 8000)
		if e.vibration.LevelAt(8000) != 10 || e.plan.Target.Vibration.Restart {
			t.Fatal("restart lost or persisted")
		}
		e.setVibrationLocked(VibrationSpec{Mode: "wave", MaxPercent: 15, PeriodSeconds: 2}, 10000)
		if e.vibration.LevelAt(10000) > 15 {
			t.Fatal("exceeded lowered range")
		}
		e.setVibrationLocked(VibrationSpec{Mode: "off"}, 10500)
		if e.vibration.LevelAt(10500) != 0 {
			t.Fatal("delayed off")
		}
		e.setVibrationLocked(wave, 13000)
		r := e.RecentVibration()
		if len(r) != 4 || r[3].Spec != wave || r[3].PreviewLevels < 3 || r[3].Levels < 3 || r[3].PlateauMS <= 0 || r[3].Seconds != 32 {
			t.Fatalf("history %+v", r)
		}
		r[0].Seconds = -1
		if e.RecentVibration()[0].Seconds < 0 {
			t.Fatal("history storage escaped")
		}
		e.running = false
		if e.RecentVibration() != nil {
			t.Fatal("history leaked across stop")
		}
		e.vibration = nil
		e.setVibrationLocked(wave, 0)
		if len(e.vibrationHistory) > 0 {
			t.Fatal("new session inherited history")
		}
	}
}

func TestVibrationPhraseMotorOutput(t *testing.T) {
	for _, offset := range []int{0, 25, 50, 75} {
		double := VibrationSpec{Mode: "pulse", MaxPercent: 55, PeriodSeconds: 2, Beats: 2, RestPercent: 50}
		e := &Engine{}
		e.setVibrationLocked(double, 0)
		if len(e.vibrationFrameLocked(1099).Points) > 64 {
			t.Fatal("frame exceeds transport size")
		}
		v := reviewVibrationSteps(t, double, 40, offset)
		for i := 20; i < 200; i += 20 {
			beats := 0
			for k, step := range v.Steps[i : i+20] {
				if k >= 10 && step != 0 {
					t.Fatalf("unsilent rest at %d", k)
				}
				if step > 0 && (k == 0 || v.Steps[i+k-1] == 0) {
					beats++
				}
			}
			if beats != 2 {
				t.Fatalf("lost pair at offset %d: %v", offset, v.Steps[i:i+20])
			}
		}
	}
}

func TestVibrationMotorAccents(t *testing.T) {
	for _, offset := range []int{0, 25, 50, 75} {
		for _, accent := range []string{"build", "first", "fade"} {
			s := VibrationSpec{Mode: "pulse", MinPercent: 10, MaxPercent: 80, PeriodSeconds: 4, Beats: 3, RestPercent: 25, Accent: accent}
			r := reviewVibrationSteps(t, s, 40, offset)
			peaks := [3]int{}
			for i, step := range r.Steps[40:70] {
				peaks[i/10] = max(peaks[i/10], step)
			}
			a, b, c := peaks[0], peaks[1], peaks[2]
			if (accent == "build" && (a >= b || b >= c)) || (accent == "fade" && (a <= b || b <= c)) || (accent == "first" && (a <= b || b != c)) {
				t.Fatalf("collapsed %s: %v", accent, peaks)
			}
		}
	}
}

func BenchmarkVibrationRetarget(b *testing.B) {
	r := VibrationResolution{Steps: 20, MaxPercent: 40}
	old := vibrationPlan{spec: VibrationSpec{Mode: "pulse", MinPercent: 20, MaxPercent: 80, PeriodSeconds: 4}}
	next := VibrationSpec{Mode: "wave", MinPercent: 10, MaxPercent: 70, PeriodSeconds: 30}
	for b.Loop() {
		r.entryPhase(old, next, 5300)
	}
}

func TestVibrationPhrasePreviewWarnsWhenAccentsMerge(t *testing.T) {
	for _, accent := range []string{"build", "fade", "first", "even"} {
		spec := VibrationSpec{Mode: "pulse", MinPercent: 10, MaxPercent: 80, PeriodSeconds: 6, Beats: 6, Accent: accent}
		for _, steps := range []int{20, 100} {
			for _, phase := range []int64{0, 73, 1150, 5800} {
				p := vibrationPlan{spec: spec, phaseMillis: phase}
				res := VibrationResolution{Steps: steps, MaxPercent: 20}
				row := res.summarize(&p, 2000)
				if row.PreviewLevels < 2 || row.AccentMerged != (steps == 20 && (accent == "build" || accent == "fade")) {
					t.Fatalf("steps %d phase %d preview %+v", steps, phase, row)
				}
				if p.spec != spec || p.phaseMillis != phase {
					t.Fatal("preview changed applied envelope")
				}
			}
		}
	}
}

func TestVibrationPlateauExcludesRestsAndSilence(t *testing.T) {
	r := VibrationResolution{Steps: 20, MaxPercent: 20}
	for _, tc := range []struct {
		mode                        string
		floor, peak, rest, expected int
	}{
		{"wave", 15, 18, 0, 8000}, {"wave", 15, 18, 75, 2000}, {"wave", 0, 0, 0, 0},
		{"steady", 70, 70, 0, 0}, {"off", 0, 0, 0, 0},
	} {
		s := VibrationSpec{Mode: tc.mode, MinPercent: tc.floor, MaxPercent: tc.peak, RestPercent: tc.rest}
		if s.cyclic() {
			s.PeriodSeconds = 8
		}
		if err := s.Validate(); err != nil {
			t.Fatal(err)
		}
		got := r.summarize(&vibrationPlan{spec: s, fromMillis: 125, phaseMillis: 3000}, 8125)
		if got.PositivePlateauMS != tc.expected || got.PlateauMS != 8000 {
			t.Errorf("%v produced %+v", s, got)
		}
	}
}

func TestVibrationPreviewSettlesAcrossCycles(t *testing.T) {
	for _, period := range []float64{2, 4, 6, 8, 12} {
		wave := VibrationSpec{Mode: "wave", PeriodSeconds: period, MinPercent: 35, MaxPercent: 50}
		resolution := VibrationResolution{Steps: 20, MaxPercent: 20}
		for _, tc := range []struct{ floor, want int }{{35, 1}, {25, 2}} {
			wave.MinPercent = tc.floor
			row := resolution.summarize(&vibrationPlan{spec: wave}, 30000)
			if row.PreviewLevels != tc.want || row.Spec != wave {
				t.Errorf("expected %d settled steps, got %+v", tc.want, row)
			}
		}
	}
}

package chat

import (
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func TestVibrationPhraseContract(t *testing.T) {
	caps := Capabilities{AdvancedMotion: true, Motion: true, MotionMode: MotionModeLayered}
	state := MotionContext{MotionMode: MotionModeLayered, Outputs: &OutputContext{Vibrator: &VibrationContext{Independent: true, Ready: true}}}
	const input = `{"vibration":{"mode":"pulse","min_percent":0,"max_percent":60,"period_seconds":2,"beats":2,"accent":"first","rest_percent":50,"rise_percent":60,"restart":true}}`
	_, spec, err := takeVibration(input, caps, state)
	if err != nil || spec == nil || spec.Beats != 2 || spec.Accent != "first" || spec.RestPercent != 50 || spec.RisePercent != 60 || !spec.Restart {
		t.Fatalf("phrase %+v: %v", spec, err)
	}
	for from, to := range map[string]string{`"beats":2`: `"beats":0`, `"rise_percent":60`: `"rise_percent":null`, `"restart":true`: `"motor":1`, `"accent":"first"`: `"accent":"even","accent":"first"`, `"rest_percent":50`: `"rest_percent":51`, `"pulse"`: `"steady"`} {
		if _, _, err := takeVibration(strings.Replace(input, from, to, 1), caps, state); err == nil {
			t.Fatalf("accepted %s", to)
		}
	}
	for _, available := range []bool{true, false} {
		state.Outputs.Vibrator.Stopped = !available
		schema, err := llm.OpenAISchema(InteractiveResponseSchema(nil, caps, &state))
		if err != nil || strings.Contains(string(schema), `"rest_percent"`) != available {
			t.Fatalf("unexpected available=%t: %v", available, err)
		}
	}
}

func TestVibrationVarietyFactsAreScopedToPlayedRhythms(t *testing.T) {
	wave := motion.VibrationRecord{Spec: motion.VibrationSpec{Mode: "wave", MinPercent: 15, MaxPercent: 18, PeriodSeconds: 3}, PreviewLevels: 1}
	pulse := wave
	pulse.Spec.Mode = "pulse"
	v := &VibrationContext{Independent: true, Ready: true, Recent: []motion.VibrationRecord{wave, pulse, wave}}
	var b strings.Builder
	writeVibrationPlanningFacts(&b, v, true)
	for _, part := range []string{"one motor level", "same floor (15%", "developing the current shape"} {
		if !strings.Contains(b.String(), part) {
			t.Fatal(b.String())
		}
	}
	b.Reset()
	writeVibrationPlanningFacts(&b, v, false)
	if strings.Contains(b.String(), "last three") {
		t.Fatal("speech got variation advice")
	}
	v.Recent = append(v.Recent, motion.VibrationRecord{Spec: motion.VibrationSpec{Mode: "off"}})
	b.Reset()
	writeVibrationVarietyFacts(&b, v)
	if b.Len() != 0 {
		t.Fatal("off got variation advice")
	}
}

func TestVibrationGroupHistorySkipsSingleSwells(t *testing.T) {
	var b strings.Builder
	build := motion.VibrationRecord{Spec: motion.VibrationSpec{Mode: "pulse", Beats: 3, Accent: "build"}}
	wave := motion.VibrationRecord{Spec: motion.VibrationSpec{Mode: "wave"}}
	writeRecentAccents(&b, []motion.VibrationRecord{build, wave, build, wave})
	if !strings.Contains(b.String(), "used build") {
		t.Fatal(b.String())
	}
	b.Reset()
	fade := build
	fade.Spec.Accent = "fade"
	writeRecentAccents(&b, []motion.VibrationRecord{build, build, wave, fade})
	if b.Len() != 0 {
		t.Fatal("stale guidance")
	}
}

func TestLinkedVibrationHoldsPreserveOnlyRequestedOutputs(t *testing.T) {
	for _, mode := range []MotionMode{MotionModeLayered, MotionModeCreativeV2} {
		c := Capabilities{Motion: true, MotionMode: mode, AdvancedMotion: true}
		s := &MotionContext{Outputs: &OutputContext{Strokers: 1, Vibrator: &VibrationContext{Ready: true, Independent: true}}}
		msg := motionContinuation(c, s)
		empty, ordinary := `"edits":{}`, LayeredContinuationMessage()
		if mode == MotionModeCreativeV2 {
			empty, ordinary = `"edits":[]`, CreativeV2ContinuationMessage()
		}
		if !strings.Contains(msg, empty) || !strings.Contains(msg, "during that linear hold") || strings.Contains(msg, "change nothing, not even speed") {
			t.Fatal("conflicting hold instructions")
		}
		s.Outputs.Vibrator.Stopped = true
		if motionContinuation(c, s) != ordinary {
			t.Fatal("unavailable output received independent guidance")
		}
		s.Outputs.Vibrator.Stopped = false
		s.Outputs.Strokers = 0
		if motionContinuation(c, s) != ordinary {
			t.Fatal("sole vibrator received linked guidance")
		}
	}
}

func TestVibrationPhrasePreviewAdviceOnlyForPlanning(t *testing.T) {
	v := &VibrationContext{Ready: true, Independent: true, Recent: []motion.VibrationRecord{
		{Spec: motion.VibrationSpec{Mode: "wave", Beats: 5, Accent: "build"}, PreviewLevels: 3, AccentMerged: true},
	}}
	for _, planning := range []bool{false, true} {
		var b strings.Builder
		writeVibrationPlanningFacts(&b, v, planning)
		if got := strings.Contains(b.String(), "round distinct beat peaks together"); got != planning {
			t.Fatalf("planning=%v: %s", planning, b.String())
		}
	}
}

func TestVibrationPhraseLongStepAdvice(t *testing.T) {
	v := &VibrationContext{Ready: true, Independent: true, Recent: []motion.VibrationRecord{
		{Spec: motion.VibrationSpec{Mode: "wave", PeriodSeconds: 8}, PreviewLevels: 3, PlateauMS: 5200},
	}}
	for _, ms := range []int{0, 2000, 2300} {
		v.Recent[0].PositivePlateauMS = ms
		for _, plan := range []bool{false, true} {
			var b strings.Builder
			writeVibrationPlanningFacts(&b, v, plan)
			if strings.Contains(b.String(), "2.3s outside rests") != (ms == 2300 && plan) {
				t.Fatal(b.String())
			}
		}
	}
}

func TestVibrationPhraseLinkedWriteAgeScope(t *testing.T) {
	v := &VibrationContext{Ready: true, Independent: true, Follow: "depth", Current: &motion.VibrationSpec{Mode: "follow"}, PositiveWriteAgeMS: 15000}
	s := &MotionContext{Running: true, Outputs: &OutputContext{Strokers: 1, Vibrator: v}}
	c := Capabilities{Motion: true, MotionMode: MotionModeLayered, AdvancedMotion: true}
	check := func(want bool) {
		t.Helper()
		if strings.Contains(motionContinuation(c, s), "positive motor command") != want {
			t.Fatalf("unexpected guidance for %+v", v)
		}
	}
	check(true)
	v.PositiveWriteAgeMS = 2000
	check(false)
	v.PositiveWriteAgeMS = 2300
	s.Paused = true
	check(false)
	s.Paused = false
	v.Stopped = true
	check(false)
	v.Stopped = false
	v.Follow = "steady"
	check(false)
	v.Follow = "depth"
	v.Current.Mode = "wave"
	check(false)
	v.Current.Mode = "follow"
	s.Outputs.Strokers = 0
	check(false)
}

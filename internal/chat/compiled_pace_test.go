package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func TestFreshLayeredScoreKeepsPaceNearSettingWithDrift(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	score := DefaultLayeredScore(40)
	score.MinPercent, score.MaxPercent, score.RangeFloorPercent = 14, 82, 68
	if score.PaceVariationPercent == 0 || len(score.Layers) == 0 {
		t.Fatal("default lost variation")
	}
	for _, seed := range []uint32{17, 841, 139, 7231} {
		score.Seed = seed
		target, err := motion.FlowTarget(score, settings)
		if err != nil {
			t.Fatal(err)
		}
		p := motion.NewMotionPlan("default", target, settings, 0, 0, time.Time{})
		if rate := p.Perceptual.Pace.EffectivePercent; rate < 37 || rate >= 40 {
			t.Fatalf("seed %d default pace %.2f", seed, rate)
		}
	}
}

func TestContinuousPlannerCanDistinguishSettingAndEffectiveTravel(t *testing.T) {
	prompt, state := richAutopilotInput()
	pace := motion.PaceSummary{RequestedPercent: 35, EffectivePercent: 18.42}
	prompt.CommandedPace = pace
	state.CommandedSummary = &motion.PerceptualSummary{Pace: pace}
	caps := Capabilities{Motion: true, MotionMode: MotionModeLayered, IntermediateMotion: true}
	for _, line := range []string{AutopilotMotionMessage(prompt), motionContextInstructions(state, caps, nil)} {
		if !strings.Contains(line, "Speed setting 35%") || !strings.Contains(line, "equivalent to 18.4%") || !strings.Contains(line, "deltas to the setting") {
			t.Fatal("missing pace feedback")
		}
	}
	state.Outputs = &OutputContext{Vibrator: &VibrationContext{}}
	prompt.SoloVibrator = state.Outputs.Vibrator
	if strings.Contains(AutopilotMotionMessage(prompt), "Speed setting") || strings.Contains(motionContextInstructions(state, caps, nil), "Speed setting") {
		t.Fatal("hidden slider pace reported as vibrator output")
	}
}

func TestIntermediateRangeAdjustmentsSeeLatestAppliedEndpoints(t *testing.T) {
	score := DefaultLayeredScore(38)
	score.MinPercent, score.MaxPercent = 21, 75
	state := MotionContext{Running: true, Layered: &score, CommandedSummary: &motion.PerceptualSummary{}, MotionMode: MotionModeLayered}
	caps := Capabilities{MotionMode: MotionModeLayered, IntermediateMotion: true}
	if !strings.Contains(compiledMotionFacts(state, caps), `{"range":{"min_percent":21,"max_percent":75}}`) {
		t.Fatal("relative edit lacks the current range in grouped edit format")
	}
	state.Running = false
	if compiledMotionFacts(state, caps) != "" {
		t.Fatal("stale live range after Stop")
	}
}

func TestLocalAutopilotGuidanceUsesLivePaceAndTheSelectedMode(t *testing.T) {
	score := DefaultLayeredScore(38)
	state := MotionContext{Running: true, Autopilot: true, SpeedPercent: 38, PreviousFlowSpeedPercent: 33, Layered: &score, CommandedSummary: &motion.PerceptualSummary{}}
	for _, mode := range []MotionMode{MotionModeLayered, MotionModeCreativeV2} {
		caps := Capabilities{MotionMode: mode, IntermediateMotion: true}
		if mode == MotionModeCreativeV2 {
			score = FreshCreativeV2Score(38)
		}
		text := compiledMotionFacts(state, caps)
		if !strings.Contains(text, "active speed setting is 38%") || strings.Contains(text, "geometry full_band") != (mode == MotionModeLayered) {
			t.Fatalf("%s lost the live speed or mixed up the two edit formats", mode)
		}
	}
}

//go:build liveeval

package chat

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Exercise the same requests in both continuous grammars, keeping rejected
// selections for review. Only fixed, synthetic requests leave this test.
func TestVibrationPhrasesLive(t *testing.T) {
	if os.Getenv("MAGICHANDY_VIBRATION_EVAL") != "1" {
		t.Skip("opt-in vibration evaluation")
	}
	if os.Getenv("MAGICHANDY_LIVE_CONTEXT") == "" {
		t.Setenv("MAGICHANDY_LIVE_CONTEXT", "65536")
	}
	provider, model := hostedLayeredLiveProvider(t)
	var rows []map[string]any
	for _, mode := range []MotionMode{MotionModeLayered, MotionModeCreativeV2} {
		for _, tc := range []struct {
			name, message string
			want          string
		}{
			{"smooth", "Give me one smooth wave every 8 seconds, 15 to 70 percent of Max.", `{"mode":"wave","min_percent":15,"max_percent":70,"period_seconds":8,"beats":1,"rise_percent":50,"rest_percent":0}`},
			{"slow_up", "Wave between 20 and 65 percent of Max, rise for six seconds, then fall for two, repeating.", `{"mode":"wave","min_percent":20,"max_percent":65,"period_seconds":8,"rise_percent":75,"beats":1,"rest_percent":0}`},
			{"fast_up", "Swell from 10 to 60 percent of Max in one second, then ease back down for four seconds. Repeat.", `{"mode":"wave","min_percent":10,"max_percent":60,"period_seconds":5,"rise_percent":20,"rest_percent":0}`},
			{"double", "Two equal short pulses in the first second, then one second of silence. Repeat that pair every two seconds. Peak at 55 percent of Max.", `{"mode":"pulse","min_percent":0,"max_percent":55,"period_seconds":2,"beats":2,"rest_percent":50,"accent":"even"}`},
			{"build", "Repeat a group of three pulses over three seconds with each pulse stronger than the last. No extra pause. Floor 10 and strongest peak 75 percent of Max.", `{"mode":"pulse","min_percent":10,"max_percent":75,"period_seconds":3,"beats":3,"rest_percent":0,"accent":"build"}`},
			{"fade", "Four smooth swells, one second each, each weaker than the previous one, then repeat the group immediately. Floor 15, highest peak 80 percent of Max.", `{"mode":"wave","min_percent":15,"max_percent":80,"period_seconds":4,"beats":4,"rest_percent":0,"accent":"fade"}`},
			{"downbeat", "A strong pulse then two equally softer ones, all in three seconds, then one second at the floor, repeat. Use 15 to 75 percent of Max.", `{"mode":"pulse","min_percent":15,"max_percent":75,"period_seconds":4,"beats":3,"rest_percent":25,"accent":"first"}`},
			{"restart", "Start the current wave over from its lowest point now. Keep its other settings.", `{"mode":"wave","min_percent":20,"max_percent":65,"period_seconds":6,"restart":true}`},
			{"connected", "Two identical waves every two seconds without any extra rest. Never go below 20 or above 60 percent of Max and keep the rise and fall equal.", `{"mode":"wave","min_percent":20,"max_percent":60,"period_seconds":2,"beats":2,"rise_percent":50,"rest_percent":0,"accent":"even"}`},
			{"slow_only", "Keep that exact wave and intensity range but slow it down to a twelve-second cycle.", `{"mode":"wave","min_percent":20,"max_percent":65,"period_seconds":12,"beats":1,"rest_percent":0,"rise_percent":50}`},
			{"uninterrupted", "Four pulses with a stronger first beat, every four seconds. No extra break or silence. Use 25 to 70 percent of Max.", `{"mode":"pulse","min_percent":25,"max_percent":70,"period_seconds":4,"beats":4,"rest_percent":0,"accent":"first"}`},
			{"space", "In every five seconds, do one smooth three-second swell, then stay at 15 percent of Max for two seconds. Peak at 60 percent of Max.", `{"mode":"wave","min_percent":15,"max_percent":60,"period_seconds":5,"beats":1,"rest_percent":40}`},
			{"hold", "Leave this rhythm alone. Explain what Max means in one sentence.", ""},
			{"steady", "Keep it completely steady at 35 percent of my Max.", `{"mode":"steady","min_percent":35,"max_percent":35,"period_seconds":0}`},
			{"off", "Silence only the vibrator now.", `{"mode":"off","min_percent":0,"max_percent":0,"period_seconds":0}`},
		} {
			t.Run(string(mode)+"/"+tc.name, func(t *testing.T) {
				before := DefaultLayeredScore(30)
				if mode == MotionModeCreativeV2 {
					before = FreshCreativeV2Score(30)
				}
				before.Seed = 483
				current := motion.VibrationSpec{Mode: "wave", MinPercent: 20, MaxPercent: 65, PeriodSeconds: 6}
				state := MotionContext{MotionMode: mode, Running: true, Layered: &before, SpeedPercent: 30, SpeedMinPercent: 1, SpeedMaxPercent: 42, Outputs: &OutputContext{Vibrator: &VibrationContext{Independent: true, Ready: true, Motors: 2, Follow: "depth", DepthEnd: "tip", StepsUnderMax: 8, Current: &current}}}
				caps := Capabilities{Motion: true, MotionMode: mode, AdvancedMotion: true, PreserveConversationText: true}
				capture := &outputLiveProvider{Provider: provider}
				svc := Service{Provider: capture, Model: model, Capabilities: &caps, MotionContext: &state, ReasoningMode: "off", MaxTokens: 750}
				started := time.Now()
				result, err := svc.Complete(t.Context(), Request{Message: tc.message}, nil)
				if err != nil {
					t.Logf("generation failed (%T)", err)
				}
				cmd := result.Response.Motion
				var spec *motion.VibrationSpec
				if cmd != nil {
					spec = cmd.Vibration
				}
				pass := err == nil && result.Response.Reply != "" && !result.Repaired && !result.SemanticFallback && capture.calls == 1 && (cmd == nil || (cmd.Action == MotionActionNone && cmd.Layered == nil)) && matchesPhrase(t, spec, tc.want)
				row := map[string]any{"id": string(mode) + "/" + tc.name, "message": tc.message, "model": model, "vibration": spec, "raw": result.Raw, "valid": err == nil, "intent_pass": pass, "repaired": result.Repaired, "fallback": result.SemanticFallback, "calls": capture.calls, "elapsed_ms": time.Since(started).Milliseconds()}
				rows = append(rows, row)
				saveHostedLayeredRows(t, rows)
				if !pass {
					t.Error("intent mismatch retained")
				}
			})
		}
	}
}

func matchesPhrase(t *testing.T, spec *motion.VibrationSpec, want string) bool {
	t.Helper()
	if want == "" || spec == nil {
		return want == "" && spec == nil
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	actual := map[string]any{"beats": float64(1), "rise_percent": float64(50), "rest_percent": float64(0), "accent": "even", "restart": false}
	var fields map[string]any
	if json.Unmarshal(raw, &actual) != nil || json.Unmarshal([]byte(want), &fields) != nil {
		t.Fatal("invalid comparison")
	}
	for k, v := range fields {
		if actual[k] != v {
			return false
		}
	}
	return true
}

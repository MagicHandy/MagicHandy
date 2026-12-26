package motion

import (
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

func TestStrokePacesShowWhereShortStrokesLoseTravel(t *testing.T) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	spec := DefaultFlowSpec()
	spec.SpeedPercent = 55
	paces := StrokePaces(spec, settings, 15, 25, 40, 60, 100)
	if len(paces) != 5 {
		t.Fatalf("paces %+v", paces)
	}
	// Forty points already hold the pace of a full stroke at this setting.
	if full := paces[4].EffectivePercent; paces[2].EffectivePercent < .97*full || full < 54 || paces[0].EffectivePercent > .7*full {
		t.Fatalf("even strokes %+v", paces)
	}
	spec.DirectionalPace = &DirectionalPace{66, 100}
	accented := StrokePaces(spec, settings, 15, 25, 40, 60, 100)
	if accented[2].EffectivePercent > .95*accented[4].EffectivePercent || accented[3].EffectivePercent < .97*accented[4].EffectivePercent {
		t.Fatalf("a directional accent moves the limit toward longer strokes: %+v", accented)
	}
	if spec.SpeedPercent = 0; StrokePaces(spec, settings, 40) != nil {
		t.Fatal("an invalid setting must not produce an estimate")
	}
}

func BenchmarkStrokePaces(b *testing.B) {
	settings := config.DefaultSettings().Motion
	settings.SpeedMinPercent, settings.SpeedMaxPercent = 1, 100
	spec := DefaultFlowSpec()
	spec.SpeedPercent, spec.DirectionalPace = 62, &DirectionalPace{66, 100}
	for b.Loop() {
		StrokePaces(spec, settings, 15, 25, 40, 60, 100)
	}
}

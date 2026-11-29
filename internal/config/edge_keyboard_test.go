package config

import "testing"

func TestEdgeKeyboardSettingsRoundTrip(t *testing.T) {
	s := DefaultSettings()
	if s.UI.EdgeKeyboard.Preset != "numpad" || s.UI.EdgeKeyboard.Compact.Stop != "ControlRight" {
		t.Fatal(s.UI.EdgeKeyboard)
	}
	k := *s.UI.EdgeKeyboard
	k.Preset = "compact"
	k.Compact.Return = "ShiftRight"
	if err := k.validate(); err != nil {
		t.Fatal(err)
	}
	s.UI.EdgeKeyboard = &k
	cloned := cloneSettings(s)
	cloned.UI.EdgeKeyboard.Compact.Stop = "Space"
	if err := cloned.UI.EdgeKeyboard.validate(); err == nil || s.UI.EdgeKeyboard.Compact.Stop != "ControlRight" {
		t.Fatal("invalid binding or shared settings")
	}
	cloned.UI.EdgeKeyboard.Compact.Stop = cloned.UI.EdgeKeyboard.Compact.Return
	if cloned.UI.EdgeKeyboard.validate() == nil {
		t.Fatal("duplicate binding accepted")
	}
	s.UI.EdgeKeyboard = nil
	if applyMissingDefaults(s).UI.EdgeKeyboard.Preset != "numpad" {
		t.Fatal("old settings missing default")
	}
}

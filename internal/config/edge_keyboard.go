package config

import (
	"errors"
	"regexp"
	"strings"
)

// EdgeKeyBindings maps each action to a physical key or shifted key.
type EdgeKeyBindings struct {
	Moving  string `json:"moving"`
	Still   string `json:"still"`
	Gentler string `json:"gentler"`
	Faster  string `json:"faster"`
	Return  string `json:"return"`
	Stop    string `json:"stop"`
}

// EdgeKeyboardSettings retains independent customizations for both layouts.
type EdgeKeyboardSettings struct {
	Preset       string          `json:"preset"`
	NumberPad    EdgeKeyBindings `json:"numpad"`
	Compact      EdgeKeyBindings `json:"compact"`
	HomeRowStill bool            `json:"home_row_still"`
}

// DefaultEdgeKeyboard selects the physical number pad for a new installation.
func DefaultEdgeKeyboard() EdgeKeyboardSettings {
	return EdgeKeyboardSettings{Preset: "numpad",
		NumberPad: EdgeKeyBindings{"Numpad5", "Numpad2", "Numpad4", "Numpad6", "NumpadEnter", "Numpad0"},
		Compact:   EdgeKeyBindings{"ArrowDown", "ArrowUp", "ArrowLeft", "ArrowRight", "Shift+ArrowUp", "ControlRight"}}
}

var edgeKeyCode = regexp.MustCompile(`^(Shift\+)?(Key[A-Z]|Digit[0-9]|Numpad([0-9]|Enter|Add|Subtract|Multiply|Divide|Decimal)|Arrow(Up|Down|Left|Right)|Home|End|PageUp|PageDown|Backspace|Delete|Minus|Equal|Comma|Period|Slash|BracketLeft|BracketRight)$`)

func (k EdgeKeyboardSettings) validate() error {
	if k.Preset != "numpad" && k.Preset != "compact" {
		return errors.New("unknown Edge keyboard layout")
	}
	for _, b := range []EdgeKeyBindings{k.NumberPad, k.Compact} {
		seen := map[string]bool{}
		for _, key := range []string{b.Moving, b.Still, b.Gentler, b.Faster, b.Return, b.Stop} {
			modifier := key == "ControlRight" || key == "ControlLeft" || key == "ShiftRight" || key == "ShiftLeft"
			if !modifier && !edgeKeyCode.MatchString(key) || seen[key] {
				return errors.New("keyboard shortcuts must be supported and distinct within each layout")
			}
			if k.HomeRowStill && (key == "KeyF" || key == "KeyJ") && key != b.Still {
				return errors.New("the F and J shortcuts are already assigned to Hold still")
			}
			seen[key] = true
		}
	}
	return nil
}

func copyEdgeKeyboard(k *EdgeKeyboardSettings) *EdgeKeyboardSettings {
	if k == nil {
		value := DefaultEdgeKeyboard()
		return &value
	}
	value := *k
	value.Preset = strings.TrimSpace(value.Preset)
	return &value
}

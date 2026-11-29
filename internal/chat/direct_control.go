package chat

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

// The browser and backend share exact control phrases across all built-in languages.
//
//go:embed control_phrases.json
var controlPhraseJSON []byte

var controlPhrases = func() (phrases struct{ Pause, Stop []string }) {
	if err := json.Unmarshal(controlPhraseJSON, &phrases); err != nil {
		panic(err)
	}
	return
}()

// DirectControl identifies an exact command that may interrupt an ongoing
// conversation. The caller owns admission and chooses the appropriate action.
func DirectControl(message string) string {
	normalized := strings.Join(strings.FieldsFunc(strings.ToLower(message), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
	}), " ")
	normalized = strings.TrimSuffix(normalized, " right now")
	normalized = strings.TrimSuffix(normalized, " now")
	if slices.Contains(controlPhrases.Pause, normalized) {
		return "pause"
	}
	if slices.Contains(controlPhrases.Stop, normalized) {
		return MotionActionStop
	}
	return ""
}

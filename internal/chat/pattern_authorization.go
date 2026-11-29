package chat

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// A reviewed catalog name can identify what an explicit Start refers to.
// Substitution preserves the entire utterance, including negation/questions,
// and sends it through the existing authorization gate. User-authored names
// never become authorization syntax, and this does not choose a movement.
func authorizesNamedContinuousStart(message string, command MotionCommand, capabilities Capabilities, state *MotionContext) bool {
	if !capabilities.Patterns || command.Action != MotionActionStart {
		return false
	}
	recipe, ok := motion.ContinuousRecipeByID(motion.PatternID(command.PatternID), 25)
	if !ok {
		return false
	}
	normalized, name := normalizeMotionIntent(message), normalizeMotionIntent(recipe.Name)
	if !hasIntentPhrase(normalized, name) {
		return false
	}
	return userAuthorizesMotionCommandForCapabilities(strings.ReplaceAll(normalized, name, "pattern"), command, capabilities, state)
}

// A compound preservation request can begin with "keep" before its explicit
// numeric pace edit. This authorizes only that edit on an already running
// library target, never a different shape, area, or a start.
func authorizesPreservedPatternPace(message string, command MotionCommand, capabilities Capabilities, state *MotionContext) bool {
	if !capabilities.Patterns || capabilities.MotionMode == MotionModeDynamic || state == nil || !state.Running ||
		command.Action != MotionActionTarget || command.SpeedPercent == nil ||
		command.PatternID != "" && command.PatternID != state.PatternID || command.Area != "" && command.Area != state.Area {
		return false
	}
	normalized := normalizeMotionIntent(message)
	pace := strconv.Itoa(*command.SpeedPercent)
	if matchesExplicitPatternPace(message, command, capabilities, state) {
		return true
	}
	if !hasIntentPrefix(normalized, "keep ") || motionIntentIsNegated(normalized) || motionIntentIsConversation(normalized) {
		return false
	}
	return hasIntentPhrase(normalized, "change only speed to "+pace, "change only pace to "+pace,
		"change only the speed to "+pace, "change only the pace to "+pace)
}

var explicitPatternPace = regexp.MustCompile(`(?i)^(?:please )?set (?:the |my )?(?:(?:current|ordinary|normal|running) )*(?:pace|speed) (?:to |at )?(?:exactly )?([0-9]{1,3})(?:%| percent)?(?: now| please)?[.!]?$`)

// A direct pace-only instruction can authorize the matching percentage on
// running Library motion. Extra shape, area or output fields cannot ride along.
func matchesExplicitPatternPace(message string, command MotionCommand, caps Capabilities, state *MotionContext) bool {
	if !caps.AdvancedMotion || caps.MotionMode != MotionModePattern || state == nil || !state.Running || state.Paused || command.Action != MotionActionTarget || command.SpeedPercent == nil {
		return false
	}
	match := explicitPatternPace.FindStringSubmatch(strings.TrimSpace(message))
	return match != nil && match[1] == strconv.Itoa(*command.SpeedPercent)
}

package chat

import (
	"strings"
	"testing"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

func TestSessionFactsAndArcAppearOnlyWhenEnabled(t *testing.T) {
	off := AutopilotMotionMessage(AutopilotContext{
		Style: "balanced", SpeedMinPercent: 20, SpeedMaxPercent: 40,
		SessionSeconds: 900, SecondsAtCurrentSpeed: 200, SpeedTrend: "rising",
		ArcPercent: 60,
	})
	for _, fragment := range []string{"Session so far", "Session buildup", "minutes", "rising"} {
		if strings.Contains(off, fragment) {
			t.Fatalf("tracking off still leaked %q into the prompt:\n%s", fragment, off)
		}
	}

	tracking := AutopilotMotionMessage(AutopilotContext{
		Style: "balanced", SpeedMinPercent: 20, SpeedMaxPercent: 40,
		SessionTracking: true, SessionSeconds: 900, SecondsAtCurrentSpeed: 200, SpeedTrend: "rising",
		SecondsAtCurrentPhrase: 240, DecisionsAtCurrentPhrase: 6, ConsecutiveHolds: 3,
		ArcPercent: 60,
	})
	if !strings.Contains(tracking, "Session so far: 15 minutes") {
		t.Fatalf("elapsed session time missing:\n%s", tracking)
	}
	if !strings.Contains(tracking, "held for 3 minutes") {
		t.Fatalf("time at current speed missing:\n%s", tracking)
	}
	if !strings.Contains(tracking, "Speed has been rising") {
		t.Fatalf("speed trend missing:\n%s", tracking)
	}
	if !strings.Contains(tracking, "motion phrase has remained materially unchanged for 4 minutes across 6 reconsiderations") {
		t.Fatalf("motion phrase age missing:\n%s", tracking)
	}
	if !strings.Contains(tracking, "last 3 motion outcomes were holds") {
		t.Fatalf("hold streak missing:\n%s", tracking)
	}
	if strings.Contains(tracking, "Session buildup") {
		t.Fatalf("the arc leaked in while its own switch is off:\n%s", tracking)
	}

	arc := AutopilotMotionMessage(AutopilotContext{
		Style: "balanced", SpeedMinPercent: 20, SpeedMaxPercent: 40,
		SessionTracking: true, SessionSeconds: 900, ArcEnabled: true, ArcPercent: 60,
	})
	if !strings.Contains(arc, "Session buildup: 60%") {
		t.Fatalf("arc percent missing:\n%s", arc)
	}
	if strings.Contains(arc, "-minute session") {
		t.Fatalf("a buildup without a length must not invent one:\n%s", arc)
	}
	timed := AutopilotMotionMessage(AutopilotContext{
		Style: "balanced", SpeedMinPercent: 20, SpeedMaxPercent: 40,
		SessionTracking: true, SessionSeconds: 300, ArcEnabled: true, ArcPercent: 60, ArcMinutes: 10,
	})
	for _, fragment := range []string{"60% of the 10-minute session the user set", "about 4 minutes left", "finish target", "strongest stretch arrives as it fills"} {
		if !strings.Contains(timed, fragment) {
			t.Fatalf("the buildup lost %q:\n%s", fragment, timed)
		}
	}
	full := AutopilotMotionMessage(AutopilotContext{
		Style: "balanced", SpeedMinPercent: 20, SpeedMaxPercent: 40,
		SessionTracking: true, SessionSeconds: 600, ArcEnabled: true, ArcPercent: 100, ArcMinutes: 10,
	})
	if strings.Contains(full, "minutes left") || !strings.Contains(full, "The finish the user set has arrived") {
		t.Fatalf("a full buildup must say the finish has arrived:\n%s", full)
	}
	if !strings.Contains(arc, "clock and allowed range never move because of your response") {
		t.Fatalf("the arc must state that model output cannot move its clock or limits:\n%s", arc)
	}
	if strings.Contains(arc, "Set arc") {
		t.Fatalf("the prompt still lets the model accelerate buildup:\n%s", arc)
	}
	if !strings.Contains(arc, "variability") {
		t.Fatalf("the variability instruction is missing:\n%s", arc)
	}
}

func TestAutopilotSpeechMessageDoesNotExposePatternStorageID(t *testing.T) {
	message := AutopilotSpeechMessage(AutopilotContext{
		CurrentPatternID: "curated-intense-drive-16",
		CurrentSpeed:     40,
		CurrentArea:      AreaZoneFull,
		LastSay:          "I stay close in the quiet.",
	})
	if strings.Contains(message, "curated-intense-drive-16") {
		t.Fatalf("speech prompt leaked persisted pattern ID:\n%s", message)
	}
	if !strings.Contains(message, "40%") || !strings.Contains(message, "catalog pattern") {
		t.Fatalf("speech prompt lost useful motion context:\n%s", message)
	}
	for _, want := range []string{
		"Continue the same conversation naturally",
		"without repeating this line or restarting the session",
		"Do not invent a scene",
		"one specific current fact",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("speech prompt is missing anti-repetition guidance %q:\n%s", want, message)
		}
	}
}

func TestAutopilotContractKeepsPatternAndSpeedIndependent(t *testing.T) {
	contract := autopilotContract(AutopilotKindMotion, FullCapabilities())
	if !strings.Contains(contract, "pattern_id may omit speed_percent to preserve the live pace") {
		t.Fatalf("autopilot contract does not explain shape-only changes:\n%s", contract)
	}
	if strings.Contains(contract, "include \"pattern_id\" and \"speed_percent\" together") {
		t.Fatalf("autopilot contract still couples pattern and pace:\n%s", contract)
	}
}

func TestDynamicAutopilotContractAdvertisesEveryAcceptedCreativePhraseField(t *testing.T) {
	capabilities := FullCapabilities()
	capabilities.MotionMode = MotionModeDynamic
	contract := autopilotContract(AutopilotKindMotion, capabilities)
	for _, field := range []string{
		"span_min_percent", "span_profile", "variation_percent", "segment_seconds", "sections", "cycles",
	} {
		if !strings.Contains(contract, field) {
			t.Fatalf("dynamic Autopilot contract omitted %q:\n%s", field, contract)
		}
	}
	if !strings.Contains(contract, "Sections replace single-phrase geometry") {
		t.Fatalf("dynamic Autopilot contract does not explain section exclusivity:\n%s", contract)
	}
}

func TestDynamicAutopilotStartupPromptRequiresDynamicTarget(t *testing.T) {
	startup := AutopilotMotionMessage(AutopilotContext{
		MotionMode: MotionModeDynamic, SpeedMinPercent: 20, SpeedMaxPercent: 40,
		MotionMinSeconds: 20, MotionMaxSeconds: 60,
	})
	for _, want := range []string{
		"No Dynamic target is active",
		"use update with speed and either center/span or anchors",
		"none leaves Autopilot waiting",
	} {
		if !strings.Contains(startup, want) {
			t.Fatalf("Dynamic startup prompt missing %q:\n%s", want, startup)
		}
	}

	running := AutopilotMotionMessage(AutopilotContext{
		MotionMode: MotionModeDynamic, CurrentSpeed: 30, CurrentCenter: 50,
		CurrentSpan: 60, CurrentSpanMin: 26, CurrentSpanProfile: DynamicSpanProfileWander,
		CurrentVariation: 10, CurrentSegment: 37, SpeedMinPercent: 20,
		SpeedMaxPercent: 40, MotionMinSeconds: 20, MotionMaxSeconds: 60,
		MotionChangeLevel:    8,
		CommandedPositionMin: 8, CommandedPositionMax: 92,
		RecentPositionBands: []PositionBand{
			{Minimum: 28, Maximum: 72}, {Minimum: 26, Maximum: 74}, {Minimum: 27, Maximum: 73},
		},
		CommandedMeanTravel: 73, CommandedPeakSpeed: 119, MeanStrokeLength: 42,
		LocalStrokeCV: 11, LocalStrokeRange: 17,
	})
	if len(running) > maxUserMessageBytes {
		t.Fatalf("running Dynamic Autopilot prompt is %d bytes, limit %d", len(running), maxUserMessageBytes)
	}
	if strings.Contains(running, "No Dynamic target is active") {
		t.Fatalf("running Dynamic prompt still claims startup state:\n%s", running)
	}
	for _, want := range []string{
		`span floor 26%, span profile "wander"`,
		"37-second decision horizon",
		"span_min_percent (at least 20 and strictly below the widest span) and choose span_profile breathe, wander, or contrast",
		"preserving the current 60% widest span, its usable span_min_percent range is 20-59",
		"variation_percent adds smooth correlated center/rhythm texture",
		"Compiled feel: position band 8-92%, about 73% travel per second on average, 119%/s peak carriage velocity, 42% mean stroke length",
		"least varied 12-second window has 17% length range with 11% coefficient of variation",
		"measured from the engine curve, not inferred from the JSON fields",
		"Use 2-4 sections only for several distinct or evolving movement ideas",
		"Autopilot authorizes bounded choices without a new chat message",
		"not a mandatory change schedule",
		"frequent-contrast bias",
		"pace alone does not change range",
		"rotate contrast among pace, outer travel band, stroke-length envelope, texture, and sections",
		"Phrase age and compiled feel are the source of truth",
		"Position 0% is base and 100% is tip",
		"Broad motion approaches the full available position range",
		"mix localized and broad routes and sometimes approach either end",
		"Recent compiled position bands, oldest to newest: 28-72%, 26-74%, 27-73%",
		"observations of actual engine curves, not required targets",
		"without requiring endpoints, full range, or alternation on a schedule",
		"materially different phrases instead of nearby scalar edits",
	} {
		if !strings.Contains(running, want) {
			t.Fatalf("running Dynamic prompt missing %q:\n%s", want, running)
		}
	}
}

func TestDynamicAutopilotPromptFitsUserMessageBudgetWithTrackedSession(t *testing.T) {
	const reserveBytes = 256
	message := AutopilotMotionMessage(AutopilotContext{
		Style: "balanced", MotionMode: MotionModeDynamic,
		SpeedMinPercent: 20, SpeedMaxPercent: 80, CurrentSpeed: 58,
		CurrentCenter: 50, CurrentSpan: 74, CurrentSpanMin: 52,
		CurrentSpanProfile: DynamicSpanProfileBreathe, CurrentVariation: 25,
		CurrentSegment: 14, MotionMinSeconds: 8, MotionMaxSeconds: 16,
		MotionChangeLevel: 8, CommandedMeanTravel: 123, CommandedPeakSpeed: 201,
		MeanStrokeLength: 42, LocalStrokeCV: 7, LocalStrokeRange: 9,
		RecentPositionBands: []PositionBand{
			{Minimum: 24, Maximum: 72}, {Minimum: 27, Maximum: 74},
			{Minimum: 25, Maximum: 75}, {Minimum: 26, Maximum: 73},
		},
		SessionTracking: true, SessionSeconds: 180, SecondsAtCurrentSpeed: 90,
		SecondsAtCurrentPhrase: 90, DecisionsAtCurrentPhrase: 5, ConsecutiveHolds: 4,
	})
	if len(message) > maxUserMessageBytes-reserveBytes {
		t.Fatalf("tracked Dynamic Autopilot prompt is %d bytes, want at most %d to preserve %d bytes of state headroom",
			len(message), maxUserMessageBytes-reserveBytes, reserveBytes)
	}
}

// A slow stretch the person asked for should last an appropriate period and
// then rebuild. The planner can only judge that if it knows how long ago they
// spoke; that time sits right beside the pace guidance.
func TestContinuousPlanningKnowsHowLongAgoThePersonSpoke(t *testing.T) {
	score := FreshCreativeV2Score(15)
	ago := 60
	context := AutopilotContext{MotionMode: MotionModeCreativeV2, CurrentSpeed: 15, CurrentFlow: &score,
		SpeedMinPercent: 15, SpeedMaxPercent: 54, LastHumanSecondsAgo: &ago}
	message := AutopilotMotionMessage(context)
	spoke := strings.Index(message, "The person last spoke 60 seconds ago, and chat has replied to them in words.")
	pace := strings.Index(message, "within a few points of 15%")
	if spoke < 0 || pace < 0 || spoke > pace {
		t.Fatalf("the time since the person spoke is missing or follows the pace guidance:\n%s", message)
	}
	context.LastHumanSecondsAgo = nil
	if strings.Contains(AutopilotMotionMessage(context), "The person last spoke") {
		t.Fatal("an unknown time was stated")
	}
}

func TestContinuousPlanningSeesItsRecentStretchSpeeds(t *testing.T) {
	score := FreshLayeredScore(16)
	message := AutopilotMotionMessage(AutopilotContext{MotionMode: MotionModeLayered, CurrentSpeed: 16, CurrentFlow: &score,
		SpeedMinPercent: 15, SpeedMaxPercent: 54, RecentSpeeds: []SpeedStep{{SpeedPercent: 30, SecondsAgo: 150}, {SpeedPercent: 18, SecondsAgo: 110, Interactive: true},
			{SpeedPercent: 16, SecondsAgo: 70}, {SpeedPercent: 15, SecondsAgo: 30}}})
	if !strings.Contains(message, "Your recent stretch speeds, oldest to newest, over the last 2 minutes 30 seconds: 30%, 18%, 16%, 15%.") ||
		!strings.Contains(message, "Pace has stayed in the lower third of the saved range for 1 minute 50 seconds.") {
		t.Fatalf("recent stretch speeds are missing:\n%s", message)
	}
}

// Technical planning sees no words, so the pace a person set in chat is
// marked, and the guidance that reads their words is replaced.
func TestTechnicalPlanningMarksChatSetPaceWithoutWords(t *testing.T) {
	score := FreshCreativeV2Score(18)
	context := AutopilotContext{Technical: true, MotionMode: MotionModeCreativeV2, CurrentSpeed: 18, CurrentFlow: &score, SpeedMinPercent: 15, SpeedMaxPercent: 54,
		RecentSpeeds: []SpeedStep{{SpeedPercent: 30, SecondsAgo: 150}, {SpeedPercent: 18, SecondsAgo: 110, Interactive: true}}}
	message := AutopilotMotionMessage(context)
	if !strings.Contains(message, "30%, 18% (set in chat).") || !strings.Contains(message, "motion state only") ||
		!strings.Contains(message, "the person set the pace to 18% through chat 1 minute 50 seconds ago") || !strings.Contains(message, "within a few points of 18%") ||
		strings.Contains(message, "use the width") || strings.Contains(message, "When they say it is too much") {
		t.Fatalf("technical planning context:\n%s", message)
	}
	// Once no recent speed came from chat, the whole saved range is open.
	context.RecentSpeeds[1].Interactive = false
	if message := AutopilotMotionMessage(context); !strings.Contains(message, "use the width of the saved 15-54% speed range") || strings.Contains(message, "set the pace to") {
		t.Fatalf("technical pace without a chat-set speed:\n%s", message)
	}
	context.Technical, context.RecentSpeeds[1].Interactive = false, true
	if message := AutopilotMotionMessage(context); strings.Contains(message, "(set in chat)") || strings.Contains(message, "motion state only") {
		t.Fatalf("conversation planning changed:\n%s", message)
	}
}

func TestFullBuildupTravelIsConditional(t *testing.T) {
	c := AutopilotContext{Hosted: true, MotionMode: MotionModeLayered, SessionTracking: true, ArcEnabled: true, ArcPercent: 100, ArcMinutes: 16}
	const cue = "bring mean travel up strongly now"
	// A finish that asked only for travel made two models return one identical
	// uniform score in every trial. Ask for a light accent and development too.
	for _, want := range []string{cue, "honor any active hold", "preserve the requested stroke shape", "strong does not mean uniform", "keep or introduce one", "instead of settling on one pattern"} {
		if !strings.Contains(strings.ToLower(AutopilotMotionMessage(c)), want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, change := range []func(*AutopilotContext){
		func(c *AutopilotContext) { c.ArcEnabled = false },
		func(c *AutopilotContext) { c.SessionTracking = false },
		func(c *AutopilotContext) { c.ArcPercent = 99 },
		func(c *AutopilotContext) { c.Technical = true },
		func(c *AutopilotContext) { c.Hosted = false },
		func(c *AutopilotContext) { c.TempoOnly = true },
		func(c *AutopilotContext) { c.SoloVibrator = &VibrationContext{} },
		func(c *AutopilotContext) { c.MotionMode = MotionModeCreativeV2 },
	} {
		other := c
		change(&other)
		if strings.Contains(AutopilotMotionMessage(other), cue) {
			t.Fatal("finish guidance leaked outside its scope")
		}
	}
}

func TestFittedPaceTrendDisagreesWithSpeedSetting(t *testing.T) {
	c := AutopilotContext{Hosted: true, MotionMode: MotionModeLayered, SessionTracking: true, SessionSeconds: 150, CurrentSpeed: 56, SpeedTrend: "rising", SpeedMinPercent: 1, SpeedMaxPercent: 61,
		RecentSpeeds: []SpeedStep{{SpeedPercent: 50, SecondsAgo: 42, EffectivePercent: 30.2}, {SpeedPercent: 56, SecondsAgo: 16, EffectivePercent: 19.4}}}
	message := AutopilotMotionMessage(c)
	if strings.Contains(message, "Speed has been rising") || !strings.Contains(message, "mean travel eased") || !strings.Contains(message, "at or below 21% for 16 seconds") {
		t.Fatal("contradictory travel observation")
	}
	c.RecentSpeeds[1].EffectivePercent = 0
	if !strings.Contains(AutopilotMotionMessage(c), "Speed has been rising") {
		t.Fatal("missing estimate should fall back to settings")
	}
	c.SecondsAtCurrentSpeed = 75
	if strings.Contains(AutopilotMotionMessage(c), "Speed has been rising") {
		t.Fatal("stale reported trend")
	}
}

func TestTravelIncreaseCueIsForRecentAppliedChatOnly(t *testing.T) {
	for _, tc := range []struct {
		chat bool
		age  int
		fit  float64
		want bool
	}{
		{true, 9, 38.5, true},
		{false, 9, 38.5, false},
		{true, 21, 38.5, false},
		{true, 9, 31.5, false},
		{true, 9, 25, false},
	} {
		c := AutopilotContext{Hosted: true, MotionMode: MotionModeLayered, SessionTracking: true, CurrentSpeed: 55,
			RecentSpeeds: []SpeedStep{{SpeedPercent: 45, SecondsAgo: 32, EffectivePercent: 31.2}, {SpeedPercent: 55, SecondsAgo: tc.age, EffectivePercent: tc.fit, Interactive: tc.chat}}}
		message := AutopilotMotionMessage(c)
		if strings.Contains(message, "A dip is welcome when it climbs back there or past it") != tc.want {
			t.Errorf("unexpected advice for %+v", tc)
		}
		// Asked to hold, both evaluated models froze the pattern after every
		// request for more speed. The pace is a place to return to, and the
		// pattern stays free.
		if strings.Contains(message, "holding this score") || (tc.want && !strings.Contains(message, "Length, region and sequence stay yours to develop")) {
			t.Errorf("speed request froze the pattern for %+v", tc)
		}
	}
}

func TestStrokeLengthFactsNameWhereTravelIsLost(t *testing.T) {
	pace := func(values ...float64) []motion.StrokePace {
		lengths := []int{15, 25, 40, 60, 100}
		out := make([]motion.StrokePace, len(values))
		for i, v := range values {
			out[i] = motion.StrokePace{LengthPercent: lengths[i], EffectivePercent: v}
		}
		return out
	}
	accented := motion.DefaultFlowSpec()
	accented.DirectionalPace = &motion.DirectionalPace{UpRatePercent: 66, DownRatePercent: 100}
	for name, tc := range map[string]struct {
		paces []motion.StrokePace
		flow  *motion.FlowSpec
		want  string
	}{
		"free":     {pace(24.9, 24.9, 25, 25, 25), nil, "At this setting, strokes of any length from 15 points up hold the same mean pace"},
		"partial":  {pace(16.2, 26, 38.9, 42.1, 42.1), &accented, "At this setting and these direction rates, strokes of 60 points or longer all hold a mean pace of about 42, so vary length freely there. Turns limit shorter ones to about 39 at 40 points, 26 at 25 and 16 at 15."},
		"longest":  {pace(13, 21, 31, 45, 52.8), &accented, "only the longest strokes reach a mean pace of about 53. Turns limit shorter ones to about 45 at 60 points, 31 at 40, 21 at 25 and 13 at 15."},
		"no facts": {nil, nil, ""},
	} {
		c := AutopilotContext{Hosted: true, MotionMode: MotionModeLayered, CurrentSpeed: 55, CurrentFlow: tc.flow, StrokePaces: tc.paces,
			RecentSpeeds: []SpeedStep{{SpeedPercent: 45, SecondsAgo: 40}, {SpeedPercent: 55, SecondsAgo: 12, Interactive: true}}}
		message := AutopilotMotionMessage(c)
		if tc.want != "" && !strings.Contains(message, tc.want) {
			t.Errorf("%s: missing %q in\n%s", name, tc.want, message)
		}
		if tc.want == "" && strings.Contains(message, "mean pace of") {
			t.Errorf("%s: invented an estimate", name)
		}
		if strings.Contains(message, "Many shorter strokes reduce mean travel") {
			t.Errorf("%s: repeated the inaccurate general warning", name)
		}
		other := c
		other.Hosted = false
		if tc.want != "" && strings.Contains(AutopilotMotionMessage(other), tc.want) {
			t.Errorf("%s: hosted facts reached another planner", name)
		}
		// Without a pace from chat to protect, the figures read as a reason to
		// strip every accent.
		c.RecentSpeeds[1].Interactive = false
		if tc.want != "" && strings.Contains(AutopilotMotionMessage(c), tc.want) {
			t.Errorf("%s: pace facts reached a session with no pace request", name)
		}
	}
}

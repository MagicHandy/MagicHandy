package chat

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Speech needs the same semantic motion facts even when its authority is chat
// only. A Flow ID is not a catalog pattern, and Dynamic has no catalog ID.
func writeAutopilotMotionFacts(builder *strings.Builder, context AutopilotContext, planning bool) {
	if v := context.SoloVibrator; v != nil {
		writeVibrationPlanningFacts(builder, v, planning)
		if planning && context.ScoreInSystem {
			writeDepthAccents(builder, context.MotionMode, v)
		}
	} else {
		builder.WriteString("Motion domain: one linear stroking slider, 0% at the base, the deepest point, and 100% at the tip, the shallowest. These are commanded estimates, not physical feedback.\n")
	}
	if context.CurrentSpeed <= 0 {
		builder.WriteString("No motion target is active yet.\n")
		return
	}
	switch context.MotionMode {
	case MotionModeLayered, MotionModeCreativeV2:
		if context.CurrentFlow == nil {
			builder.WriteString("The next continuous score has not been chosen yet.\n")
			return
		}
		// A mode switch changes the next decision's grammar before it replaces
		// the active segment. Describe that segment by its actual score type.
		activeMode := MotionModeLayered
		if context.CurrentFlow.Gesture != nil {
			activeMode = MotionModeCreativeV2
		}
		if !planning || !context.ScoreInSystem || activeMode != context.MotionMode {
			var score any
			if activeMode == MotionModeCreativeV2 {
				score = creativeV2ScoreContext(*context.CurrentFlow)
			} else {
				score = layeredScoreContext(*context.CurrentFlow, context.Hosted)
			}
			encoded, _ := json.Marshal(score)
			fmt.Fprintf(builder, "Current continuous score (%s): %s\n", activeMode, encoded)
		}
		if activeMode != context.MotionMode {
			fmt.Fprintf(builder, "The active score still belongs to %s; the selected control mode is %s. Use the selected mode's current_score from the authoritative state for edits. These facts describe the preceding motion until a new update is accepted.\n", activeMode, context.MotionMode)
		}
		if activeMode == MotionModeCreativeV2 {
			builder.WriteString("Focus position locates local work; width is its travel distance; mix blends local work with broad strokes. Rebounds apply only during local work. Sweep contrast changes relative direction timing. This mode has no separately editable pace, center or range layers.\n")
		} else {
			builder.WriteString("The anchor is a reference for stroke placement; a center layer moves that working region. Pace layers vary travel rate, and range layers vary stroke length.\n")
		}
		builder.WriteString("An unchanged score can still vary internally. These controls describe the active phrase; no instantaneous layer phase or live slider position is supplied.\n")
	case MotionModeDynamic:
		fmt.Fprintf(builder, "Current Creative motion: %d%% speed, center %d%%, widest span %d%%, shortest span %d%%, span character %s, variation %d%%, %d sections.\n", context.CurrentSpeed, context.CurrentCenter, context.CurrentSpan, context.CurrentSpanMin, context.CurrentSpanProfile, context.CurrentVariation, context.CurrentSectionCount)
	default:
		fmt.Fprintf(builder, "Current catalog motion: %d%% speed, area %s.\n", context.CurrentSpeed, context.CurrentArea)
	}
	if planning && context.SoloVibrator == nil {
		if context.CurrentFlow != nil {
			if cue := compiledPaceCue(context.CommandedPace); cue != "" {
				builder.WriteString(cue + "\n")
			}
		}
		writeCompiledCreativeFeel(builder, context)
	}
}

func showTravelHistory(c AutopilotContext) bool {
	return c.Hosted && c.MotionMode == MotionModeLayered && c.SoloVibrator == nil && !c.Technical && !c.TempoOnly
}

func writeFittedTrend(builder *strings.Builder, c *AutopilotContext) {
	if c.SecondsAtCurrentSpeed > 60 {
		c.SpeedTrend = ""
	}
	steps := c.RecentSpeeds
	if len(steps) < 2 {
		return
	}
	previous, latest := steps[len(steps)-2], steps[len(steps)-1]
	if latest.EffectivePercent <= 0 || previous.EffectivePercent <= 0 || latest.SpeedPercent != c.CurrentSpeed {
		return
	}
	c.SpeedTrend = ""
	if latest.SecondsAgo > 60 {
		return
	}
	delta := latest.EffectivePercent - previous.EffectivePercent
	switch {
	case delta > 1:
		builder.WriteString("Estimated mean travel rose on the last change.\n")
		if latest.Interactive && latest.SecondsAgo <= 20 {
			builder.WriteString("If chat just delivered a requested speed increase, that pace is the new ground: let it land, then play around it. A dip is welcome when it climbs back there or past it. Length, region and sequence stay yours to develop. Follow newer directions and ongoing builds.\n")
		}
	case delta < -1:
		builder.WriteString("Estimated mean travel eased on the last change.\n")
	}
}

// writeRecentSpeeds states what pace recent stretches used, and how long the
// pace has stayed near the saved minimum. Motion-only turns are never replayed
// as dialogue, so without this a slow stretch never looked old enough to end.
func writeRecentSpeeds(builder *strings.Builder, context AutopilotContext) {
	steps := context.RecentSpeeds
	if len(steps) < 2 {
		return
	}
	speeds := make([]string, len(steps))
	for i, step := range steps {
		speeds[i] = fmt.Sprintf("%d%%", step.SpeedPercent)
		if context.Technical && step.Interactive {
			speeds[i] += " (set in chat)"
		}
	}
	fmt.Fprintf(builder, "Your recent stretch speeds, oldest to newest, over the last %s: %s.\n",
		formatSessionSpan(steps[0].SecondsAgo), strings.Join(speeds, ", "))
	lowerThird := context.SpeedMinPercent + (context.SpeedMaxPercent-context.SpeedMinPercent)/3
	low := -1
	fitted := showTravelHistory(context) && steps[len(steps)-1].EffectivePercent > 0 && steps[len(steps)-1].SpeedPercent == context.CurrentSpeed
	for i := len(steps) - 1; i >= 0; i-- {
		pace := float64(steps[i].SpeedPercent)
		if fitted {
			pace = steps[i].EffectivePercent
		}
		if pace <= 0 || pace > float64(lowerThird) {
			break
		}
		low = steps[i].SecondsAgo
	}
	if low > 0 && fitted {
		fmt.Fprintf(builder, "Estimated mean pace has been at or below %d%% for %s.\n", lowerThird, formatSessionSpan(low))
	} else if low > 0 {
		fmt.Fprintf(builder, "Pace has stayed in the lower third of the saved range for %s.\n", formatSessionSpan(low))
	}
}

func writeDepthAccents(builder *strings.Builder, mode MotionMode, v *VibrationContext) {
	// Only the depth follower turns changes in hidden reach into
	// accents. Steady, speed and independent outputs use other controls.
	// Creative v2 responded with tight, fast local strokes that collapsed
	// to a single motor level after smoothing and quantization.
	if mode == MotionModeLayered && v.Available() && !v.Independent && v.Follow == "depth" {
		builder.WriteString("If free to vary, think in groups of motor peaks. Repeating full sweeps with small pace edits can sound identical. For contrasting accents, let some sweeps approach the strong end and others fall short. Give peaks time to register. Develop the spacing and the strength of the group over successive stretches.\n")
	}
}

func writeVibrationPlanningFacts(b *strings.Builder, v *VibrationContext, planning bool) {
	b.WriteString("Vibrator only. The score is a hidden timeline. Describe strength and rhythm, never physical travel. ")
	if !v.Available() {
		b.WriteString("Output unavailable. Leave motion unchanged.\n")
		return
	}
	if !planning {
		b.WriteString("Only commanded estimates are available.\n")
		return
	}
	b.WriteString("Plan the resulting motor levels over time. Small edits can round to the same motor step. The last command is one sample, not physical feedback. ")
	if v.Independent {
		b.WriteString("Plan vibration directly using the vibration field, keeping linear edits empty for independent changes. Preserve an explicit off request or requested hold. For free variation develop a motif. Mix short beats (0.5 to 1.2 seconds each) with longer smooth swells. A low positive floor keeps rhythm connected, especially for pulses. Often run beats together with no added rest. Reserve a zero floor and real gaps for deliberate contrast. Use recent_vibration to notice repeated timing, long holds or a pattern that rounded flat. Vary grouping, accent, rise and spacing with purpose while respecting requested rhythm and strength. Avoid merely alternating wave and pulse. Keep gentle requests gentle. ")
		writeVibrationVarietyFacts(b, v)
	}
	switch v.Follow {
	case "depth":
		strong := "100 (tip)"
		if v.DepthEnd != "tip" {
			strong = "0 (base)"
		}
		fmt.Fprintf(b, "Depth follow is strongest at %s. Halfway gives about 35%% drive before limits and smoothing. Vary distance from that end for contrast and pace for rhythm.", strong)
	case "steady":
		b.WriteString("Steady follow has no rhythmic modulation. Changing reach will not create pulses.")
	default:
		b.WriteString("Speed follow uses absolute travel per time. Contrast faster and slower stretches for swells. Moving the same stroke to another region alone has little effect.")
	}
	b.WriteString("\n")
}

// Describe repetition in applied envelopes, never in the unplayed lookahead.
// These are suggestions for autonomous variation, not overrides of user intent.
func writeVibrationVarietyFacts(b *strings.Builder, v *VibrationContext) {
	recent := v.Recent
	if len(recent) == 0 {
		return
	}
	current := recent[len(recent)-1]
	if current.Spec.Mode != "pulse" && current.Spec.Mode != "wave" {
		return
	}
	if current.PreviewLevels == 1 {
		b.WriteString("This cycle projects to one motor level after settling. Timing edits alone may still feel steady. When variation is wanted and the floor is free, lower the floor within the request while retaining the peak. Preserve fixed levels, holds and rests. ")
	}
	if current.AccentMerged && current.PreviewLevels > 1 {
		b.WriteString("The motor may round distinct beat peaks together. If grouping is free, try fewer accented beats or change the spacing. Keep requested counts, direction, floor and peak. ")
	}
	if current.PositivePlateauMS > 2000 && current.PreviewLevels > 1 {
		fmt.Fprintf(b, "Estimated steady positive step lasted %.1fs outside rests. If a moving rhythm is wanted and timing is free, shorten the swell or redistribute beats. Keep requested holds, rests, counts and strength. ", float64(current.PositivePlateauMS)/1000)
	}
	writeRecentAccents(b, recent)
	if len(recent) < 3 {
		return
	}
	a, c, d := recent[len(recent)-3].Spec, recent[len(recent)-2].Spec, current.Spec
	if a.PeriodSeconds <= 0 || c.PeriodSeconds <= 0 {
		return
	}
	if a.MinPercent == c.MinPercent && c.MinPercent == d.MinPercent && a.RestPercent == c.RestPercent && c.RestPercent == d.RestPercent {
		fmt.Fprintf(b, "The last three groups all had the same floor (%d%% of Max) and rest (%d%%). If free to vary, develop the phrase with a different floor or an occasional longer gap, without raising its peak. ", d.MinPercent, d.RestPercent)
	}
	if a.Mode == d.Mode && c.Mode != d.Mode {
		b.WriteString("If free to vary, try developing the current shape across this boundary. Change its grouping or spacing instead of flipping back to the previous shape. ")
	}
}

func writeRecentAccents(b *strings.Builder, recent []motion.VibrationRecord) {
	// A long unaccented swell between two builds does not make the two
	// accented groups different. Compare the last two multi-beat groups.
	last := ""
	for i := len(recent) - 1; i >= 0; i-- {
		spec := recent[i].Spec
		if spec.Beats < 2 {
			continue
		}
		accent := spec.Accent
		if accent == "" {
			accent = "even"
		}
		if last == "" {
			last = accent
			continue
		}
		if last == accent {
			fmt.Fprintf(b, "Both recent beat groups used %s. If improvising, explore a different accent on the next group (even, first, fade or build), or develop a different rhythmic idea. Keep any requested emphasis. ", last)
		}
		return
	}
}

func writeContinuousAutopilotContext(builder *strings.Builder, context AutopilotContext) {
	writeAutopilotMotionFacts(builder, context, true)
	// The setting can rise while the fitted travel rate falls. Use a
	// measured comparison when available and keep speed age tied to the
	// setting, as it is in the scheduler.
	if context.SessionTracking && showTravelHistory(context) {
		writeFittedTrend(builder, &context)
	}
	writeSessionProgress(builder, context)
	writeRecentCreativeBands(builder, context.RecentPositionBands)
	writeRecentScores(builder, context)
	if context.AutoTiming {
		writeAutoTiming(builder, context, true)
	} else {
		level := normalizedMotionChangeLevel(context.MotionChangeLevel)
		fmt.Fprintf(builder, "Motion change preference: %d/8 (%s). This is a preference for session development, not a mandatory change schedule.\n", level, motionChangeBias(level))
	}
	writeRecentSpeeds(builder, context)
	if context.Technical {
		// Without the conversation, a pace the person chose in chat is the only
		// sign of what they want; the guidance below that reads their words
		// cannot apply.
		chosen := false
		for i := len(context.RecentSpeeds) - 1; i >= 0 && !chosen; i-- {
			if step := context.RecentSpeeds[i]; step.Interactive {
				chosen = true
				fmt.Fprintf(builder, "Pace: the person set the pace to %d%% through chat %s ago. Their words are not shared with this turn, so treat that pace as their choice, possibly a lasting one: keep speed_percent within a few points of %d%%, and develop the motion through texture, reach and location instead.\n",
					step.SpeedPercent, formatSessionSpan(step.SecondsAgo), step.SpeedPercent)
			}
		}
		if !chosen {
			fmt.Fprintf(builder, "Pace: use the width of the saved %d-%d%% speed range across the session rather than settling into one comfortable band. Easing down is what makes the next climb land; several stretches in a row at nearly the same speed_percent read as flat.\n",
				context.SpeedMinPercent, context.SpeedMaxPercent)
		}
		if context.MotionFeedback != "" {
			fmt.Fprintf(builder, "Quality feedback: %s\n", context.MotionFeedback)
		}
		return
	}
	// Simple keeps its established compact planning policy. Intermediate opts
	// into scope-aware planning after validation at its larger context budget.
	if context.Hosted || context.Intermediate {
		builder.WriteString(hostedContinuousPlanningGuide)
		// Measured for Layered only; its counted phrases do not exist in
		// Creative v2, whose planning keeps its validated prompt.
		if context.Hosted && context.MotionMode == MotionModeLayered {
			if context.SoloVibrator == nil {
				writeFittedPaces(builder, context.RecentSpeeds)
				writeStrokePaces(builder, context)
				builder.WriteString(hostedTravelDirection)
				writeLayeredFinish(builder, context)
			}
			builder.WriteString(hostedAutopilotDirectionGuide)
		}
	} else {
		fmt.Fprintf(builder, "Pace: use the width of the saved %d-%d%% speed range across the session rather than settling into one comfortable band. Easing down is what makes the next climb land; several stretches in a row at nearly the same speed_percent read as flat. When they say it is too much, or say they are close and you choose to hold them off, set speed_percent within a few points of %d%% at once, not partway, and keep it there while that was less than about a minute ago. Once the pace has stayed in the lower third for a minute or two and they have said nothing new since, rebuild: raise speed_percent by about 5 points each stretch and keep rising over the following stretches until it suits the moment again. A wish for a slow pace, such as going slow to make it last, is lasting: keep pace in the lower third and vary it there until they say otherwise.\n",
			context.SpeedMinPercent, context.SpeedMaxPercent, context.SpeedMinPercent)
	}
	if context.MotionFeedback != "" {
		fmt.Fprintf(builder, "Quality feedback: %s\n", context.MotionFeedback)
	}
}

// writeRecentScores shows a hosted Layered planner the scores played just
// before the current one. Seeing only the current score, and told that an
// earlier alternation is no constraint, GPT-6.1 Terra flipped between two
// alternating templates every 10-16 seconds for minutes when asked to invent
// strokes. Recall IDs and the person's words are left out: planning turns that
// saw those re-read an old "go back" after chat had already answered it.
func writeRecentScores(builder *strings.Builder, context AutopilotContext) {
	if !context.Hosted || context.MotionMode != MotionModeLayered || len(context.RecentScores) == 0 {
		return
	}
	type recentScore struct {
		StartedSecondsAgo int `json:"started_seconds_ago"`
		PlayedSeconds     int `json:"played_seconds"`
		Score             any `json:"score"`
	}
	scores := make([]recentScore, 0, len(context.RecentScores))
	for _, score := range context.RecentScores {
		if score.Flow.Gesture != nil {
			continue
		}
		scores = append(scores, recentScore{StartedSecondsAgo: score.StartedSecondsAgo, PlayedSeconds: score.PlayedSeconds,
			Score: layeredScoreContext(score.Flow, true)})
	}
	if len(scores) == 0 {
		return
	}
	encoded, _ := json.Marshal(scores)
	fmt.Fprintf(builder, "Scores played just before the current one, newest first: %s. They are what the person has just felt, not targets or requests. Going back to one of them is a repeat, not a new contrast: when you vary, choose an idea that neither they nor the current score already cover.\n", encoded)
}

// Keep each estimate next to its live setting. A numeric increase may have
// slowed travel after several layers of rate modulation compounded.
func writeFittedPaces(builder *strings.Builder, steps []SpeedStep) {
	var pairs []string
	hasChat := false
	for _, step := range steps[max(0, len(steps)-6):] {
		if step.EffectivePercent <= 0 {
			continue
		}
		pair := fmt.Sprintf("%d/%.1f", step.SpeedPercent, step.EffectivePercent)
		if step.Interactive {
			hasChat = true
			pair += " (applied in chat)"
		}
		pairs = append(pairs, pair)
	}
	if len(pairs) < 2 {
		return
	}
	fmt.Fprintf(builder, "Recent setting/estimated mean pace pairs, oldest to newest where known: %s.\n", strings.Join(pairs, ", "))
	if hasChat {
		builder.WriteString("Check whether chat already delivered a one-time adjustment. Let the new pace land without repeating the increment every turn. Continue an explicit build.\n")
	}
}

// Say where length starts to cost travel at this setting, from the compiler.
// A general warning about short strokes was wrong for most lengths and steered
// planning away from them where they cost nothing. State it only while a pace
// the person set in chat is recent. With no pace to protect, GPT-6.1 Terra read
// the same figures as a reason to remove every accent and ended near a metronome.
func writeStrokePaces(builder *strings.Builder, context AutopilotContext) {
	paces := context.StrokePaces
	if len(paces) < 2 || !slices.ContainsFunc(context.RecentSpeeds, func(step SpeedStep) bool { return step.Interactive }) {
		return
	}
	longest := paces[len(paces)-1]
	free := len(paces) - 1
	for free > 0 && paces[free-1].EffectivePercent >= .95*longest.EffectivePercent {
		free--
	}
	rates := ""
	if context.CurrentFlow != nil && context.CurrentFlow.DirectionalPace != nil {
		rates = " and these direction rates"
	}
	if free == 0 {
		fmt.Fprintf(builder, "At this setting%s, strokes of any length from %d points up hold the same mean pace, so length, region and sequence can vary without losing travel.\n", rates, paces[0].LengthPercent)
		return
	}
	if free == len(paces)-1 {
		fmt.Fprintf(builder, "At this setting%s, only the longest strokes reach a mean pace of about %.0f.", rates, longest.EffectivePercent)
	} else {
		fmt.Fprintf(builder, "At this setting%s, strokes of %d points or longer all hold a mean pace of about %.0f, so vary length freely there.", rates, paces[free].LengthPercent, longest.EffectivePercent)
	}
	shorter := fmt.Sprintf("%.0f at %d points", paces[free-1].EffectivePercent, paces[free-1].LengthPercent)
	for i := free - 2; i >= 0; i-- {
		joint := ", "
		if i == 0 {
			joint = " and "
		}
		shorter += fmt.Sprintf("%s%.0f at %d", joint, paces[i].EffectivePercent, paces[i].LengthPercent)
	}
	fmt.Fprintf(builder, " Turns limit shorter ones to about %s. Mix those in for contrast rather than as the whole pattern when pace should hold.\n", shorter)
}

const hostedTravelDirection = `Judge changes by mean travel. A requested increase is the pace to come back to: a dip that climbs again is natural, a slow drift down is not. Slower legs, groups and waves multiply: ease one as another deepens to avoid accidental slowdowns. An accent in one direction, a group or a wave is rhythm, not lost travel: over several stretches let it soften, switch sides or rest, then return, instead of staying fixed or fading out for good. When pace is open, vary the average over several stretches with clear rises and easing, leaving room for a sustained rhythm between contrasts. Keep explicit limits, reach and holds.
`

// hostedAutopilotDirectionGuide is hosted-only planning policy from a live
// session: asked to build toward the edge, GPT held 20% for several stretches,
// and asked to keep inventing simple strokes at full speed it only
// alternated layer templates and eased the pace. Local prompts are unchanged.
const hostedAutopilotDirectionGuide = `Direction: when the person names where the session should go, such as building toward a peak, bringing them close or to the edge, or winding down, keep moving there across stretches until they say it is reached or change it. Make each stretch a felt step that way, mostly through pace; holds and easing back suit open-ended stretches, not a requested build. Qualities they asked of the strokes themselves, such as simple, smooth, full length or fast, last across your variations until they change them: vary inside them. To invent strokes, compose distinct ideas; counted phrases that mix short and long strokes in different regions are yours to use, not only for counts the person spelled out.
`

// Originally evaluated for hosted models, then independently validated locally.
// Both resolve active user constraints before choosing variation.
// No phrase is classified by code and no constraint is inferred or enforced here.
const hostedContinuousPlanningGuide = `Planning priority: resolve each human direction's scope and lifetime from its meaning, conversation and recorded age. First satisfy a one-time adjustment or brief easing with a real stretch at the requested setting; it does not become an indefinite lock. Once a requested interval has passed, resume the autonomy already granted without requiring another message. Praise is feedback, not a new restriction. A later direction can release or replace an earlier one.
A lasting pace, band or exact-pattern wish remains active until changed by the person; silence, time or change preference do not cancel it. Protect only its requested dimensions and develop the others. Distinguish that wish from the current score and your own previous choices. When scope is unclear, favor continuity for this stretch without inventing a permanent restriction.
Within that permission, Autopilot develops coherent holds, easing and builds over time, including pace contrasts when pace is open; no dimension must change every turn. Check the resulting score against active directions: full_slider replaces the outer band with 0..100; full_band preserves the chosen band. The reply describes only emitted edits.
`

// The user-visible finish target can be reached with a fast setting but
// little travel if the previous slowdown survives in the score.
func writeLayeredFinish(builder *strings.Builder, context AutopilotContext) {
	if !context.SessionTracking || !context.ArcEnabled || context.ArcPercent < 100 {
		return
	}
	builder.WriteString("At full buildup, honor any active hold, easing request, chosen contrast or speed constraint first. Otherwise bring mean travel up strongly now, in this decision, at the high end of saved limits. Ease deep unrequested slowdowns: a high setting alone can still feel slow. Strong does not mean uniform. One light accent, such as a direction or group rate of 90 to 95 or a pace wave with a low rate of 85 to 90, still keeps over 90% of the travel, so keep or introduce one; a short dip that comes back as strong is fine too. Preserve the requested stroke shape, then keep developing length, region and sequence over later stretches instead of settling on one pattern.\n")
}

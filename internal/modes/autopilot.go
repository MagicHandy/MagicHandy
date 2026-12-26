package modes

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/diagnostics"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

const decisionTimeout = 25 * time.Second

// TimingPreference is a model-selected semantic timing category. The manager
// samples the concrete delay inside the user's saved bounds.
type TimingPreference string

const (
	// TimingSoon samples the early part of the configured cadence window.
	TimingSoon TimingPreference = "soon"
	// TimingNormal samples the middle of the configured cadence window.
	TimingNormal TimingPreference = "normal"
	// TimingLater samples the late part of the configured cadence window.
	TimingLater TimingPreference = "later"
)

// VariabilityPreference is a model-selected category for how much the motion
// should wander *inside* the current target, as distinct from how often the
// target is reconsidered. The two are independent: a persona can hold one
// pattern for a long stretch while still breathing within it, or change target
// often while each stretch stays flat.
//
// Like TimingPreference it is a category rather than a number, because a local
// model emits a category reliably and the backend samples the concrete values —
// so a model that always answers "normal" still produces varied motion.
type VariabilityPreference string

const (
	// VariabilitySettled holds the target flat until the next boundary.
	VariabilitySettled VariabilityPreference = "settled"
	// VariabilityNormal takes about half the earned waypoint allowance.
	VariabilityNormal VariabilityPreference = "normal"
	// VariabilityRestless takes the full allowance at a wider amplitude.
	VariabilityRestless VariabilityPreference = "restless"
)

// SpeedTrend summarizes where speed has been going, so the model can answer
// "have I been sitting still?" without being told to guess.
const (
	SpeedTrendSteady = "steady"
	SpeedTrendRising = "rising"
	SpeedTrendEasing = "easing"
)

// DecisionInput is bounded, semantic context for one autonomous decision.
type DecisionInput struct {
	Style            string
	SegmentIndex     int
	RecentPatternIDs []string
	SpeedMinPercent  int
	SpeedMaxPercent  int
	// HandyModel is the timing profile the engine fits strokes for.
	HandyModel        string
	LastSay           string
	CurrentPatternID  motion.PatternID
	CurrentSpeed      int
	CurrentAreaFocus  *motion.AreaFocus
	CurrentDynamic    *motion.DynamicDefinition
	CurrentFlow       *motion.FlowSpec
	MotionMinSeconds  int
	MotionMaxSeconds  int
	MotionChangeLevel int
	// These session facts are backend-computed read-only input. Phrase age
	// measures unchanged semantic shape/texture, excluding pace and the scheduler
	// horizon; the decision counts let the model distinguish one sensible hold
	// from accumulated sameness without requiring a change. None of these facts
	// authorizes motion or feeds an automatic intensity score.
	SessionSeconds           int
	SecondsAtCurrentSpeed    int
	SecondsAtCurrentPhrase   int
	DecisionsAtCurrentPhrase int
	ConsecutiveHolds         int
	SpeedTrend               string
	// SessionTracking reports whether the session fields above are meaningful. When
	// it is false the prompt omits them rather than sending zeros, because a model
	// cannot act on a field it never saw.
	SessionTracking bool
	// ArcEnabled, ArcPercent and ArcMinutes describe the visible session buildup.
	// Absent from the prompt entirely when disabled.
	ArcEnabled bool
	ArcPercent int
	ArcMinutes int
	// CurrentPerceptual is computed from the shared engine's compiled curve,
	// after selected-device speed and safety fitting. It lets the model reason
	// from felt commanded motion rather than treating any changed JSON field as
	// proof of novelty.
	CurrentPerceptual *motion.PerceptualSummary
	// RecentPositionBands is bounded memory of hidden autonomous outcomes. Chat
	// history cannot supply it because motion-only decisions are intentionally
	// not published as dialogue.
	RecentPositionBands []PositionBand
	// RecentSpeeds is the same kind of memory for pace: the speed each recent
	// stretch used and how long ago it began, oldest first. Without it every
	// planning turn after "that's too much" looked like the moment it was said.
	RecentSpeeds []SpeedStep
	// MotionFeedback contains a bounded correction for a rejected edit or
	// one semantic quality retry when an update compiled as continuity.
	MotionFeedback string
	CosmeticRetry  bool
	// RecentCheckSeconds lists the planner's recent auto-timing horizons, oldest
	// first. They are observations, so a model can notice it keeps one length.
	RecentCheckSeconds []int
	// RecentReturnSeconds holds, beside each horizon, how long a brief change
	// played before it returned by itself; zero means the change stayed.
	RecentReturnSeconds []int
	// RecentScores are the distinct continuous scores played just before the
	// current one, newest first, for motion planning only.
	RecentScores []EarlierScore
	// Lookahead is how long before its stretch ends a prepared decision is
	// planned. The ages above are already projected to that boundary; callers
	// that measure their own ages, such as chat history, add it to now.
	Lookahead time.Duration
}

// PositionBand describes the compiled position envelope of one recent target.
// It is an observation for the model, never a target or transport payload.
type PositionBand struct {
	MinimumPercent float64
	MaximumPercent float64
}

// Decision is one motion or speech curation outcome. Hold is scheduler-only:
// it must never produce an engine retarget.
type Decision struct {
	// Rejection is safe, model-independent feedback for the next motion
	// decision. Provider error text must never become part of a prompt.
	Rejection    PlanningRejection
	EdgeAction   string
	EdgePlanID   string
	SpeechSource SpeechSource
	Vibration    *motion.VibrationSpec
	// Tempo and AirSteps are the VacuGlide's own choices when tempo leads
	// (ADR 0071). They ride a hold: the positions are left as they are.
	Tempo    *motion.TempoSpec
	AirSteps int
	Segment  Segment
	Pattern  *motion.PatternDefinition
	Say      string
	Hold     bool
	// Abstain holds without starting a replacement when no segment exists.
	Abstain bool
	// Requested marks a hold the human asked for in chat, so status can say why
	// Autopilot is leaving the motion alone. It behaves exactly like Hold.
	Requested bool
	Next      TimingPreference
	// Variability is how much the target should wander before the next boundary.
	Variability VariabilityPreference
	// NextCheck is a hosted planner's own horizon under auto timing. Zero means
	// the scheduler samples the Motion change rate window as before.
	NextCheck time.Duration
	// ReturnAfter ends a brief change by itself: the motion it interrupted then
	// plays for the rest of the stretch. Zero keeps the change.
	ReturnAfter time.Duration
}

// Announcement reports whether a line entered canonical chat and whether the
// scheduler must wait for browser playback before starting the next interval.
type Announcement struct {
	Published     bool
	RequestID     string
	AwaitPlayback bool
}

// SpeechSource is captured when a check-in is generated. Changing role routing
// before publication must not relabel an already generated line.
type SpeechSource struct {
	Provider string
	Model    string
}

// DecideFunc produces one bounded autonomous decision.
type DecideFunc func(ctx context.Context, input DecisionInput) (Decision, error)

// segmentChoice is what one autonomous motion boundary applies.
type segmentChoice struct {
	rejection       PlanningRejection
	edgeAction      string
	edgePlanID      string
	failed          bool
	speechSource    SpeechSource
	vibration       *motion.VibrationSpec
	tempo           *motion.TempoSpec
	airSteps        int
	segment         Segment
	pattern         *motion.PatternDefinition
	scores          []diagnostics.PlannerScore
	source          string // planner, model, fallback, hold, speech
	note            string
	say             string
	timing          TimingPreference
	variability     VariabilityPreference
	decisionLatency time.Duration
	nextCheck       time.Duration // the model's auto-timing horizon; zero samples the window
	returnAfter     time.Duration // how long a brief change plays; zero keeps it
	comeback        *comeback     // what that change returns to, captured as it applies
	lookahead       time.Duration // how far ahead of its boundary a prepared decision was planned
	// requested marks a hold the human asked for; its source stays "hold".
	requested   bool
	reviewInput *DecisionInput
	// Backend facts visible to the decision are retained with its trace so a
	// hold or update can be audited against the exact accumulated context.
	sessionTracking          bool
	sessionSeconds           int
	secondsAtCurrentSpeed    int
	secondsAtCurrentPhrase   int
	decisionsAtCurrentPhrase int
	consecutiveHolds         int
	decisionPerceptual       *motion.PerceptualSummary
	appliedPerceptual        *motion.PerceptualSummary
}

// nextSegmentChoice picks the next segment for Freestyle or Autopilot.
func (m *Manager) nextSegmentChoice(ctx context.Context, mode string) segmentChoice {
	if mode != ModeAutopilot || m.options.Decide == nil {
		segment, scores := m.nextPlannedSegment()
		return segmentChoice{
			segment: segment, scores: scores, source: "planner",
			timing: TimingNormal, variability: VariabilityNormal,
		}
	}
	return m.runDecision(ctx, m.options.Decide, true)
}

// runDecision executes one model decision. Pattern-mode motion may fall back to
// the deterministic planner; Dynamic motion holds or waits because a catalog
// segment would violate the selected control mode. Speech decisions return
// their error so they can be postponed without disturbing motion.
func (m *Manager) runDecision(ctx context.Context, decide DecideFunc, fallback bool) (choice segmentChoice) {
	// Only motion planning is prepared ahead; a spoken check-in happens now.
	input := m.decisionInput(fallback)
	defer func() {
		choice.lookahead = input.Lookahead
		choice.reviewInput = m.inputForReview(input, choice)
		choice.sessionTracking = input.SessionTracking
		choice.sessionSeconds = input.SessionSeconds
		choice.secondsAtCurrentSpeed = input.SecondsAtCurrentSpeed
		choice.secondsAtCurrentPhrase = input.SecondsAtCurrentPhrase
		choice.decisionsAtCurrentPhrase = input.DecisionsAtCurrentPhrase
		choice.consecutiveHolds = input.ConsecutiveHolds
		if input.CurrentPerceptual != nil {
			copied := *input.CurrentPerceptual
			choice.decisionPerceptual = &copied
		}
	}()
	dynamicMode := m.options.MotionGenerationMode != nil &&
		(m.options.MotionGenerationMode() == config.LLMMotionModeDynamic || m.options.MotionGenerationMode() == config.LLMMotionModeLayered || m.options.MotionGenerationMode() == config.LLMMotionModeCreativeV2)
	if m.options.TempoLeads != nil && m.options.TempoLeads() {
		dynamicMode = true
	}
	decideCtx, cancel := context.WithTimeout(ctx, decisionTimeout)
	started := m.options.Now()
	decision, err := decide(decideCtx, input)
	defer func() {
		choice.speechSource = decision.SpeechSource
		choice.failed = err != nil
		choice.rejection = decision.Rejection
	}()
	cancel()
	latency := m.options.Now().Sub(started)
	if latency < 0 {
		latency = 0
	}
	if err != nil {
		if !fallback {
			return segmentChoice{source: "speech_error", note: err.Error(), decisionLatency: latency}
		}
		var cloudOutcome interface{ HoldMotion() bool }
		if dynamicMode || (errors.As(err, &cloudOutcome) && cloudOutcome.HoldMotion()) {
			if segment, pattern, ok := m.heldSegment(); ok {
				return segmentChoice{
					segment: segment, pattern: pattern, source: "hold", note: err.Error(),
					timing: TimingNormal, variability: VariabilityNormal, decisionLatency: latency,
				}
			}
			return segmentChoice{source: "hold", note: err.Error(), timing: TimingNormal,
				variability: VariabilityNormal, decisionLatency: latency}
		}
		segment, scores := m.nextPlannedSegment()
		segment.DriftToSpeedPercent = 0
		return segmentChoice{
			segment: segment, scores: scores, source: "fallback", note: err.Error(),
			timing: TimingNormal, decisionLatency: latency,
		}
	}
	timing := normalizeTiming(decision.Next)
	variability := normalizeVariability(decision.Variability)
	if !fallback && decision.Abstain && decision.Say == "" {
		return segmentChoice{source: "speech_skipped", timing: timing, decisionLatency: latency}
	}
	if decision.Hold {
		choice := m.heldDecision(decision, fallback, dynamicMode, latency)
		if fallback && choice.source == "hold" {
			choice.edgeAction, choice.edgePlanID = decision.EdgeAction, decision.EdgePlanID
		}
		return choice
	}
	return segmentChoice{
		segment: NormalizeSegment(decision.Segment), pattern: decision.Pattern,
		source: "model", vibration: decision.Vibration, say: decision.Say, timing: timing,
		variability: variability, nextCheck: decision.NextCheck, returnAfter: decision.ReturnAfter, decisionLatency: latency,
	}
}

// heldDecision keeps the current positional phrase while scalar outputs may
// change. A native tempo also supplies the whole phrase when starting idle.
func (m *Manager) heldDecision(decision Decision, fallback, dynamicMode bool, latency time.Duration) segmentChoice {
	timing, variability := normalizeTiming(decision.Next), normalizeVariability(decision.Variability)
	if segment, pattern, ok := m.heldSegment(); ok {
		if segment.Tempo != nil && decision.Tempo != nil {
			segment.Tempo = motion.CloneTempoSpec(decision.Tempo)
		}
		return segmentChoice{
			segment: segment, pattern: pattern, source: "hold", requested: decision.Requested,
			vibration: decision.Vibration, tempo: decision.Tempo, airSteps: decision.AirSteps, say: decision.Say, timing: timing, variability: variability,
			nextCheck: decision.NextCheck, decisionLatency: latency,
		}
	}
	if decision.Tempo != nil {
		return segmentChoice{source: "hold", segment: NormalizeSegment(Segment{Tempo: decision.Tempo}),
			tempo: motion.CloneTempoSpec(decision.Tempo), airSteps: decision.AirSteps,
			say: decision.Say, timing: timing, variability: VariabilitySettled,
			nextCheck: decision.NextCheck, decisionLatency: latency}
	}
	if !fallback || dynamicMode || decision.Abstain {
		return segmentChoice{
			source: "hold", requested: decision.Requested, vibration: decision.Vibration, tempo: decision.Tempo, airSteps: decision.AirSteps, say: decision.Say, timing: timing,
			variability: variability, nextCheck: decision.NextCheck, decisionLatency: latency,
		}
	}
	segment, scores := m.nextPlannedSegment()
	segment.DriftToSpeedPercent = 0
	return segmentChoice{
		segment: segment, scores: scores, source: "fallback",
		note: "hold_without_segment", vibration: decision.Vibration, say: decision.Say, timing: timing,
		variability: variability, decisionLatency: latency,
	}
}

// timingNote names what set a decision's horizon for traces: the model's own
// seconds under auto timing, or the category the scheduler samples from. A
// prepared decision also records how far ahead of its boundary it was planned.
func (choice segmentChoice) timingNote() string {
	note := fmt.Sprintf("next=%s", normalizeTiming(choice.timing))
	if choice.nextCheck > 0 {
		note = fmt.Sprintf("check=%ds", int(choice.nextCheck/time.Second))
	}
	if choice.returnAfter > 0 {
		note += fmt.Sprintf(" return=%ds", int(choice.returnAfter/time.Second))
	}
	if choice.lookahead > 0 {
		note += fmt.Sprintf(" prepared=%ds", int(choice.lookahead/time.Second))
	}
	return note
}

func (choice segmentChoice) sessionTraceNote() string {
	note := ""
	if choice.sessionTracking {
		note = fmt.Sprintf(
			" session=%ds speed_age=%ds phrase_age=%ds phrase_decisions=%d hold_streak=%d",
			choice.sessionSeconds,
			choice.secondsAtCurrentSpeed,
			choice.secondsAtCurrentPhrase,
			choice.decisionsAtCurrentPhrase,
			choice.consecutiveHolds,
		)
	}
	if choice.decisionPerceptual != nil {
		note += fmt.Sprintf(
			" feel_mean=%.1f feel_peak=%.1f local_stroke_cv=%.3f local_stroke_range=%.1f",
			choice.decisionPerceptual.CommandedMeanTravelPerSecond,
			choice.decisionPerceptual.CommandedPeakVelocityPerSecond,
			choice.decisionPerceptual.MinimumLocalStrokeCV,
			choice.decisionPerceptual.MinimumLocalStrokeRange,
		)
	}
	return note
}

func normalizeTiming(timing TimingPreference) TimingPreference {
	switch timing {
	case TimingSoon, TimingNormal, TimingLater:
		return timing
	default:
		return TimingNormal
	}
}

// normalizeVariability keeps the manager defensive for planner/fallback and
// direct test callers. Model motion turns validate the required category before
// they reach this boundary.
func normalizeVariability(variability VariabilityPreference) VariabilityPreference {
	switch variability {
	case VariabilitySettled, VariabilityNormal, VariabilityRestless:
		return variability
	default:
		return VariabilityNormal
	}
}

// decisionInput snapshots the bounded model-visible context. A prepared motion
// decision is planned for its stretch's end, so its ages are projected there:
// without an interruption they are exactly what will be true when it applies.
func (m *Manager) decisionInput(motionPlanning bool) DecisionInput {
	settings := m.options.Settings()
	var current *motion.MotionTarget
	var currentPerceptual *motion.PerceptualSummary
	sessionMillis := int64(0)
	if engine := m.options.Current(); engine != nil {
		snapshot := engine.Snapshot()
		sessionMillis = snapshot.RunningMillis
		if (snapshot.Running || snapshot.Paused) && (snapshot.Target.PatternID != "" || snapshot.Target.Dynamic != nil) {
			copied := cloneTarget(snapshot.Target)
			current = &copied
			if snapshot.Perceptual.CommandedPeakVelocityPerSecond > 0 {
				perceptual := snapshot.Perceptual
				currentPerceptual = &perceptual
			}
		}
	}

	autopilot := m.options.AutopilotSettings()
	// Session elapsed comes from the engine's own run clock rather than a mode
	// counter, so a pause or a restart cannot inflate it.
	sessionSeconds := 0
	if sessionMillis > 0 {
		sessionSeconds = int(sessionMillis / 1000)
	}

	now := m.options.Now()
	m.mu.Lock()
	lookahead := m.preparedLookaheadLocked(now, motionPlanning)
	now = now.Add(lookahead)
	sessionSeconds += int(lookahead / time.Second)
	input := DecisionInput{
		Style:               settings.Style,
		SegmentIndex:        m.motion.segmentIdx,
		RecentPatternIDs:    append([]string(nil), m.history.recentPatternIDs...),
		RecentPositionBands: append([]PositionBand(nil), m.history.recentPositionBands...),
		RecentSpeeds:        m.recentSpeedStepsLocked(now),
		RecentCheckSeconds:  append([]int(nil), m.history.recentChecks...),
		RecentReturnSeconds: append([]int(nil), m.history.recentReturns...),
		SpeedMinPercent:     settings.SpeedMinPercent,
		SpeedMaxPercent:     settings.SpeedMaxPercent,
		HandyModel:          settings.HandyModel,
		LastSay:             m.speech.lastSay,
		SessionTracking:     true,
		Lookahead:           lookahead,
	}
	if motionPlanning {
		input.MotionFeedback = m.events.rejection.Correction
	}
	{
		input.SessionSeconds = sessionSeconds
		input.SpeedTrend = m.speedTrendLocked()
		if !m.history.speedChangedAt.IsZero() {
			if held := now.Sub(m.history.speedChangedAt); held > 0 {
				input.SecondsAtCurrentSpeed = int(held / time.Second)
			}
		}
		if !m.history.phraseChangedAt.IsZero() {
			if held := now.Sub(m.history.phraseChangedAt); held > 0 {
				input.SecondsAtCurrentPhrase = int(held / time.Second)
			}
		}
		input.DecisionsAtCurrentPhrase = m.history.decisionsAtCurrentPhrase
		input.ConsecutiveHolds = m.history.consecutiveHolds
		if autopilot.SessionArc {
			input.ArcEnabled = true
			input.ArcPercent = m.arcPercentLocked(now)
			input.ArcMinutes = arcMinutes(autopilot)
		}
	}
	if motionPlanning {
		input.RecentScores = recentPlanningScores(m.earlierScoresLocked(now), m.history.currentPhrase.Flow)
	}
	if current == nil && m.motion.segment.hasContent() {
		fallback := m.motion.segment.Target(modeLabel(m.loop.mode), m.loop.mode)
		fallback.Pattern = m.motion.pattern
		copied := cloneTarget(fallback)
		current = &copied
	}
	m.mu.Unlock()

	if current != nil {
		input.CurrentPatternID = current.PatternID
		input.CurrentSpeed = current.SpeedPercent
		if current.AreaFocus != nil {
			focus := *current.AreaFocus
			input.CurrentAreaFocus = &focus
		}
		input.CurrentDynamic = cloneDynamicDefinition(current.Dynamic)
		input.CurrentFlow = motion.CloneFlowSpec(current.Flow)
		input.CurrentPerceptual = currentPerceptual
	}
	input.MotionMinSeconds, input.MotionMaxSeconds = autopilot.MotionWindow()
	input.MotionChangeLevel = autopilot.MotionChangeLevel
	return input
}

// recentPlanningScores keeps the scores a planner has just played: the newest
// three distinct earlier scores that finished within three minutes. Older scores
// kept for chat recall are not recent stretches. A phrase that chat eased for
// more travel is still the idea that is playing, or one already listed.
func recentPlanningScores(scores []EarlierScore, playing *motion.FlowSpec) []EarlierScore {
	const limit, window = 3, 180
	out := make([]EarlierScore, 0, limit)
	newer := playing
	for _, score := range scores {
		if len(out) == limit || score.StartedSecondsAgo-score.PlayedSeconds > window {
			break
		}
		eased := easedFlowPhrase(score.Flow, newer)
		newer = score.Flow
		if !eased {
			out = append(out, score)
		}
	}
	return out
}

// preparedLookaheadLocked reports how far ahead of now a prepared motion
// decision takes effect: the rest of its stretch. A decision that applies now,
// or a spoken check-in, has none. Callers hold m.mu.
func (m *Manager) preparedLookaheadLocked(now time.Time, motionPlanning bool) time.Duration {
	if !motionPlanning || !m.motion.preparing || !m.motion.deadline.After(now) {
		return 0
	}
	return m.motion.deadline.Sub(now)
}

// sameMotionPhrase compares semantic shape and texture while deliberately
// ignoring speed and the scheduler's decision horizon. PhraseSeed is a backend
// compilation detail; it can refresh micro-motion without representing a new
// model-authored phrase.
func sameMotionPhrase(left, right Segment) bool {
	if left.Tempo != nil || right.Tempo != nil {
		return left.Tempo != nil && right.Tempo != nil && left.Tempo.Equal(*right.Tempo)
	}
	if left.Flow != nil || right.Flow != nil {
		return sameFlowPhrase(left.Flow, right.Flow)
	}
	if left.PatternID != "" || right.PatternID != "" {
		return left.PatternID == right.PatternID && samePhraseAreaFocus(left.AreaFocus, right.AreaFocus)
	}
	if left.Dynamic == nil || right.Dynamic == nil {
		return left.Dynamic == nil && right.Dynamic == nil
	}
	leftDynamic := motion.NormalizeDynamicDefinition(*left.Dynamic)
	rightDynamic := motion.NormalizeDynamicDefinition(*right.Dynamic)
	leftDynamic.SegmentSeconds = 0
	rightDynamic.SegmentSeconds = 0
	leftDynamic.PhraseSeed = 0
	rightDynamic.PhraseSeed = 0
	return reflect.DeepEqual(leftDynamic, rightDynamic)
}

func samePhraseAreaFocus(left, right *motion.AreaFocus) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// speedTrendLocked reports the direction of the last speed change. Callers hold
// the lock.
func (m *Manager) speedTrendLocked() string {
	if m.history.previousSpeed <= 0 || m.motion.segment.SpeedPercent <= 0 ||
		m.motion.segment.SpeedPercent == m.history.previousSpeed {
		return SpeedTrendSteady
	}
	if m.motion.segment.SpeedPercent > m.history.previousSpeed {
		return SpeedTrendRising
	}
	return SpeedTrendEasing
}

func (m *Manager) heldSegment() (Segment, *motion.PatternDefinition, bool) {
	if engine := m.options.Current(); engine != nil {
		snapshot := engine.Snapshot()
		if snapshot.Running || snapshot.Paused {
			if segment, pattern, ok := segmentFromMotionTarget(snapshot.Target, 0); ok {
				return segment, pattern, true
			}
		}
	}

	m.mu.Lock()
	target := m.motion.segment.Target(modeLabel(m.loop.mode), m.loop.mode)
	target.Pattern = m.motion.pattern
	target = cloneTarget(target)
	m.mu.Unlock()
	return segmentFromMotionTarget(target, 0)
}

func segmentFromMotionTarget(target motion.MotionTarget, durationMillis int64) (Segment, *motion.PatternDefinition, bool) {
	if target.TempoOnly && target.Tempo != nil {
		return NormalizeSegment(Segment{Tempo: target.Tempo, DurationMillis: durationMillis}), nil, true
	}
	if (target.PatternID == "" && target.Dynamic == nil && target.Flow == nil) || target.SpeedPercent <= 0 {
		return Segment{}, nil, false
	}
	copied := cloneTarget(target)
	segment := NormalizeSegment(Segment{
		PatternID:      copied.PatternID,
		SpeedPercent:   copied.SpeedPercent,
		AreaFocus:      copied.AreaFocus,
		Dynamic:        copied.Dynamic,
		Flow:           motion.CloneFlowSpec(copied.Flow),
		DurationMillis: durationMillis,
	})
	return segment, copied.Pattern, true
}

// rememberChoice records motion provenance and recent changed patterns. Holds
// do not pollute recency because no new content was played.
func (m *Manager) rememberChoice(mode string, choice segmentChoice) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loop.mode != mode {
		return
	}
	if mode == ModeAutopilot {
		m.events.decisionSource = choice.source
		// A positional hold may still replace the vibrator envelope.
		if choice.source == "hold" && choice.vibration != nil {
			m.events.decisionSource = "vibration"
		}
		if choice.requested {
			m.events.decisionSource = "requested_hold"
		}
	}
	if choice.source == "hold" || !choice.segment.hasContent() {
		return
	}
	if choice.segment.PatternID != "" {
		m.history.recentPatternIDs = append(m.history.recentPatternIDs, string(choice.segment.PatternID))
		if len(m.history.recentPatternIDs) > 4 {
			m.history.recentPatternIDs = m.history.recentPatternIDs[len(m.history.recentPatternIDs)-4:]
		}
	}
}

func modeLabel(mode string) string {
	if mode == ModeAutopilot {
		return "Autopilot"
	}
	return "Freestyle"
}

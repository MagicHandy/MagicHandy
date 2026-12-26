package modes

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

const (
	defaultPlanningLead       = 3 * time.Second
	minimumPlanningLead       = 1 * time.Second
	maximumPlanningLead       = 10 * time.Second
	speechBacklogRetry        = 5 * time.Second
	speechDecisionRetry       = 15 * time.Second
	speechPlaybackAckFallback = 2 * time.Minute
	motionCadenceSeedSalt     = int64(0x5deece66d)
	speechCadenceSeedSalt     = int64(0x6a09e667f3bcc909)
	// autoTimingJitter varies a planner's own horizon by up to this share either
	// way, so a favourite round number cannot become a metronome.
	autoTimingJitter = 0.12
	// recentCheckLimit is how many auto-timing horizons the planner is shown.
	recentCheckLimit = 6
)

// tickAutopilot advances independent motion and speech clocks. Motion work is
// always considered first so a due spoken check-in cannot delay a target
// boundary.
func (m *Manager) tickAutopilot(ctx context.Context) {
	if ctx.Err() != nil || !m.modeActive(ModeAutopilot) {
		return
	}
	engine := m.options.Current()
	var snapshot motion.ActiveMotionState
	if engine != nil {
		snapshot = engine.Snapshot()
	}
	if m.freezeIfPaused(ModeAutopilot, snapshot.Paused) {
		return
	}
	m.thawDeadline()

	if !snapshot.Running {
		if m.endsWithLostVibrator(ModeAutopilot, snapshot.Fault) {
			return
		}
		m.mu.Lock()
		stopped := m.user.stopped
		retryAt := m.motion.nextRetry
		generation := m.loop.generation
		m.mu.Unlock()
		if stopped {
			go m.Stop("user_stop_observed")
			return
		}
		if m.options.Now().Before(retryAt) {
			return
		}
		m.startNextSegment(ctx, ModeAutopilot, "autopilot_start", generation)
		return
	}

	now := m.options.Now()
	m.mu.Lock()
	work := m.motion.nextAutopilotWork(now)
	generation := m.loop.generation
	waitingID := m.speech.waitingID
	fallbackAt := m.speech.fallbackAt
	brief := m.motion.comeback != nil
	m.mu.Unlock()

	switch work {
	case waitForRetry:
		return
	case returnFromBriefChange:
		m.applyComeback(ctx, engine, generation)
		return
	case applyPlannedMotion:
		m.applyPendingAutopilotChoice(ctx, engine, generation)
		return
	case planNextMotion:
		m.planAutopilotMotion(ctx, engine, generation)
		return
	}

	// Sway is texture inside the live segment, so it is applied after boundary
	// work but before speech, and it never moves the segment deadline.
	if point, ok := m.dueSway(now, generation); ok {
		m.applyDueSway(ctx, engine, generation, point)
		return
	}
	if brief {
		// Composing a check-in takes seconds and would hold up the return.
		return
	}

	if waitingID != "" {
		if !fallbackAt.IsZero() && !now.Before(fallbackAt) {
			m.completeSpeechWait(waitingID, "playback_ack_timeout")
		}
		return
	}
	m.tickAutopilotSpeech(ctx, engine, generation)
}

func (m *Manager) planAutopilotMotion(ctx context.Context, engine Engine, generation uint64) {
	operationCtx, finish, ok := m.beginStartOperation(ctx, ModeAutopilot, generation, 0)
	if !ok {
		return
	}
	defer finish()

	choice := m.nextSegmentChoice(operationCtx, ModeAutopilot)
	if operationCtx.Err() != nil || !m.modeGenerationActive(ModeAutopilot, generation) {
		return
	}
	m.recordPlanningOutcome(choice, generation)
	now := m.options.Now()
	m.mu.Lock()
	if m.loop.mode != ModeAutopilot || m.loop.generation != generation || m.chat.pending || m.user.stopped {
		m.mu.Unlock()
		return
	}
	m.motion.lastDecisionTime = choice.decisionLatency
	if now.Before(m.motion.deadline) {
		copied := choice
		m.motion.pending = &copied
		m.mu.Unlock()
		m.trace(ModeAutopilot, "motion_planned", nil,
			fmt.Sprintf("%s %s variability=%s latency=%s%s",
				choice.source, choice.timingNote(), normalizeVariability(choice.variability), choice.decisionLatency,
				choice.sessionTraceNote()))
		return
	}
	m.mu.Unlock()
	m.applyAutopilotChoice(operationCtx, engine, choice, generation, "autopilot_segment")
}

func (m *Manager) applyPendingAutopilotChoice(ctx context.Context, engine Engine, generation uint64) {
	operationCtx, finish, ok := m.beginStartOperation(ctx, ModeAutopilot, generation, 0)
	if !ok {
		return
	}
	defer finish()

	m.mu.Lock()
	if m.loop.mode != ModeAutopilot || m.loop.generation != generation || m.motion.pending == nil {
		m.mu.Unlock()
		return
	}
	choice := *m.motion.pending
	m.motion.pending = nil
	m.mu.Unlock()
	m.applyAutopilotChoice(operationCtx, engine, choice, generation, "autopilot_segment")
}

func (m *Manager) applyAutopilotChoice(
	ctx context.Context,
	engine Engine,
	choice segmentChoice,
	generation uint64,
	reason string,
) {
	if choice.edgeAction != "" && m.options.ApplyAutopilotEdge != nil {
		if err := m.options.ApplyAutopilotEdge(ctx, choice.edgeAction, choice.edgePlanID, generation); err != nil {
			m.backoffAutopilotChoice(ctx, generation, "autopilot_edge_unavailable", err)
		} else {
			m.trace(ModeAutopilot, "autopilot_edge_control", nil, choice.edgeAction)
		}
		return
	}
	if choice.source == "hold" {
		if err := m.applyHeldChannels(ctx, engine, choice); err != nil {
			m.backoff(ModeAutopilot, generation, "held_channel_failed", err)
			return
		}
		if !m.armAutopilotChoice(ModeAutopilot, &choice, generation) {
			return
		}
		m.rememberChoice(ModeAutopilot, choice)
		m.tracePlanned(ModeAutopilot, "autopilot_hold", choice)
		m.observeChoice(ModeAutopilot, choice)
		return
	}
	choice.comeback = m.comebackFor(engine, choice)
	state, err := engine.ApplyTarget(ctx, m.choiceTarget(ModeAutopilot, choice), reason)
	if err != nil {
		m.backoffAutopilotChoice(ctx, generation, "segment_failed", err)
		return
	}
	choice.appliedPerceptual = clonePerceptualSummary(state.Perceptual)
	if !m.armAutopilotChoice(ModeAutopilot, &choice, generation) {
		return
	}
	m.rememberChoice(ModeAutopilot, choice)
	m.tracePlanned(ModeAutopilot, reason, choice)
	m.observeChoice(ModeAutopilot, choice)
	if state.RecentCommandLatencyMillis > 0 {
		m.mu.Lock()
		if m.loop.mode == ModeAutopilot && m.loop.generation == generation {
			transportLatency := time.Duration(state.RecentCommandLatencyMillis) * time.Millisecond
			if transportLatency > m.motion.lastDecisionTime {
				m.motion.lastDecisionTime = transportLatency
			}
		}
		m.mu.Unlock()
	}
}

func (m *Manager) backoffAutopilotChoice(ctx context.Context, generation uint64, event string, err error) {
	m.mu.Lock()
	if ctx.Err() != nil || m.loop.mode != ModeAutopilot || !m.ownsAutopilotGenerationLocked(generation) || m.user.stopped || m.chat.pending {
		m.mu.Unlock()
		return
	}
	m.motion.nextRetry = m.options.Now().Add(restartBackoff)
	m.motion.pending = nil
	m.motion.deadline, m.motion.planAt = m.motion.nextRetry, m.motion.nextRetry
	m.mu.Unlock()
	m.trace(ModeAutopilot, event, nil, err.Error())
}

// ownsAutopilotGenerationLocked reports whether a scheduler pass bound to
// generation may still change the schedule. An autonomous Edge control
// advances the generation itself before its device call; if nothing else has
// advanced it since, a failed call still belongs to the pass that made it.
func (m *Manager) ownsAutopilotGenerationLocked(generation uint64) bool {
	step := m.motion.edgeStep
	return m.loop.generation == generation || (step.from == generation && step.to == m.loop.generation)
}

// recordAutonomousEdgeStepLocked notes the generation step an autonomous Edge
// control has just taken for itself.
func (m *Manager) recordAutonomousEdgeStepLocked(t *EdgeTurn) {
	if t.Autonomous() {
		m.motion.edgeStep = generationStep{from: t.generation, to: m.loop.generation}
	}
}

func (m *Manager) armAutopilotChoice(mode string, choice *segmentChoice, generation uint64) bool {
	now := m.options.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loop.mode != mode || m.loop.generation != generation || m.user.stopped || m.user.paused || m.chat.pending {
		return false
	}
	previousSpeed := m.motion.segment.SpeedPercent
	if choice.decisionLatency > 0 {
		m.motion.lastDecisionTime = choice.decisionLatency
	}
	m.observeAutopilotPhraseLocked(now, *choice)
	m.rememberPositionBandLocked(choice.appliedPerceptual)
	var duration time.Duration
	if choice.nextCheck > 0 {
		duration = m.modelHorizonLocked(choice.nextCheck)
		m.rememberCheckLocked(*choice)
	} else {
		duration = m.sampleMotionDelayLocked(choice.timing)
		if choice.segment.Dynamic != nil && choice.segment.Dynamic.SegmentSeconds > 0 {
			requested := time.Duration(choice.segment.Dynamic.SegmentSeconds) * time.Second
			settings := m.options.AutopilotSettings()
			minimumSeconds, maximumSeconds := settings.MotionWindow()
			minimum := time.Duration(minimumSeconds) * time.Second
			maximum := time.Duration(maximumSeconds) * time.Second
			if minimum > 0 && requested < minimum {
				requested = minimum
			}
			if maximum >= minimum && requested > maximum {
				requested = maximum
			}
			duration = requested
		}
	}
	if m.options.MaxSegmentDuration > 0 && duration > m.options.MaxSegmentDuration {
		duration = m.options.MaxSegmentDuration
	}
	duration = m.armComebackLocked(now, choice, duration)
	choice.segment.DurationMillis = duration.Milliseconds()
	m.motion.segment = choice.segment
	m.motion.pattern = choice.pattern
	m.motion.segmentIdx++
	m.motion.deadline = now.Add(duration)
	m.motion.planAt = m.planAtLocked(now, duration)
	m.motion.pending = nil
	if choice.segment.SpeedPercent != previousSpeed {
		m.history.previousSpeed = previousSpeed
		m.history.speedChangedAt = now
	}
	m.rememberChoiceSpeedLocked(choice, now)
	m.motion.swayPoints = m.planSwayLocked(now, duration, *choice, generation)
	m.motion.nextRetry = time.Time{}
	if m.speech.deadline.IsZero() && m.speech.waitingID == "" {
		m.scheduleSpeechLocked(now, TimingNormal)
	}
	return true
}

// SpeedStep is one recent stretch's speed and how long ago it began.
// Interactive marks a speed the person set through chat; it carries no words.
type SpeedStep struct {
	SpeedPercent     int
	EffectivePercent float64 // Fitted estimate, zero when unavailable.
	SecondsAgo       int
	Interactive      bool
}

type speedMark struct {
	speedPercent     int
	effectivePercent float64
	at               time.Time
	interactive      bool
}

// EarlierScore is a distinct continuous score that played earlier in the run.
type EarlierScore struct {
	Flow              *motion.FlowSpec
	StartedSecondsAgo int
	PlayedSeconds     int
}

type phraseMark struct {
	flow         *motion.FlowSpec
	since, until time.Time
	// heard marks a score that played while the person spoke.
	heard bool
}

// rememberEarlierPhraseLocked keeps the continuous score that next is
// replacing, so a person can ask for it again. A score that returns replaces
// its older entry. Callers hold m.mu.
func (m *Manager) rememberEarlierPhraseLocked(now time.Time, next *motion.FlowSpec) {
	flow, heard := m.history.currentPhrase.Flow, m.history.currentPhraseHeard
	m.history.currentPhraseHeard = false
	// A score replaced at the moment it began never played.
	if flow == nil || m.history.scoreChangedAt.IsZero() || !now.After(m.history.scoreChangedAt) {
		return
	}
	marks := m.history.earlierPhrases[:0:0]
	for _, mark := range m.history.earlierPhrases {
		if sameFlowPhrase(mark.flow, flow) {
			heard = heard || mark.heard
			continue
		}
		marks = append(marks, mark)
	}
	marks = append(marks, phraseMark{flow: motion.CloneFlowSpec(flow), since: m.history.scoreChangedAt, until: now, heard: heard})
	m.history.earlierPhrases = keepEarlierPhrases(marks, next)
}

// keepEarlierPhrases keeps the three latest scores and up to three older ones
// that played while the person spoke, oldest first. Planning can change the
// character every stretch, and a person refers back to what they were feeling
// when they spoke. Versions of one phrase eased for pace share a single place
// among the latest, so asking for more speed cannot push out other ideas. The
// eased versions stay recallable beside the older ones.
func keepEarlierPhrases(marks []phraseMark, playing *motion.FlowSpec) []phraseMark {
	const latest, heard = 3, 3
	keep := make([]bool, len(marks))
	phrases, kept := 0, 0
	newer := playing
	for i := len(marks) - 1; i >= 0; i-- {
		eased := easedFlowPhrase(marks[i].flow, newer)
		newer = marks[i].flow
		switch {
		case !eased && phrases < latest:
			keep[i] = true
			phrases++
		case (marks[i].heard || eased) && kept < heard:
			keep[i] = true
			kept++
		}
	}
	out := make([]phraseMark, 0, latest+heard)
	for i, mark := range marks {
		if keep[i] {
			out = append(out, mark)
		}
	}
	return out
}

func (m *Manager) earlierScoresLocked(now time.Time) []EarlierScore {
	scores := make([]EarlierScore, 0, len(m.history.earlierPhrases))
	for i := len(m.history.earlierPhrases) - 1; i >= 0; i-- {
		mark := m.history.earlierPhrases[i]
		// The score that is playing now is not an earlier one.
		if m.history.currentPhrase.Flow != nil && sameFlowPhrase(mark.flow, m.history.currentPhrase.Flow) {
			continue
		}
		scores = append(scores, EarlierScore{Flow: motion.CloneFlowSpec(mark.flow),
			StartedSecondsAgo: max(0, int(now.Sub(mark.since)/time.Second)), PlayedSeconds: max(0, int(mark.until.Sub(mark.since)/time.Second))})
	}
	return scores
}

// EarlierScores reports the run's earlier distinct continuous scores, newest
// first, for a live chat turn. Planning receives only the recent subset as
// observations, without recall IDs or old requests to repeat.
func (m *Manager) EarlierScores() []EarlierScore {
	now := m.options.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loop.mode != ModeAutopilot {
		return nil
	}
	return m.earlierScoresLocked(now)
}

// Phrase identity ignores changes of speed and seed. A hold continues the
// latest applied stretch, which may have a different fit from the first
// stretch of that phrase. Never attribute an older chat edit to the hold.
func (m *Manager) rememberChoiceSpeedLocked(choice *segmentChoice, at time.Time) {
	speed := choice.segment.SpeedPercent
	if choice.source != "hold" || choice.appliedPerceptual != nil {
		m.rememberSpeedLocked(speed, at, false, choice.appliedPerceptual)
		return
	}
	mark := speedMark{speedPercent: speed, at: at}
	if recent := m.history.recentSpeeds; len(recent) > 0 {
		if last := recent[len(recent)-1]; last.speedPercent == speed {
			mark.effectivePercent = last.effectivePercent
		}
	}
	m.appendSpeedLocked(mark)
}

func (m *Manager) rememberSpeedLocked(speed int, at time.Time, interactive bool, summary *motion.PerceptualSummary) {
	mark := speedMark{speedPercent: speed, at: at, interactive: interactive}
	if summary != nil && summary.Pace.RequestedPercent == speed {
		mark.effectivePercent = summary.Pace.EffectivePercent
	}
	m.appendSpeedLocked(mark)
}

// Keep up to three minutes of stretch history so the planner can tell
// how long a pace has lasted. Callers hold m.mu.
func (m *Manager) appendSpeedLocked(mark speedMark) {
	if mark.speedPercent <= 0 {
		return
	}
	const window, limit = 3 * time.Minute, 16
	marks := append(m.history.recentSpeeds, mark)
	for len(marks) > limit || (len(marks) > 1 && mark.at.Sub(marks[0].at) > window) {
		marks = marks[1:]
	}
	m.history.recentSpeeds = marks
}

func (m *Manager) recentSpeedStepsLocked(now time.Time) []SpeedStep {
	steps := make([]SpeedStep, 0, len(m.history.recentSpeeds))
	for _, mark := range m.history.recentSpeeds {
		steps = append(steps, SpeedStep{SpeedPercent: mark.speedPercent, EffectivePercent: mark.effectivePercent, SecondsAgo: max(0, int(now.Sub(mark.at)/time.Second)), Interactive: mark.interactive})
	}
	return steps
}

// rememberPositionBandLocked retains only enough compiled history for the
// model to notice range sameness across hidden motion-only decisions. It does
// not suggest, score, or alter a target. Callers hold m.mu.
func (m *Manager) rememberPositionBandLocked(summary *motion.PerceptualSummary) {
	if summary == nil || summary.PositionMaxPercent <= summary.PositionMinPercent {
		return
	}
	m.history.recentPositionBands = append(m.history.recentPositionBands, PositionBand{
		MinimumPercent: summary.PositionMinPercent,
		MaximumPercent: summary.PositionMaxPercent,
	})
	const limit = 4
	if len(m.history.recentPositionBands) > limit {
		m.history.recentPositionBands = m.history.recentPositionBands[len(m.history.recentPositionBands)-limit:]
	}
}

// observeAutopilotPhraseLocked records what actually reached a segment
// boundary. A hold and a speed/horizon-only update both preserve phrase age;
// only a semantic shape/texture change resets it. Callers hold m.mu.
func (m *Manager) observeAutopilotPhraseLocked(now time.Time, choice segmentChoice) {
	if choice.source == "hold" {
		if m.history.currentPhrase.hasContent() {
			m.history.decisionsAtCurrentPhrase++
		}
		if choice.note == "" {
			m.history.consecutiveHolds++
		} else {
			m.history.consecutiveHolds = 0
		}
		return
	}
	m.history.consecutiveHolds = 0
	if !choice.segment.hasContent() {
		return
	}
	if !m.history.currentPhrase.hasContent() || !sameFeltMotionPhrase(
		m.history.currentPhrase, choice.segment, m.history.currentPerceptual, choice.appliedPerceptual,
	) {
		if !m.replacePhraseLocked(now, choice.segment, choice.appliedPerceptual) {
			return
		}
	}
	m.history.decisionsAtCurrentPhrase++
}

// replacePhraseLocked installs a different score and reports whether it
// continues the same phrase at another pace. Callers hold m.mu.
func (m *Manager) replacePhraseLocked(now time.Time, segment Segment, perceptual *motion.PerceptualSummary) bool {
	continued := easedFlowPhrase(m.history.currentPhrase.Flow, segment.Flow)
	m.rememberEarlierPhraseLocked(now, segment.Flow)
	m.history.currentPhrase = clonePhraseSegment(segment)
	m.history.currentPerceptual = clonePerceptualSummaryPointer(perceptual)
	m.history.scoreChangedAt = now
	if !continued {
		m.history.phraseChangedAt = now
		m.history.decisionsAtCurrentPhrase = 0
	}
	return continued
}

// observeInteractivePhraseLocked adopts user-authored shape without counting
// the chat turn as an autonomous reconsideration. Callers hold m.mu.
func (m *Manager) observeInteractivePhraseLocked(
	now time.Time,
	segment Segment,
	perceptual *motion.PerceptualSummary,
) {
	m.history.consecutiveHolds = 0
	if !segment.hasContent() {
		return
	}
	if !m.history.currentPhrase.hasContent() || !sameFeltMotionPhrase(
		m.history.currentPhrase, segment, m.history.currentPerceptual, perceptual,
	) {
		m.replacePhraseLocked(now, segment, perceptual)
	}
}

func sameFeltMotionPhrase(
	left, right Segment,
	leftPerceptual, rightPerceptual *motion.PerceptualSummary,
) bool {
	if sameMotionPhrase(left, right) {
		return true
	}
	if left.Dynamic == nil || right.Dynamic == nil || leftPerceptual == nil || rightPerceptual == nil {
		return false
	}
	return !leftPerceptual.MateriallyDifferent(*rightPerceptual)
}

func clonePerceptualSummary(summary motion.PerceptualSummary) *motion.PerceptualSummary {
	if summary.CommandedPeakVelocityPerSecond <= 0 {
		return nil
	}
	cloned := summary
	cloned.Pace.Limiters = append([]string(nil), summary.Pace.Limiters...)
	return &cloned
}

func clonePerceptualSummaryPointer(summary *motion.PerceptualSummary) *motion.PerceptualSummary {
	if summary == nil {
		return nil
	}
	cloned := *summary
	cloned.Pace.Limiters = append([]string(nil), summary.Pace.Limiters...)
	return &cloned
}

func clonePhraseSegment(segment Segment) Segment {
	return Segment{
		PatternID: segment.PatternID,
		Dynamic:   cloneDynamicDefinition(segment.Dynamic),
		Flow:      motion.CloneFlowSpec(segment.Flow),
		AreaFocus: func() *motion.AreaFocus {
			if segment.AreaFocus == nil {
				return nil
			}
			focus := *segment.AreaFocus
			return &focus
		}(),
	}
}

func (m *Manager) tickAutopilotSpeech(ctx context.Context, engine Engine, generation uint64) {
	if m.options.DecideSpeech == nil || m.options.Announce == nil {
		return
	}
	now := m.options.Now()
	m.mu.Lock()
	deadline := m.speech.deadline
	m.mu.Unlock()
	if deadline.IsZero() || now.Before(deadline) {
		return
	}
	if !m.options.CanAnnounce() {
		m.retryAutopilotSpeech(generation, speechBacklogRetry, "speech_postponed", "voice backlog")
		return
	}

	operationCtx, finish, ok := m.beginStartOperation(ctx, ModeAutopilot, generation, 0)
	if !ok {
		return
	}
	defer finish()
	choice := m.runDecision(operationCtx, m.options.DecideSpeech, false)
	if operationCtx.Err() != nil || !m.modeGenerationActive(ModeAutopilot, generation) {
		return
	}
	if choice.source == "speech_error" || choice.say == "" {
		if choice.source == "speech_skipped" {
			m.mu.Lock()
			delay := m.sampleSpeechDelayLocked(TimingLater)
			m.mu.Unlock()
			m.retryAutopilotSpeech(generation, delay, "speech_skipped", "model chose a quiet check-in")
			return
		}
		m.retryAutopilotSpeech(generation, speechDecisionRetry, "speech_failed", choice.note)
		return
	}

	announcement := m.options.Announce(operationCtx, choice.say, choice.speechSource)
	if operationCtx.Err() != nil || !m.modeGenerationActive(ModeAutopilot, generation) {
		return
	}
	if !announcement.Published {
		m.retryAutopilotSpeech(generation, speechDecisionRetry, "speech_publish_failed", "")
		return
	}
	// Canonical Chat publication admits the coupled action. Applying motion
	// first could leave an unexplained device change when persistence or speech
	// publication failed.
	m.applyAutopilotSpeechMotion(operationCtx, engine, generation, choice)
	if operationCtx.Err() != nil || !m.modeGenerationActive(ModeAutopilot, generation) {
		return
	}
	m.armAutopilotSpeech(generation, choice.say, choice.timing, announcement)
}

func (m *Manager) retryAutopilotSpeech(generation uint64, delay time.Duration, event string, note string) {
	m.mu.Lock()
	if m.loop.mode != ModeAutopilot || m.loop.generation != generation || m.user.stopped {
		m.mu.Unlock()
		return
	}
	m.speech.deadline = m.options.Now().Add(delay)
	m.mu.Unlock()
	m.trace(ModeAutopilot, event, nil, note)
}

func (m *Manager) applyAutopilotSpeechMotion(
	ctx context.Context,
	engine Engine,
	generation uint64,
	choice segmentChoice,
) {
	if choice.source == "hold" || !choice.segment.hasContent() {
		if err := m.applyHeldChannels(ctx, engine, choice); err != nil {
			m.trace(ModeAutopilot, "speech_vibration_failed", nil, err.Error())
		}
		return
	}
	motionChoice := choice
	motionChoice.source = "speech"
	motionChoice.timing = TimingNormal
	state, err := engine.ApplyTarget(
		ctx,
		m.choiceTarget(ModeAutopilot, motionChoice),
		"autopilot_speech",
	)
	if err != nil {
		if ctx.Err() == nil {
			m.trace(ModeAutopilot, "speech_motion_failed", nil, err.Error())
		}
		return
	}
	motionChoice.appliedPerceptual = clonePerceptualSummary(state.Perceptual)
	if m.armAutopilotChoice(ModeAutopilot, &motionChoice, generation) {
		m.rememberChoice(ModeAutopilot, motionChoice)
		m.tracePlanned(ModeAutopilot, "autopilot_speech", motionChoice)
	}
}

func (m *Manager) armAutopilotSpeech(
	generation uint64,
	say string,
	timing TimingPreference,
	announcement Announcement,
) {
	m.mu.Lock()
	if m.loop.mode != ModeAutopilot || m.loop.generation != generation || m.user.stopped {
		m.mu.Unlock()
		return
	}
	m.speech.lastSay = say
	m.speech.nextTiming = timing
	if announcement.AwaitPlayback && announcement.RequestID != "" {
		m.speech.deadline = time.Time{}
		m.speech.waitingID = announcement.RequestID
		m.speech.fallbackAt = m.options.Now().Add(speechPlaybackAckFallback)
	} else {
		m.scheduleSpeechLocked(m.options.Now(), timing)
	}
	m.mu.Unlock()
	m.trace(ModeAutopilot, "speech_published", nil,
		fmt.Sprintf("next=%s playback=%t", timing, announcement.AwaitPlayback))
}

// NotifySpeechPlaybackComplete starts the next speech interval after audible
// playback, not after inference or enqueue completion.
func (m *Manager) NotifySpeechPlaybackComplete(requestID string) bool {
	return m.completeSpeechWait(requestID, "playback_complete")
}

func (m *Manager) completeSpeechWait(requestID string, reason string) bool {
	m.mu.Lock()
	if m.loop.mode != ModeAutopilot || requestID == "" || m.speech.waitingID != requestID {
		m.mu.Unlock()
		return false
	}
	timing := m.speech.nextTiming
	m.speech.waitingID = ""
	m.speech.fallbackAt = time.Time{}
	m.scheduleSpeechLocked(m.options.Now(), timing)
	m.mu.Unlock()
	m.trace(ModeAutopilot, reason, nil, fmt.Sprintf("next=%s", timing))
	return true
}

// NotifyAutopilotSettingsChanged applies saved cadence preferences to the live
// session without retargeting current motion.
func (m *Manager) NotifyAutopilotSettingsChanged() {
	now := m.options.Now()
	m.mu.Lock()
	m.suspendEdgeLocked("Settings changed. Resume when ready.")
	m.clearPlanningFailuresLocked()
	if m.loop.mode != ModeAutopilot || m.user.stopped {
		m.mu.Unlock()
		return
	}
	m.loop.generation++
	m.cancelOperationLocked()
	m.motion.pending = nil
	m.motion.swayPoints = nil
	m.motion.deadline = now.Add(m.sampleMotionDelayLocked(TimingNormal))
	m.motion.planAt = m.planAtLocked(now, m.motion.deadline.Sub(now))
	m.speech.waitingID = ""
	m.speech.fallbackAt = time.Time{}
	m.scheduleSpeechLocked(now, TimingNormal)
	m.mu.Unlock()
	m.trace(ModeAutopilot, "cadence_settings_changed", nil, "")
}

func (m *Manager) scheduleSpeechLocked(now time.Time, timing TimingPreference) {
	settings := m.options.AutopilotSettings()
	_, _, enabled := settings.SpeechWindow()
	if !enabled || m.options.DecideSpeech == nil || m.options.Announce == nil {
		m.speech.deadline = time.Time{}
		return
	}
	m.speech.deadline = now.Add(m.sampleSpeechDelayLocked(timing))
}

func (m *Manager) sampleMotionDelayLocked(timing TimingPreference) time.Duration {
	settings := m.options.AutopilotSettings()
	minimum, maximum := settings.MotionWindow()
	m.ensureCadenceRNGsLocked()
	return m.sampleCadenceLocked(minimum, maximum, timing, m.motion.cadenceRNG)
}

func (m *Manager) sampleSpeechDelayLocked(timing TimingPreference) time.Duration {
	settings := m.options.AutopilotSettings()
	minimum, maximum, enabled := settings.SpeechWindow()
	if !enabled {
		return 0
	}
	m.ensureCadenceRNGsLocked()
	return m.sampleCadenceLocked(minimum, maximum, timing, m.speech.cadenceRNG)
}

// modelHorizonLocked turns a planner's own horizon into a segment duration.
// The model chose the length; seeded variation keeps a repeated round number
// from playing as a metronome, and the auto-timing bounds always hold.
func (m *Manager) modelHorizonLocked(requested time.Duration) time.Duration {
	m.ensureCadenceRNGsLocked()
	seconds := requested.Seconds() * (1 + autoTimingJitter*(2*m.motion.cadenceRNG.Float64()-1))
	seconds = min(max(math.Round(seconds), float64(m.options.AutopilotSettings().AutoTimingFloorSeconds())),
		float64(config.AutopilotAutoTimingMaxSeconds))
	return time.Duration(seconds) * time.Second
}

// rememberCheckLocked keeps the planner's latest horizons, as it asked for
// them within the bounds, so the next turn can see whether it has settled on
// one length. Callers hold m.mu.
func (m *Manager) rememberCheckLocked(choice segmentChoice) {
	seconds := min(max(int(choice.nextCheck/time.Second), m.options.AutopilotSettings().AutoTimingFloorSeconds()), config.AutopilotAutoTimingMaxSeconds)
	brief := 0
	if choice.comeback != nil {
		brief = int(choice.returnAfter / time.Second)
	}
	m.history.recentChecks = append(m.history.recentChecks, seconds)
	m.history.recentReturns = append(m.history.recentReturns, brief)
	if len(m.history.recentChecks) > recentCheckLimit {
		m.history.recentChecks = m.history.recentChecks[len(m.history.recentChecks)-recentCheckLimit:]
		m.history.recentReturns = m.history.recentReturns[len(m.history.recentReturns)-recentCheckLimit:]
	}
}

// cadenceBands place the model's timing answer inside the person's window:
// each is a share of the window and the triangle's peak within it. Soon and
// later sit near the ends with little overlap, so the model's answer is felt;
// the triangle keeps every draw varied and away from a metronome.
var cadenceBands = map[TimingPreference]struct{ low, peak, high float64 }{
	TimingSoon:   {0, 0.12, 0.4},
	TimingNormal: {0.25, 0.5, 0.75},
	TimingLater:  {0.6, 0.88, 1},
}

// sampleCadenceLocked draws a delay inside the window, shaped by the model's
// soon/normal/later answer (always: the answer is the model's to make).
func (m *Manager) sampleCadenceLocked(minimumSeconds, maximumSeconds int, timing TimingPreference, rng *rand.Rand) time.Duration {
	if minimumSeconds > maximumSeconds {
		minimumSeconds, maximumSeconds = maximumSeconds, minimumSeconds
	}
	minimumSeconds = max(minimumSeconds, config.AutopilotMinimumIntervalSeconds)
	maximumSeconds = max(maximumSeconds, minimumSeconds)
	span := float64(maximumSeconds - minimumSeconds)
	band := cadenceBands[normalizeTiming(timing)]
	share := triangular(rng.Float64(), band.low, band.peak, band.high)
	return time.Duration(minimumSeconds+int(math.Round(share*span))) * time.Second
}

// triangular maps u in [0,1) onto a triangle from low to high peaking at peak.
func triangular(u, low, peak, high float64) float64 {
	width := high - low
	if width <= 0 {
		return low
	}
	split := (peak - low) / width
	if u < split {
		return low + math.Sqrt(u*width*(peak-low))
	}
	return high - math.Sqrt((1-u)*width*(high-peak))
}

func (m *Manager) ensureCadenceRNGsLocked() {
	if m.motion.planner == nil {
		m.motion.planner = NewPlanner(m.options.Seed)
	}
	seed := m.motion.planner.Seed()
	if m.motion.cadenceRNG == nil {
		m.motion.cadenceRNG = newCadenceRNG(seed, motionCadenceSeedSalt)
	}
	if m.speech.cadenceRNG == nil {
		m.speech.cadenceRNG = newCadenceRNG(seed, speechCadenceSeedSalt)
	}
}

func newCadenceRNG(seed int64, salt int64) *rand.Rand {
	//nolint:gosec // Reproducible cadence variation, never security material.
	return rand.New(rand.NewSource(seed ^ salt))
}

// planAtLocked chooses when to plan the decision that follows a stretch armed
// now. Prepared decisions are planned at once and wait for the boundary, so an
// external model's latency never delays it; otherwise planning starts one
// measured decision latency before the boundary. Callers hold m.mu.
func (m *Manager) planAtLocked(now time.Time, duration time.Duration) time.Time {
	m.motion.preparing = m.options.PrepareNextDecision != nil && m.options.PrepareNextDecision()
	if m.motion.preparing {
		return now
	}
	return now.Add(duration).Add(-m.planningLeadLocked(duration))
}

func (m *Manager) planningLeadLocked(duration time.Duration) time.Duration {
	lead := m.motion.lastDecisionTime + 500*time.Millisecond
	if m.motion.lastDecisionTime <= 0 {
		lead = defaultPlanningLead
	}
	if lead < minimumPlanningLead {
		lead = minimumPlanningLead
	}
	if lead > maximumPlanningLead {
		lead = maximumPlanningLead
	}
	if maximum := duration / 2; maximum > 0 && lead > maximum {
		lead = maximum
	}
	return lead
}

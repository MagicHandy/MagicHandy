package modes

import (
	"context"
	"math/rand"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// State records have explicit owners and are all protected by Manager.mu.
// They add no locks or goroutines: a transition across records stays atomic.
type modeLoopState struct {
	mode            string
	cancel          context.CancelFunc
	done            chan struct{}
	generation      uint64
	wasPaused       bool
	operationID     uint64
	operationMode   string
	operationCancel context.CancelFunc
	// answeredFault is the engine fault that was already there when the mode
	// started. A later one belongs to a run this mode was driving.
	answeredFault motion.Fault
}

type userControlState struct {
	// paused closes the gap while Engine.Pause is doing transport I/O but has
	// not yet published its final paused snapshot.
	paused          bool
	intentID        uint64
	pauseConfirmed  uint64
	autopilotPause  uint64
	resumeConfirmed uint64
	pending         map[uint64]struct{}
	stopped         bool
}

type chatRecoveryState struct {
	target    *motion.MotionTarget
	keepalive bool
	pending   bool
	// pendingOwner is the generation that began the handoff. Chat activity can
	// advance the live generation while that same handoff is still unwinding.
	pendingOwner uint64
	activity     bool
	activityID   uint64
	version      uint64
}

func (s *chatRecoveryState) beginActivity() uint64 {
	s.activityID++
	s.activity = true
	return s.activityID
}

func (s *chatRecoveryState) completeActivity(id uint64) {
	if id == s.activityID {
		s.activity = false
	}
}

type motionScheduleState struct {
	planner          *Planner
	segment          Segment
	pattern          *motion.PatternDefinition
	deadline         time.Time
	nextRetry        time.Time
	segmentIdx       int
	planAt           time.Time
	pending          *segmentChoice
	comeback         *comeback // the motion a brief change returns to
	lastDecisionTime time.Duration
	preparing        bool // the next decision is planned at once, for this stretch's deadline
	cadenceRNG       *rand.Rand
	swayRNG          *rand.Rand
	// swayPoints is the remaining intra-segment speed schedule, in time order.
	swayPoints []swayPoint
	// edgeStep is the one generation step an autonomous Edge control took
	// for itself before its device call, so a failure can keep its backoff.
	edgeStep generationStep
}

// generationStep records a single generation advance from one value to the
// next. A later advance by anything else leaves it stale.
type generationStep struct{ from, to uint64 }

type speechScheduleState struct {
	lastSay    string
	deadline   time.Time
	waitingID  string
	fallbackAt time.Time
	nextTiming TimingPreference
	cadenceRNG *rand.Rand
}

type motionHistoryState struct {
	recentPatternIDs    []string
	recentPositionBands []PositionBand
	recentSpeeds        []speedMark
	recentChecks        []int // the planner's latest auto-timing horizons, seconds
	recentReturns       []int // beside each, its brief change in seconds; zero stayed
	earlierPhrases      []phraseMark
	// currentPhraseHeard is set when the person speaks while the current
	// phrase plays; such phrases stay recallable longer.
	currentPhraseHeard bool
	// Speed age and direction distinguish deliberate plateaus from accidents
	// in the session facts handed to the model.
	speedChangedAt time.Time
	previousSpeed  int
	// Phrase history excludes speed and decision horizon so small pace nudges
	// cannot make a long-repeated shape look new to the model. Easing a
	// directional accent for more travel is such a nudge: the phrase keeps its
	// age, while scoreChangedAt dates the exact score for recall.
	currentPhrase            Segment
	currentPerceptual        *motion.PerceptualSummary
	phraseChangedAt          time.Time
	scoreChangedAt           time.Time
	decisionsAtCurrentPhrase int
	consecutiveHolds         int
	arc                      arcState
}

type modeEventState struct {
	rejection        PlanningRejection
	planningFailures int
	lastEvent        string
	lastEventAt      time.Time
	decisionSource   string
}

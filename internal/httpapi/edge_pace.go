package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/chat"
	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/modes"
	"github.com/mapledaemon/MagicHandy/internal/motion"
)

type edgePaceKey struct {
	input    modes.EdgePaceInput
	settings [32]byte
	stop     uint64
}

type preparedEdgePace struct {
	key     edgePaceKey
	cancel  context.CancelFunc
	done    chan struct{}
	choices chat.EdgePaceChoices
	err     error
	retryAt time.Time // guarded by the cache lock
}

// Background work produces two numbers only. The user request owns dispatch.
type edgePaceCache struct {
	mu     sync.Mutex
	work   *preparedEdgePace
	closed bool
	wg     sync.WaitGroup
}

func (c *edgePaceCache) reset(closing bool) {
	c.mu.Lock()
	if closing {
		c.closed = true
	}
	if c.work != nil {
		c.work.cancel()
		c.work = nil
	}
	c.mu.Unlock()
	if closing {
		c.wg.Wait()
	}
}

func (s *Server) readEdgePaceHistory(ctx context.Context, session string, tempo bool) (string, []motion.EdgePaceSample) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	if session == "" {
		session, _ = s.chatLog.ActiveSessionIDContext(ctx)
	}
	if session == "" {
		return "", nil
	}
	recent, _ := s.chatLog.RecentEdgePaces(ctx, session, tempo)
	return session, recent
}

func (s *Server) edgePaceKey(input modes.EdgePaceInput) edgePaceKey {
	cfg, _ := s.store.Snapshot()
	encoded, _ := json.Marshal(cfg.LLM)
	return edgePaceKey{input: input, settings: sha256.Sum256(encoded), stop: s.stopSequence.Load()}
}

func (s *Server) prepareEdgePaces() {
	cfg, _ := s.store.Snapshot()
	if cfg.LLM.MotionGenerationMode == config.LLMMotionModeOff || s.quiescing.Load() || s.modes == nil {
		return
	}
	model, err := edgePaceModel(cfg.LLM)
	if err != nil || !model.ModelFeatures().PrepareDecisions {
		return
	}
	input, ok := s.modes.EdgePaceSnapshot()
	if !ok || input.Minimum == input.Maximum {
		s.edgePaces.reset(false)
		return
	}
	read, finish := context.WithTimeout(s.lifecycleCtx, 10*time.Millisecond)
	input.Session, _ = s.chatLog.ActiveSessionIDContext(read)
	finish()
	if input.Session == "" {
		return
	}
	key := s.edgePaceKey(input)
	c := &s.edgePaces
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if w := c.work; w != nil && w.key == key && (w.retryAt.IsZero() || time.Now().Before(w.retryAt)) {
		return
	}
	if c.work != nil {
		c.work.cancel()
	}
	ctx, cancel := context.WithTimeout(s.lifecycleCtx, 20*time.Second)
	w := &preparedEdgePace{key: key, cancel: cancel, done: make(chan struct{})}
	c.work = w
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer close(w.done)
		defer cancel()
		w.choices, w.err = s.proposeEdgePaces(ctx, input, llmRequestAutonomous)
		if w.err != nil {
			c.mu.Lock()
			if c.work == w {
				if errors.Is(w.err, context.Canceled) {
					c.work = nil // interactive chat preempted the speculative request
				} else {
					// Repeated state changes must not hammer a failing provider.
					// A real button press can still request a fresh choice immediately.
					w.retryAt = time.Now().Add(5 * time.Second)
				}
			}
			c.mu.Unlock()
		}
	}()
}

func (s *Server) buttonPaces(ctx context.Context, key edgePaceKey) (chat.EdgePaceChoices, error) {
	cfg, _ := s.store.Snapshot()
	if cfg.LLM.MotionGenerationMode == config.LLMMotionModeOff {
		p := key.input
		return chat.EdgePaceChoices{Gentler: max(p.Minimum, p.Pace-5), Faster: min(p.Maximum, p.Pace+5)}, nil
	}
	c := &s.edgePaces
	c.mu.Lock()
	w := c.work
	c.mu.Unlock()
	if w != nil && w.key == key {
		select {
		case <-ctx.Done():
			return chat.EdgePaceChoices{}, ctx.Err()
		case <-w.done:
			if w.err == nil {
				return w.choices, nil
			}
		}
	}
	return s.proposeEdgePaces(ctx, key.input, llmRequestInteractive)
}

// The Decisions service does not generate button paces. Its delegated
// conversation connection owns both the request and its preload capability.
func edgePaceModel(settings config.LLMSettings) (config.LLMSettings, error) {
	if settings.MotionPlanner.Provider == config.MotionPlannerDecisions {
		return settings.ConversationSettings(), nil
	}
	return settings.PlanningSettings()
}

func (s *Server) proposeEdgePaces(ctx context.Context, input modes.EdgePaceInput, priority llmRequestPriority) (chat.EdgePaceChoices, error) {
	cfg, _ := s.store.Snapshot()
	model, err := edgePaceModel(cfg.LLM)
	if err != nil {
		return chat.EdgePaceChoices{}, err
	}
	if cfg.LLM.MotionGenerationMode == config.LLMMotionModeOff {
		return chat.EdgePaceChoices{}, errors.New("model motion is off")
	}
	provider, err := s.prepareLLMProvider(model)
	if err != nil {
		return chat.EdgePaceChoices{}, err
	}
	lease, _, release, err := s.acquireProviderRequest(ctx, priority, model)
	if err != nil {
		return chat.EdgePaceChoices{}, err
	}
	defer release()
	service := chat.EdgeService{Provider: provider, Model: model.Model, ReasoningMode: model.ReasoningMode}
	session, err := s.chatLog.ActiveSessionIDContext(lease)
	if err != nil || session != input.Session {
		return chat.EdgePaceChoices{}, modes.ErrEdgeChanged
	}
	if model.ModelCapabilityLevel() == config.ModelCapabilityAdvanced {
		service.MaxTokens = max(model.MaxOutputTokens, model.ConnectionOutputFloor())
		service.ReasoningBudgetTokens = managedLlamaReasoningBudget(model, s.managedLLM.Snapshot().Runtime.Current)
	}
	var history []motion.EdgePaceSample
	if cfg.LLM.MotionPlanner.ContextPolicy != config.ContextTechnical {
		_, history = s.readEdgePaceHistory(lease, input.Session, input.TempoOnly)
	}
	state := chat.EdgeContext{TempoOnly: input.TempoOnly, PreviousSpeed: input.Previous, HoldingSpeed: input.Pace, SpeedMin: input.Minimum, SpeedMax: input.Maximum, RangeMin: input.RangeMin, RangeMax: input.RangeMax}
	return service.PaceChoices(lease, state, history)
}

func (s *Server) handleEdgePace(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	status, err := s.adjustEdgePace(r)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) adjustEdgePace(r *http.Request) (modes.Status, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	query := r.URL.Query()
	action := query.Get("action")
	if action != "gentler" && action != "faster" {
		return modes.Status{}, errors.New("unknown Edge adjustment")
	}
	read, finish := context.WithTimeout(ctx, 25*time.Millisecond)
	session, err := s.chatLog.ActiveSessionIDContext(read)
	finish()
	if err != nil {
		return modes.Status{}, err
	}
	input, turn, err := s.modes.BeginEdgePace(ctx, query.Get("hold_id"), session, action == "faster", cancel)
	if err != nil {
		return modes.Status{}, err
	}
	defer s.modes.EndEdgePace(turn)
	input.Session = session
	key := s.edgePaceKey(input)
	choices, planErr := s.buttonPaces(ctx, key)
	if ctx.Err() != nil {
		return modes.Status{}, ctx.Err()
	}
	if planErr != nil {
		return modes.Status{}, errors.New("the model could not adjust the holding pace")
	}
	pace := choices.Gentler
	if action == "faster" {
		pace = choices.Faster
	}
	release, err := s.beginDeferredMotion(ctx)
	if err != nil {
		return modes.Status{}, err
	}
	defer release()
	read, finish = context.WithTimeout(ctx, 25*time.Millisecond)
	current, sessionErr := s.chatLog.ActiveSessionIDContext(read)
	finish()
	if sessionErr != nil || current != session || s.edgePaceKey(input) != key {
		return modes.Status{}, modes.ErrEdgeChanged
	}
	if err = s.modes.ApplyEdgeChat(ctx, turn, "tune", pace, nil, nil); err != nil {
		return modes.Status{}, err
	}
	s.prepareEdgePaces()
	return s.modes.Status(), nil
}

// Modes invokes this after engine acceptance, under the user-control lock.
// The next press therefore sees the evidence even on a second controller.
func (s *Server) rememberEdgePace(session string, tempo bool, sample motion.EdgePaceSample) {
	write, finish := context.WithTimeout(s.lifecycleCtx, 100*time.Millisecond)
	defer finish()
	if err := s.chatLog.RecordEdgePace(write, session, tempo, sample); err != nil {
		s.logger.Warn("could not save Edge pace feedback")
	}
}

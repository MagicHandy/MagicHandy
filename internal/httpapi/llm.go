package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

type llmRuntime struct {
	provider   llm.Provider
	httpClient *http.Client
	mu         sync.Mutex
	cached     llm.Provider
	cacheKey   string
	generation uint64
}

// Autoload is asynchronous and may include a cold multi-gigabyte model read.
// It must outlive the managed provider's readiness budget.
const llmAutoloadTimeout = 2 * time.Minute

func newLLMRuntime(runtime Runtime) llmRuntime {
	return llmRuntime{
		provider:   runtime.LLMProvider,
		httpClient: runtime.LLMHTTPClient,
	}
}

func (s *Server) newLLMProvider(ctx context.Context, settings config.LLMSettings) (llm.Provider, error) {
	return s.resolveLLMProvider(ctx, settings, true)
}

func (s *Server) resolveLLMProvider(ctx context.Context, settings config.LLMSettings, retain bool) (llm.Provider, error) {
	settings = settings.ConversationSettings()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.llm.provider != nil {
		return s.llm.provider, nil
	}
	if settings.IsHosted() {
		return s.hostedProvider(ctx, settings)
	}

	paths, err := s.managedProviderPaths(ctx, settings)
	if err != nil {
		return nil, err
	}

	key := llmCacheKey(settings, paths.key)
	s.llm.mu.Lock()
	defer s.llm.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if generation, ok := ctx.Value(llmGenerationKey{}).(uint64); ok && generation != s.llm.generation {
		return nil, context.Canceled
	}
	if s.llm.cached != nil && s.llm.cacheKey == key {
		provider := s.llm.cached
		return provider, nil
	}
	if retain && s.llm.cached != nil {
		if err := closeLLMProvider(s.llm.cached); err != nil {
			return nil, fmt.Errorf("close previous LLM provider: %w", err)
		}
	}
	if retain {
		s.llm.cached = nil
		s.llm.cacheKey = ""
	}

	timeout := time.Duration(settings.RequestTimeoutMillis) * time.Millisecond
	options := llm.HTTPProviderOptions{
		BaseURL: selectedLLMBaseURL(settings),
		Model:   settings.Model,
		Client:  s.llm.httpClient,
		Timeout: timeout,
	}
	if settings.ModelCapabilityLevel() != config.ModelCapabilitySimple {
		options.ContextSize = settings.LocalContextSize()
	}

	var provider llm.Provider
	switch settings.Provider {
	case config.LLMProviderLlamaCPP:
		if settings.LlamaCPPMode == config.LlamaCPPModeManaged {
			provider, err = llm.NewManagedLlamaCPPProvider(llm.ManagedLlamaCPPOptions{
				HTTPProviderOptions: options,
				RunnerPath:          paths.runner,
				Backend:             paths.backend,
				ModelSHA256:         paths.sha256,
				ModelPath:           paths.model,
				ContextSize:         settings.LocalContextSize(),
				ChatTemplateFile:    paths.template,
			})
		} else {
			provider, err = llm.NewLlamaCPPProvider(options)
		}
	case config.LLMProviderOllama:
		provider, err = llm.NewOllamaProvider(options)
	default:
		return nil, fmt.Errorf("unknown LLM provider %q", settings.Provider)
	}
	if err != nil {
		return nil, err
	}

	if retain {
		s.llm.cached = provider
		s.llm.cacheKey = key
	}
	return provider, nil
}

func (s *Server) startLLMAutoload(settings config.LLMSettings) {
	settings = settings.ConversationSettings()
	if s.llm.provider != nil ||
		settings.Provider != config.LLMProviderLlamaCPP ||
		settings.LlamaCPPMode != config.LlamaCPPModeManaged ||
		settings.ManagedLoadPolicy != config.LLMManagedLoadStartup {
		return
	}

	s.llmAutoloadMu.Lock()
	if s.llmAutoloadCancel != nil {
		s.llmAutoloadMu.Unlock()
		return
	}
	s.llmAutoloadID++
	autoloadID := s.llmAutoloadID
	ctx, cancel := context.WithCancel(s.lifecycleCtx)
	s.llmAutoloadCancel = cancel
	s.llmAutoloadWG.Add(1)
	s.llmAutoloadMu.Unlock()

	go func() {
		defer func() {
			s.llmAutoloadMu.Lock()
			if s.llmAutoloadID == autoloadID {
				s.llmAutoloadCancel = nil
			}
			s.llmAutoloadMu.Unlock()
			s.llmAutoloadWG.Done()
		}()

		loadCtx, loadCancel := context.WithTimeout(ctx, llmAutoloadTimeout)
		defer loadCancel()
		started := time.Now()
		loadCtx, _, releaseSlot, err := s.llmRequests.acquire(loadCtx, llmRequestAutonomous)
		if err != nil {
			return
		}
		defer releaseSlot()
		provider, err := s.newLLMProvider(loadCtx, settings)
		if err != nil {
			if loadCtx.Err() == nil {
				s.logger.Warn("managed LLM startup preload could not prepare", "error", err)
			}
			return
		}
		loadable, ok := provider.(llm.LoadableProvider)
		if !ok {
			return
		}
		status := loadable.Load(loadCtx)
		if loadCtx.Err() != nil {
			return
		}
		if !status.Available {
			s.logger.Warn("managed LLM startup preload failed",
				"elapsed_ms", time.Since(started).Milliseconds(), "message", status.Message)
			return
		}
		warmErr := warmManagedLLM(loadCtx, provider, settings.Model)
		if loadCtx.Err() != nil {
			return
		}
		if errors.Is(warmErr, context.Canceled) {
			s.logger.Info("managed LLM startup warmup yielded to an interactive request",
				"model", settings.Model, "elapsed_ms", time.Since(started).Milliseconds())
			return
		}
		if warmErr != nil {
			s.logger.Warn("managed LLM startup warmup failed; model remains available",
				"model", settings.Model, "error", warmErr)
		}
		s.logger.Info("managed LLM startup preload complete",
			"model", settings.Model, "elapsed_ms", time.Since(started).Milliseconds())
	}()
}

// warmManagedLLM moves llama.cpp's one-time generation graph setup into the
// asynchronous startup preload. The coordinator treats it as autonomous work,
// so an interactive chat cancels the warmup and takes the single model slot.
func warmManagedLLM(ctx context.Context, provider llm.Provider, model string) error {
	_, err := provider.StreamChat(ctx, llm.ChatRequest{
		Messages: []llm.Message{
			{Role: "system", Content: "Return exactly one JSON object and no other text."},
			{Role: "user", Content: `Return {"ready":true}.`},
		},
		Model:         model,
		Temperature:   0,
		MaxTokens:     16,
		ReasoningMode: "off",
	}, nil)
	if errors.Is(err, llm.ErrOutputTruncated) {
		return nil
	}
	return err
}

func (s *Server) stopLLMAutoload() {
	s.llmAutoloadMu.Lock()
	cancel := s.llmAutoloadCancel
	s.llmAutoloadCancel = nil
	s.llmAutoloadID++
	s.llmAutoloadMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.llmAutoloadWG.Wait()
}

func (s *Server) applyLLMSettingsTransition(ctx context.Context, previous, next config.LLMSettings) error {
	runtimeChanged := llmRuntimeSettingsChanged(previous, next) || llmRuntimeSettingsChanged(previous.LocalSettings(), next.LocalSettings())
	loadPolicyChanged := previous.ManagedLoadPolicy != next.ManagedLoadPolicy
	if !runtimeChanged && !loadPolicyChanged {
		return nil
	}
	finishChange := s.llmRequests.beginChange()
	defer finishChange()
	s.stopLLMAutoload()
	if err := s.llmRequests.waitIdle(ctx); err != nil {
		return err
	}
	var transitionErr error
	if runtimeChanged || next.ManagedLoadPolicy == config.LLMManagedLoadOnDemand {
		if err := s.closeLLM(); err != nil {
			transitionErr = fmt.Errorf("apply LLM settings: %w", err)
		}
	}
	s.startLLMAutoload(next)
	return transitionErr
}

func managedRuntimeBuildInProgress(build *llm.ManagedLlamaRuntimeBuild) bool {
	return build != nil && (build.Status == llm.RuntimeBuildStatusQueued || build.Status == llm.RuntimeBuildStatusBuilding)
}

func selectedLLMBaseURL(settings config.LLMSettings) string {
	settings = settings.ConversationSettings()
	if settings.ActiveConnection != nil {
		return settings.ActiveConnection.BaseURL
	}
	switch settings.Provider {
	case config.LLMProviderOllama:
		return settings.OllamaBaseURL
	case config.LLMProviderLlamaCPP:
		if settings.LlamaCPPMode == config.LlamaCPPModeManaged {
			return config.DefaultLlamaCPPBaseURL
		}
		return settings.LlamaCPPBaseURL
	default:
		return settings.LlamaCPPBaseURL
	}
}

func (s *Server) llmState(ctx context.Context) any {
	settings, _ := s.store.Snapshot()
	settings.LLM = settings.LLM.ConversationSettings()
	managed := settings.LLM.Provider == config.LLMProviderLlamaCPP && settings.LLM.LlamaCPPMode == config.LlamaCPPModeManaged
	state := map[string]any{
		"provider":                settings.LLM.Provider,
		"llama_cpp_mode":          settings.LLM.LlamaCPPMode,
		"base_url":                selectedLLMBaseURL(settings.LLM),
		"model":                   settings.LLM.Model,
		"prompt_set":              settings.LLM.PromptSet,
		"request_timeout_ms":      settings.LLM.RequestTimeoutMillis,
		"llama_cpp_context_size":  settings.LLM.LlamaCPPContextSize,
		"max_output_tokens":       settings.LLM.MaxOutputTokens,
		"reasoning_mode":          settings.LLM.ReasoningMode,
		"managed_load_policy":     settings.LLM.ManagedLoadPolicy,
		"model_manager_available": false,
	}
	var managedRuntimeInstalled bool
	if managed {
		runtimeSnapshot := s.managedLLM.Snapshot()
		runtimeStatus := runtimeSnapshot.Runtime
		state["managed_runtime"] = runtimeStatus.State
		state["managed_ready"] = false
		// Versions and an in-progress install let the UI announce a runtime
		// update and whether MagicHandy is already applying it.
		state["managed_runtime_version"] = runtimeStatus.Version
		state["managed_runtime_expected"] = runtimeStatus.ExpectedVersion
		state["managed_runtime_updating"] = managedRuntimeBuildInProgress(runtimeSnapshot.Build)
		managedRuntimeInstalled = runtimeStatus.Installed
	}
	if s.models != nil {
		selectedID := ""
		if managed && managedRuntimeInstalled {
			selectedID = settings.LLM.Model
		}
		if summary, err := s.models.Summary(ctx, selectedID); err == nil {
			state["model_manager_available"] = true
			state["managed_model_count"] = summary.ModelCount
			state["active_import_count"] = summary.ActiveImportCount
			if managed && managedRuntimeInstalled {
				state["managed_ready"] = summary.SelectedReady
			}
		}
	}
	return state
}

func (s *Server) handleLLMStatus(w http.ResponseWriter, r *http.Request) {
	settings, ok := s.modelControlSettings(w, r)
	if ok {
		s.writeLLMStatus(w, r, settings)
	}
}

func (s *Server) modelControlSettings(w http.ResponseWriter, r *http.Request) (config.LLMSettings, bool) {
	saved, _ := s.store.Snapshot()
	switch r.URL.Query().Get("role") {
	case "":
		return saved.LLM.ConversationSettings(), true
	case "local":
		return saved.LLM.LocalSettings(), true
	default:
		writeError(w, http.StatusBadRequest, errors.New("unknown model control role"))
		return config.LLMSettings{}, false
	}
}

func (s *Server) writeLLMStatus(w http.ResponseWriter, r *http.Request, settings config.LLMSettings) {
	provider, err := s.resolveLLMProvider(r.Context(), settings, false)
	if err != nil {
		writeJSON(w, http.StatusOK, s.clientProviderStatus(r, llm.ProviderStatus{
			Provider: settings.Provider, BaseURL: selectedLLMBaseURL(settings), Model: settings.Model,
			Managed: managedLLMSelected(settings),
			Message: err.Error(),
		}))
		return
	}
	writeJSON(w, http.StatusOK, s.clientProviderStatus(r, provider.Status(r.Context())))
}

func (s *Server) handleLLMLoad(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	settings, ok := s.modelControlSettings(w, r)
	if !ok {
		return
	}
	if settings.IsHosted() {
		s.writeLLMStatus(w, r, settings)
		return
	}
	ctx, _, release, err := s.llmRequests.acquire(r.Context(), llmRequestInteractive)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	defer release()
	r = r.WithContext(ctx)
	current, ok := s.modelControlSettings(w, r)
	if !ok {
		return
	}
	if llmRuntimeSettingsChanged(settings, current) {
		writeError(w, http.StatusConflict, errLLMSettingsChanged)
		return
	}
	provider, err := s.newLLMProvider(r.Context(), current)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	loadable, ok := provider.(llm.LoadableProvider)
	if !ok {
		writeJSON(w, http.StatusOK, provider.Status(r.Context()))
		return
	}
	writeJSON(w, http.StatusOK, loadable.Load(r.Context()))
}

func (s *Server) handleLLMUnload(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	settings, ok := s.modelControlSettings(w, r)
	if !ok {
		return
	}
	if !managedLLMSelected(settings) {
		s.writeLLMStatus(w, r, settings)
		return
	}
	finish := s.llmRequests.beginChange()
	defer finish()
	s.stopLLMAutoload()
	if err := s.llmRequests.waitIdle(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	s.llm.mu.Lock()
	provider := s.llm.cached
	if s.llm.provider != nil {
		provider = s.llm.provider
	}
	s.llm.mu.Unlock()
	if loadable, ok := provider.(llm.LoadableProvider); ok {
		status := s.clientProviderStatus(r, loadable.Unload(r.Context()))
		if status.Loaded || status.Loading {
			writeError(w, http.StatusServiceUnavailable, errors.New(status.Message))
			return
		}
		writeJSON(w, http.StatusOK, status)
		return
	}
	s.writeLLMStatus(w, r, settings)
}

func (s *Server) closeLLM() error {
	s.llm.mu.Lock()
	defer s.llm.mu.Unlock()
	s.llm.generation++
	provider := s.llm.cached
	if err := closeLLMProvider(provider); err != nil {
		return err
	}
	s.llm.cached = nil
	s.llm.cacheKey = ""
	return nil
}

func closeLLMProvider(provider llm.Provider) error {
	if closer, ok := provider.(interface{ Close() error }); ok {
		return closer.Close()
	}
	return nil
}

func llmCacheKey(settings config.LLMSettings, managedKey string) string {
	settings = settings.ConversationSettings()
	if settings.IsHosted() {
		return hostedProviderKey(settings)
	}
	parts := []string{
		settings.Provider,
		settings.Model,
		fmt.Sprint(settings.RequestTimeoutMillis),
		settings.ModelCapabilityLevel(),
	}
	if settings.ModelCapabilityLevel() != config.ModelCapabilitySimple {
		parts = append(parts, fmt.Sprint(settings.LocalContextSize()))
	}
	switch settings.Provider {
	case config.LLMProviderLlamaCPP:
		parts = append(parts, settings.LlamaCPPMode, selectedLLMBaseURL(settings))
		if settings.LlamaCPPMode == config.LlamaCPPModeManaged {
			parts = append(parts, fmt.Sprint(settings.LlamaCPPContextSize), managedKey)
		}
	case config.LLMProviderOllama:
		parts = append(parts, settings.OllamaBaseURL)
	default:
		parts = append(parts, settings.LlamaCPPMode, settings.LlamaCPPBaseURL, settings.OllamaBaseURL, managedKey)
	}
	return strings.Join(parts, "\x00")
}

func llmRuntimeSettingsChanged(previous, next config.LLMSettings) bool {
	return llmCacheKey(previous, "") != llmCacheKey(next, "")
}

type managedProviderPaths struct{ runner, model, template, key, backend, sha256 string }

func (s *Server) managedProviderPaths(ctx context.Context, settings config.LLMSettings) (managedProviderPaths, error) {
	var paths managedProviderPaths
	if settings.Provider == config.LLMProviderLlamaCPP && settings.LlamaCPPMode == config.LlamaCPPModeManaged {
		runtimeSnapshot := s.managedLLM.Snapshot()
		if managedRuntimeBuildInProgress(runtimeSnapshot.Build) {
			return managedProviderPaths{}, errors.New("managed llama.cpp installation is in progress")
		}
		runtimeStatus := runtimeSnapshot.Runtime
		if !runtimeStatus.Installed {
			return managedProviderPaths{}, fmt.Errorf("managed llama.cpp unavailable: %s", runtimeStatus.Message)
		}
		model, err := s.models.Model(ctx, settings.Model)
		if err != nil {
			return managedProviderPaths{}, fmt.Errorf("selected managed llama.cpp model %q is unavailable: %w", settings.Model, err)
		}
		if model.State != "ready" {
			return managedProviderPaths{}, fmt.Errorf("selected managed llama.cpp model %q is %s: %s", settings.Model, model.State, model.Message)
		}
		if model.TemplateFix != "" {
			// A known or user-chosen template fix replaces the model's own chat
			// template; the fix is part of the cache key so toggling it restarts
			// the runner.
			paths.template, err = s.models.TemplateFixFile(model.TemplateFix)
			if err != nil {
				return managedProviderPaths{}, fmt.Errorf("prepare the chat template fix for %q: %w", settings.Model, err)
			}
		}
		paths.runner = runtimeStatus.RunnerPath
		paths.model = model.ModelPath
		paths.sha256 = model.SHA256
		// Older, still installed servers may predate the pinned draft flags.
		if runtimeStatus.Current {
			paths.backend = runtimeStatus.Backend
		}
		paths.key = strings.Join([]string{runtimeStatus.Commit, runtimeStatus.Backend, paths.runner, model.ID, model.UpdatedAt, paths.model, model.TemplateFix}, "\x00")
	}

	return paths, nil
}

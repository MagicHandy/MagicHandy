// Package parakeetworker implements the ADR 0003 worker protocol for ASR by
// proxying to an OpenAI-compatible transcription server. Managed mode runs
// parakeet.cpp; external mode remains compatible with other servers exposing
// POST /v1/audio/transcriptions. Pure Go, no Python, no CGo: the model runtime
// stays in the external server, exactly like the llama.cpp LLM runner.
package parakeetworker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/voice/protocol"
	"github.com/mapledaemon/MagicHandy/internal/voice/workerhost"
)

const (
	providerName       = "parakeet-openai-asr"
	speechProviderName = "speech-local-asr"
	providerVersion    = "1.1.0"

	requestTimeout       = 60 * time.Second
	parakeetLoadTimeout  = 30 * time.Second
	speechLoadTimeout    = 90 * time.Second
	managedProbeInterval = 100 * time.Millisecond
	queueCapacity        = 8
	maxAudioBytes        = 32 << 20 // refuse absurd uploads before they hit the server
	maxTranscriptBytes   = 1 << 20
)

var errASRModelLimit = errors.New("ASR server stopped at model output limit")

type asrInvalidRequestError struct {
	message string
}

func (e *asrInvalidRequestError) Error() string { return e.message }

// Options configure one worker session. Exactly one server mode is used:
// external (BaseURL points at an existing OpenAI-compatible server) or managed
// (ServerPath + ServerModel starts the bundled parakeet.cpp server on loopback).
type Options struct {
	// BaseURL of an externally managed OpenAI-compatible server.
	BaseURL string
	// Model is the server-side model name; empty omits the form field. Most
	// local servers have one model loaded, including parakeet.cpp.
	Model      string
	HTTPClient *http.Client

	// ServerEngine selects the managed server CLI dialect: "parakeet" (default)
	// or "speech" (nyosegawa/speech.cpp).
	ServerEngine string
	// ServerPath is the managed ASR runner executable.
	ServerPath string
	// ServerModel is the local GGUF model file loaded by a managed server.
	// Downloads stay an explicit installer action; a worker never fetches an alias.
	ServerModel string
	// ServerVADModel is an optional Silero VAD GGUF for speech.cpp server-side
	// speech detection (eliminates silence/motor hallucinations).
	ServerVADModel string
	// ServerDevice selects the speech.cpp compute device ("auto", "gpu", "cpu").
	ServerDevice string
	// ServerPort is the managed server's loopback port. Zero uses
	// DefaultServerPort.
	ServerPort int
	// ServerThreads is optional. Zero preserves the runner default.
	ServerThreads int
	// Language is an optional ISO language hint sent as a multipart form field
	// (e.g. "en", "es", "pt", "ja", "zh"). Empty or "auto" omits the field.
	Language string
}

// Run speaks the worker protocol over reader/writer until EOF or shutdown.
func Run(reader io.Reader, writer io.Writer, options Options) error {
	options.BaseURL = strings.TrimRight(strings.TrimSpace(options.BaseURL), "/")
	if options.HTTPClient == nil {
		options.HTTPClient = &http.Client{Timeout: requestTimeout}
	}
	setupErr := validateOptions(options)

	var runner *managedServer
	if usesManagedServer(options) {
		runner = newManagedServer(managedServerConfig{
			engine:   options.ServerEngine,
			path:     options.ServerPath,
			model:    options.ServerModel,
			vadModel: options.ServerVADModel,
			device:   options.ServerDevice,
			port:     options.ServerPort,
			threads:  options.ServerThreads,
		})
		options.BaseURL = runner.BaseURL()
	}

	s := &session{
		options: options,
		writer:  writer,
		queue:   make(chan protocol.Request, queueCapacity),

		runner:   runner,
		setupErr: setupErr,
	}

	workDone := make(chan struct{})
	go func() {
		defer close(workDone)
		s.workLoop()
	}()

	readErr := s.readLoop(reader)
	s.shutdown()
	close(s.queue)
	<-workDone
	return readErr
}

type session struct {
	options Options

	writeMu sync.Mutex
	writer  io.Writer

	mu             sync.Mutex
	loaded         bool
	pending        int
	managedFailure string
	jobs           workerhost.Jobs

	queue chan protocol.Request

	runner   *managedServer
	setupErr error
}

func (s *session) readLoop(reader io.Reader) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 64<<20)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var request protocol.Request
		if err := json.Unmarshal(line, &request); err != nil {
			s.sendError("", protocol.ErrorCodeInvalidRequest, "request is not valid JSON", false)
			continue
		}

		switch request.Type {
		case protocol.RequestHello:
			s.handleHello(request)
		case protocol.RequestHealth:
			s.handleHealth(request)
		case protocol.RequestLoad:
			s.handleLoad(request)
		case protocol.RequestUnload:
			s.handleUnload(request)
		case protocol.RequestCancel:
			s.markCanceled(request.TargetID)
		case protocol.RequestShutdown:
			s.send(protocol.Response{Type: protocol.ResponseDone, RequestID: request.ID})
			return nil
		case protocol.RequestTranscribe:
			s.enqueue(request)
		default:
			message := fmt.Sprintf("parakeet worker cannot handle %q requests", request.Type)
			s.sendError(request.ID, protocol.ErrorCodeInvalidRequest, message, false)
		}
	}
	return scanner.Err()
}

func (s *session) handleHello(request protocol.Request) {
	if request.ProtocolVersion != protocol.Version {
		message := fmt.Sprintf("protocol version %d is not supported; this worker speaks %d",
			request.ProtocolVersion, protocol.Version)
		s.sendError(request.ID, protocol.ErrorCodeProtocolMismatch, message, false)
		return
	}
	s.send(protocol.Response{
		Type:            protocol.ResponseHello,
		RequestID:       request.ID,
		ProtocolVersion: protocol.Version,
		Provider:        s.providerIdentity(),
		ProviderVersion: providerVersion,
		Role:            protocol.RoleASR,
		Capabilities:    []string{"cancel", "load", "unload"},
	})
}

func (s *session) providerIdentity() string {
	if s.runner != nil && s.runner.engine == ServerEngineSpeech {
		return speechProviderName
	}
	return providerName
}

func (s *session) serverLoadTimeout() time.Duration {
	if s.runner != nil && s.runner.engine == ServerEngineSpeech {
		return speechLoadTimeout
	}
	return parakeetLoadTimeout
}

// handleLoad checks the transcription server is reachable so "server not
// running" is an immediate, clear state instead of a failed first dictation.
func (s *session) handleHealth(request protocol.Request) {
	s.mu.Lock()
	loaded := s.loaded
	s.mu.Unlock()
	if s.runner != nil && loaded && !s.runner.Running() {
		s.setLoaded(false)
		s.mu.Lock()
		s.managedFailure = s.runner.failureMessage(errors.New("managed ASR server exited unexpectedly")).Error()
		s.mu.Unlock()
	}
	s.mu.Lock()
	failure := s.managedFailure
	s.mu.Unlock()
	if failure != "" {
		s.sendError(request.ID, protocol.ErrorCodeInternal, failure, true)
		return
	}
	s.send(s.healthResponse(request.ID))
}

func (s *session) handleLoad(request protocol.Request) {
	if s.setupErr != nil {
		s.sendError(request.ID, protocol.ErrorCodeMissingDependency,
			s.setupErr.Error(), false)
		return
	}

	if s.runner != nil {
		if err := s.runner.Start(); err != nil {
			s.sendError(request.ID, protocol.ErrorCodeMissingDependency, err.Error(), true)
			return
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.serverLoadTimeout())
	defer cancel()
	if err := s.waitForServer(ctx); err != nil {
		if s.runner != nil {
			_ = s.runner.Stop()
		}
		s.sendError(request.ID, protocol.ErrorCodeMissingDependency, err.Error(), true)
		return
	}

	s.setLoaded(true)
	s.send(s.healthResponse(request.ID))
}

func (s *session) handleUnload(request protocol.Request) {
	s.setLoaded(false)
	s.mu.Lock()
	s.managedFailure = ""
	s.mu.Unlock()
	s.cancelAll()
	if s.runner != nil {
		if err := s.runner.Stop(); err != nil {
			s.sendError(request.ID, protocol.ErrorCodeInternal,
				"stop managed ASR server: "+err.Error(), true)
			return
		}
	}
	s.send(s.healthResponse(request.ID))
}

// waitForServer waits only for a server this worker owns. External servers are
// checked once so Load stays an immediate configuration/readiness signal.
func (s *session) waitForServer(ctx context.Context) error {
	if s.runner == nil {
		return s.checkServer(ctx)
	}

	var lastErr error
	for {
		probeCtx, cancel := context.WithTimeout(ctx, time.Second)
		err := s.checkServer(probeCtx)
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		if !s.runner.Running() {
			return s.runner.failureMessage(err)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("managed ASR server did not become ready: %w", lastErr)
		case <-time.After(managedProbeInterval):
		}
	}
}

// checkServer accepts the two small readiness surfaces used by the supported
// runners. parakeet.cpp exposes /health; many other OpenAI-compatible servers
// expose /v1/models instead. A transcription request is deliberately never
// used as a health probe because it could create a false chat input.
func (s *session) checkServer(ctx context.Context) error {
	healthStatus, err := s.endpointStatus(ctx, "/health")
	if err != nil {
		return fmt.Errorf("ASR server is unreachable at %s: %w", s.options.BaseURL, err)
	}
	if isSuccessStatus(healthStatus) {
		return nil
	}
	if healthStatus != http.StatusNotFound && healthStatus != http.StatusMethodNotAllowed {
		return fmt.Errorf("ASR server health check failed with status %d", healthStatus)
	}

	modelsStatus, err := s.endpointStatus(ctx, "/v1/models")
	if err != nil {
		return fmt.Errorf("ASR server is unreachable at %s: %w", s.options.BaseURL, err)
	}
	if isSuccessStatus(modelsStatus) {
		return nil
	}
	return fmt.Errorf("ASR server at %s does not expose a ready /health or /v1/models endpoint (statuses %d and %d)",
		s.options.BaseURL, healthStatus, modelsStatus)
}

func (s *session) endpointStatus(ctx context.Context, endpoint string) (int, error) {
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, s.options.BaseURL+endpoint, nil)
	if err != nil {
		return 0, fmt.Errorf("build readiness request: %w", err)
	}
	response, err := s.options.HTTPClient.Do(httpRequest)
	if err != nil {
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	return response.StatusCode, nil
}

func isSuccessStatus(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

func (s *session) enqueue(request protocol.Request) {
	if !s.jobs.Track(request.ID) {
		s.sendError(request.ID, protocol.ErrorCodeInvalidRequest, "worker queue is full or the request ID is already queued", true)
		return
	}
	s.mu.Lock()
	s.pending++
	s.mu.Unlock()
	select {
	case s.queue <- request:
	default:
		s.jobs.Finish(request.ID)
		s.mu.Lock()
		s.pending--
		s.mu.Unlock()
		s.sendError(request.ID, protocol.ErrorCodeInternal, "parakeet worker queue is full", true)
	}
}

func (s *session) workLoop() {
	for request := range s.queue {
		s.mu.Lock()
		s.pending--
		canceled := s.canceledLocked(request.ID)
		loaded := s.loaded
		ctx := s.jobs.Context(request.ID)
		s.mu.Unlock()

		switch {
		case canceled:
			s.send(protocol.Response{Type: protocol.ResponseCanceled, RequestID: request.ID})
		case !loaded:
			s.sendError(request.ID, protocol.ErrorCodeModelNotLoaded,
				"the ASR server has not been checked; send load first", true)
		default:
			s.transcribe(ctx, request)
		}

		s.jobs.Finish(request.ID)
	}
}

func (s *session) transcribe(ctx context.Context, request protocol.Request) {
	audio, size, err := openAudio(request)
	if err != nil {
		s.sendError(request.ID, protocol.ErrorCodeInvalidRequest, err.Error(), false)
		return
	}
	defer func() { _ = audio.Close() }()
	if size == 0 {
		// ADR 0003: no audio is a rejection, never an empty transcript.
		s.send(protocol.Response{
			Type:      protocol.ResponseTranscript,
			RequestID: request.ID,
			Rejected:  protocol.RejectedNoSpeech,
		})
		return
	}

	text, err := s.callServer(ctx, audio, size, request.AudioFormat)
	if err != nil {
		if ctx.Err() != nil || s.isCanceled(request.ID) {
			s.send(protocol.Response{Type: protocol.ResponseCanceled, RequestID: request.ID})
			return
		}
		if errors.Is(err, errASRModelLimit) {
			s.send(protocol.Response{
				Type:      protocol.ResponseTranscript,
				RequestID: request.ID,
				Rejected:  protocol.RejectedLowConfidence,
			})
			return
		}
		var invalidErr *asrInvalidRequestError
		if errors.As(err, &invalidErr) {
			s.sendError(request.ID, protocol.ErrorCodeInvalidRequest, invalidErr.Error(), false)
			return
		}
		s.sendError(request.ID, protocol.ErrorCodeInternal, err.Error(), true)
		return
	}
	if s.isCanceled(request.ID) {
		s.send(protocol.Response{Type: protocol.ResponseCanceled, RequestID: request.ID})
		return
	}

	text = strings.TrimSpace(text)
	if text == "" {
		// Silence or no speech: reject rather than injecting an empty
		// transcript into chat (the exact old-app failure ADR 0003 bans).
		s.send(protocol.Response{
			Type:      protocol.ResponseTranscript,
			RequestID: request.ID,
			Rejected:  protocol.RejectedNoSpeech,
		})
		return
	}
	s.send(protocol.Response{
		Type:      protocol.ResponseTranscript,
		RequestID: request.ID,
		Candidates: []protocol.TranscriptCandidate{
			// OpenAI-compatible servers return one hypothesis without a
			// confidence; report 1.0 and let rejection handle silence.
			{Text: text, Confidence: 1.0},
		},
	})
}

// callServer streams the staged file between small multipart headers. It never
// duplicates the capture in a second in-memory multipart buffer.
func (s *session) callServer(ctx context.Context, audio io.Reader, size int64, format string) (string, error) {
	fields := multipartFields{model: s.options.Model}
	if lang := strings.ToLower(strings.TrimSpace(s.options.Language)); lang != "" && lang != "auto" {
		fields.language = lang
	}
	if s.runner != nil && s.runner.engine == ServerEngineSpeech && s.runner.vadModel != "" {
		fields.chunkingStrategy = "auto"
	}
	body, contentType, contentLength, err := multipartAudioWithFields(audio, size, format, fields)
	if err != nil {
		return "", err
	}
	url := s.options.BaseURL + "/v1/audio/transcriptions"
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return "", fmt.Errorf("build transcription request: %w", err)
	}
	httpRequest.ContentLength = contentLength
	httpRequest.Header.Set("Content-Type", contentType)

	response, err := s.options.HTTPClient.Do(httpRequest)
	if err != nil {
		return "", fmt.Errorf("ASR server request failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		msg := extractASRErrorMessage(response.StatusCode, detail)
		if response.StatusCode == http.StatusBadRequest ||
			response.StatusCode == http.StatusRequestEntityTooLarge ||
			response.StatusCode == http.StatusUnprocessableEntity {
			return "", &asrInvalidRequestError{message: msg}
		}
		return "", errors.New(msg)
	}
	if s.runner != nil && s.runner.engine == ServerEngineSpeech {
		if strings.EqualFold(strings.TrimSpace(response.Header.Get("X-Speech-Stop")), "model_limit") {
			return "", errASRModelLimit
		}
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxTranscriptBytes+1))
	if err != nil {
		return "", fmt.Errorf("read transcription response: %w", err)
	}
	if len(data) > maxTranscriptBytes {
		return "", fmt.Errorf("transcription response exceeds %d MiB", maxTranscriptBytes>>20)
	}
	var payload struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", fmt.Errorf("decode transcription response: %w", err)
	}
	return payload.Text, nil
}

func extractASRErrorMessage(statusCode int, body []byte) string {
	var structured struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &structured); err == nil {
		if msg := strings.TrimSpace(structured.Error.Message); msg != "" {
			return fmt.Sprintf("ASR server returned status %d: %s", statusCode, msg)
		}
		if msg := strings.TrimSpace(structured.Message); msg != "" {
			return fmt.Sprintf("ASR server returned status %d: %s", statusCode, msg)
		}
	}
	cleaned := strings.TrimSpace(string(body))
	if len(cleaned) > 200 {
		cleaned = cleaned[:200] + "..."
	}
	return fmt.Sprintf("ASR server returned status %d: %s", statusCode, cleaned)
}

func (s *session) markCanceled(id string) { s.jobs.Cancel(id) }

func (s *session) cancelAll() { s.jobs.CancelAll() }

func (s *session) shutdown() {
	s.setLoaded(false)
	s.cancelAll()
	if s.runner != nil {
		_ = s.runner.Stop()
	}
}

func (s *session) isCanceled(id string) bool { return s.jobs.Canceled(id) }

func (s *session) canceledLocked(id string) bool { return s.jobs.Canceled(id) }

func (s *session) setLoaded(loaded bool) {
	s.mu.Lock()
	s.loaded = loaded
	if loaded {
		s.managedFailure = ""
	}
	s.mu.Unlock()
}

func (s *session) healthResponse(requestID string) protocol.Response {
	s.mu.Lock()
	loaded := s.loaded
	depth := s.pending
	s.mu.Unlock()

	state := protocol.ModelStateUnloaded
	if loaded {
		state = protocol.ModelStateReady
	}
	return protocol.Response{
		Type:       protocol.ResponseHealth,
		RequestID:  requestID,
		ModelState: state,
		QueueDepth: depth,
	}
}

func (s *session) sendError(requestID string, code string, message string, retryable bool) {
	s.send(protocol.Response{
		Type:      protocol.ResponseError,
		RequestID: requestID,
		Error: &protocol.WorkerError{
			Code:      code,
			Message:   message,
			Retryable: retryable,
		},
	})
}

func (s *session) send(response protocol.Response) {
	data, err := json.Marshal(response)
	if err != nil {
		return
	}
	data = append(data, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = s.writer.Write(data)
}

func usesManagedServer(options Options) bool {
	return strings.TrimSpace(options.ServerPath) != "" || strings.TrimSpace(options.ServerModel) != ""
}

func validateOptions(options Options) error {
	managed := usesManagedServer(options)
	if managed && strings.TrimSpace(options.BaseURL) != "" {
		return fmt.Errorf("choose either -base-url or -server-path with -server-model, not both")
	}
	if managed {
		return validateManagedServerOptions(options)
	}
	return validateExternalServerOptions(options)
}

func validateManagedServerOptions(options Options) error {
	engine := strings.ToLower(strings.TrimSpace(options.ServerEngine))
	if engine != "" && engine != ServerEngineParakeet && engine != ServerEngineSpeech {
		return fmt.Errorf("unknown -server-engine %q; expected %q or %q", engine, ServerEngineParakeet, ServerEngineSpeech)
	}
	device := strings.ToLower(strings.TrimSpace(options.ServerDevice))
	if device != "" && device != "auto" && device != "gpu" && device != "cpu" {
		return fmt.Errorf("unknown -server-device %q; expected auto, gpu, or cpu", device)
	}
	if strings.TrimSpace(options.ServerPath) == "" {
		return fmt.Errorf("managed ASR requires -server-path for the ASR runner")
	}
	if strings.TrimSpace(options.ServerModel) == "" {
		return fmt.Errorf("managed ASR requires -server-model pointing at a local GGUF file")
	}
	if options.ServerThreads < 0 || options.ServerThreads > 256 {
		return fmt.Errorf("-server-threads must be between 0 and 256")
	}
	if options.ServerPort < 0 || options.ServerPort > 65535 {
		return fmt.Errorf("-server-port must be between 1 and 65535")
	}
	return nil
}

func validateExternalServerOptions(options Options) error {
	if strings.TrimSpace(options.BaseURL) == "" {
		return fmt.Errorf("no ASR server configured; pass -base-url or -server-path with -server-model")
	}
	parsed, err := url.Parse(options.BaseURL)
	if err != nil || parsed.Host == "" || !parsed.IsAbs() {
		return fmt.Errorf("ASR base URL must be an absolute HTTP URL with a host")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("ASR base URL scheme must be http or https")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return fmt.Errorf("ASR base URL must not contain credentials, a query, or a fragment")
	}
	return nil
}

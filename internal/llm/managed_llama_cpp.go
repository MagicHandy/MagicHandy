package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// Fresh installs can load a multi-gigabyte GGUF from cold storage while
	// antivirus and optional-component setup are still active. Keep this below
	// the default generation timeout while allowing substantially more than the
	// old 30-second budget.
	managedLlamaLoadTimeout   = 90 * time.Second
	managedLlamaUnloadTimeout = 10 * time.Second
	// The app admits one interactive stream and cancels Autopilot work before
	// yielding to it. A brief cancellation overlap does not need another
	// permanently allocated server slot.
	managedLlamaParallelSlots = 1
	// Managed inference must yield to the app shell, its safety controls, and
	// visible backend-owned clocks. The pinned llama-server accepts -1 as low
	// process/thread priority; model latency is preferable to starving the UI
	// during frequent autonomous prompt prefill.
	managedLlamaPriority = -1
	// managedLlamaLogVerbosity is the lowest level at which the pinned
	// llama-server logs where the model's layers were placed.
	managedLlamaLogVerbosity = 4
)

// ManagedLlamaCPPOptions configures a managed llama-server process.
type ManagedLlamaCPPOptions struct {
	HTTPProviderOptions
	RunnerPath string
	// Backend selects tuning for the pinned runtime. Leave it unset on legacy runners.
	Backend     string
	ModelSHA256 string
	ModelPath   string
	ContextSize int
	// ChatTemplateFile replaces the model's embedded chat template when a
	// known template fix applies; empty keeps the embedded template.
	ChatTemplateFile string
}

// ManagedLlamaCPPProvider starts and owns one configured llama-server process.
type ManagedLlamaCPPProvider struct {
	preferredBaseURL string
	httpOptions      HTTPProviderOptions
	baseURL          string
	model            string
	runnerPath       string
	modelPath        string
	contextSize      int
	chatTemplateFile string
	client           *LlamaCPPProvider
	loadReport       *loadReportWatcher
	catalogModel     CatalogModel
	freeVRAM         func(context.Context) int

	mu         sync.Mutex
	process    *exec.Cmd
	done       chan error
	stderr     *tailBuffer
	unloads    uint64
	microbatch int
	ready      bool
	stopping   bool
	closed     bool
	lifetime   managedLlamaProcessLifetime
}

// NewManagedLlamaCPPProvider creates a managed llama.cpp provider.
func NewManagedLlamaCPPProvider(options ManagedLlamaCPPOptions) (*ManagedLlamaCPPProvider, error) {
	if options.ContextSize <= 0 {
		return nil, errors.New("managed llama.cpp context size must be positive")
	}
	options.HTTPProviderOptions.ContextSize = options.ContextSize
	httpOptions, err := normalizeHTTPOptions(options.HTTPProviderOptions)
	if err != nil {
		return nil, err
	}
	if _, _, err = llamaHostPort(httpOptions.BaseURL); err != nil {
		return nil, err
	}
	client, err := NewLlamaCPPProvider(httpOptions)
	if err != nil {
		return nil, err
	}
	var catalog CatalogModel
	for _, model := range curatedCatalog {
		if strings.EqualFold(model.SHA256, options.ModelSHA256) {
			catalog = model
			break
		}
	}
	var freeVRAM func(context.Context) int
	if options.Backend == "cuda" && catalog.VRAMMiB > 0 && options.ContextSize <= 32768 {
		freeVRAM = freeNVIDIAMemoryMiB
	}
	return &ManagedLlamaCPPProvider{
		catalogModel:     catalog,
		freeVRAM:         freeVRAM,
		preferredBaseURL: httpOptions.BaseURL,
		httpOptions:      httpOptions,
		baseURL:          httpOptions.BaseURL,
		model:            httpOptions.Model,
		runnerPath:       strings.TrimSpace(options.RunnerPath),
		modelPath:        strings.TrimSpace(options.ModelPath),
		contextSize:      options.ContextSize,
		chatTemplateFile: strings.TrimSpace(options.ChatTemplateFile),
		client:           client,
		loadReport:       &loadReportWatcher{},
		stderr:           newTailBuffer(4096),
	}, nil
}

// StreamChat loads the configured runner if needed and streams chat text.
func (p *ManagedLlamaCPPProvider) StreamChat(ctx context.Context, request ChatRequest, onDelta func(string) error) (string, error) {
	// Load performs health and model-list probes. Reuse that successful state on
	// warm calls; the chat request itself will still report a crashed server.
	if !p.readyToServe() {
		started := time.Now()
		status := p.Load(ctx)
		if request.OnProgress != nil {
			request.OnProgress(ProviderProgress{LoadMillis: time.Since(started).Milliseconds()})
		}
		if !status.Available {
			return "", errors.New(status.Message)
		}
	}
	raw, err := p.clientSnapshot().StreamChat(ctx, request, onDelta)
	if err != nil && !errors.Is(err, ErrOutputTruncated) && ctx.Err() == nil {
		p.setReady(false)
	}
	return raw, err
}

// Status returns managed runner state without starting a process.
func (p *ManagedLlamaCPPProvider) Status(ctx context.Context) ProviderStatus {
	status := p.baseStatus()
	if message := p.setupMessage(); message != "" {
		status.Message = message
		return status
	}
	if !p.running() {
		status.Loaded = false
		status.Message = "llama.cpp runner is not loaded"
		return status
	}
	providerStatus := p.clientSnapshot().Status(ctx)
	providerStatus.Managed = true
	providerStatus.Loaded = p.running()
	providerStatus = normalizeManagedLlamaLoadingStatus(providerStatus)
	if !providerStatus.Loaded {
		providerStatus.Available = false
		providerStatus.ModelAvailable = false
		providerStatus.Message = p.stderrMessage("llama.cpp runner exited")
		return providerStatus
	}
	if !providerStatus.Available && providerStatus.Message == "" {
		providerStatus.Message = p.stderrMessage("llama.cpp runner is not ready")
	}
	return providerStatus
}

// Load starts the configured llama-server process and waits for readiness.
func (p *ManagedLlamaCPPProvider) Load(ctx context.Context) ProviderStatus {
	status := p.baseStatus()
	if err := ctx.Err(); err != nil {
		status.Message = err.Error()
		return status
	}
	if message := p.setupMessage(); message != "" {
		status.Message = message
		return status
	}
	if err := p.ensureStarted(ctx); err != nil {
		status.Message = err.Error()
		return status
	}

	deadline := time.Now().Add(managedLlamaLoadTimeout)
	for {
		client := p.clientSnapshot()
		providerStatus := client.Status(ctx)
		providerStatus.Managed = true
		providerStatus.Loaded = p.running()
		providerStatus = normalizeManagedLlamaLoadingStatus(providerStatus)
		if !providerStatus.Loaded {
			providerStatus.Available = false
			providerStatus.ModelAvailable = false
			if time.Now().Before(deadline) {
				restarted, err := p.retrySmallBatch(ctx, client)
				if err != nil {
					providerStatus.Message = err.Error()
					return providerStatus
				}
				if restarted {
					continue
				}
			}
			providerStatus.Message = p.stderrMessage("llama.cpp runner exited before becoming ready")
			return providerStatus
		}
		if providerStatus.Available {
			p.setReady(true)
			return providerStatus
		}
		if time.Now().After(deadline) {
			if providerStatus.Message == "" {
				providerStatus.Message = p.stderrMessage("llama.cpp runner did not become ready")
			}
			return providerStatus
		}
		if err := ctx.Err(); err != nil {
			providerStatus.Message = err.Error()
			return providerStatus
		}
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			providerStatus.Message = ctx.Err().Error()
			return providerStatus
		case <-timer.C:
		}
	}
}

// The pinned llama.cpp health contract reserves HTTP 503 for model loading.
// Preserve stricter handling for external servers, but do not let an empty or
// briefly malformed body turn a live app-owned cold load into a terminal UI
// error that stops status polling.
func normalizeManagedLlamaLoadingStatus(status ProviderStatus) ProviderStatus {
	if status.Loaded && !status.Available && status.Message == "health endpoint returned 503" {
		status.Loading = true
		status.Message = "llama.cpp is loading the model"
	}
	return status
}

// Unload stops the managed llama-server process.
func (p *ManagedLlamaCPPProvider) Unload(ctx context.Context) ProviderStatus {
	status := p.baseStatus()
	if ctx == nil {
		ctx = context.Background()
	}
	waitCtx, cancel := context.WithTimeout(ctx, managedLlamaUnloadTimeout)
	defer cancel()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.unloads++
	p.microbatch = 0
	process := p.process
	done := p.done
	p.ready = false

	if process == nil || process.Process == nil {
		p.releaseProcessLifetimeLocked()
		status.Message = "llama.cpp runner is not loaded"
		status.Loaded = false
		return status
	}
	p.stopping = true
	if err := process.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		p.stopping = false
		status.Loaded = true
		status.Message = err.Error()
		return status
	}
	if done != nil {
		select {
		case <-done:
			p.process = nil
			p.done = nil
			p.stopping = false
			p.releaseProcessLifetimeLocked()
		case <-waitCtx.Done():
			p.releaseProcessLifetimeLocked()
			// The process has not confirmed exit. Report it until the waiter reaps it.
			status.Loaded = true
			status.Message = "llama.cpp runner termination timed out: " + waitCtx.Err().Error()
			return status
		}
	} else {
		p.process = nil
		p.stopping = false
	}
	status.Loaded = false
	status.Message = "unloaded"
	return status
}

// Close permanently retires this provider. Unload alone permits later loading.
func (p *ManagedLlamaCPPProvider) Close() error {
	p.mu.Lock()
	p.closed = true
	p.ready = false
	p.mu.Unlock()
	status := p.Unload(context.Background())
	if status.Message != "" && status.Message != "unloaded" && status.Message != "llama.cpp runner is not loaded" {
		return errors.New(status.Message)
	}
	return nil
}

func (p *ManagedLlamaCPPProvider) baseStatus() ProviderStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return ProviderStatus{
		Provider: llamaCPPProviderName,
		BaseURL:  p.baseURL,
		Model:    p.model,
		Managed:  true,
		Loaded:   p.runningLocked(),
	}
}

func (p *ManagedLlamaCPPProvider) setupMessage() string {
	if p.runnerPath == "" {
		return "managed llama.cpp runtime is not installed"
	}
	if p.modelPath == "" {
		return "managed llama.cpp requires a selected managed model"
	}
	if info, err := os.Stat(p.runnerPath); err != nil || info.IsDir() {
		return fmt.Sprintf("llama-server runner is unavailable: %s", p.runnerPath)
	}
	if info, err := os.Stat(p.modelPath); err != nil || info.IsDir() {
		return fmt.Sprintf("GGUF model is unavailable: %s", p.modelPath)
	}
	return ""
}

func (p *ManagedLlamaCPPProvider) ensureStarted(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	batch := smallMicrobatch
	if p.freeVRAM != nil && !p.closed && !p.runningLocked() && p.process == nil {
		// Do not hold the lifecycle lock while starting a diagnostic process.
		// An unload during the probe retires this load attempt.
		generation := p.unloads
		p.mu.Unlock()
		free := p.freeVRAM(ctx)
		p.mu.Lock()
		if generation != p.unloads {
			return errors.New("llama.cpp load canceled by unload")
		}
		batch = managedMicrobatch(p.catalogModel.VRAMMiB, free)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.closed {
		return errors.New("managed llama.cpp provider has been closed")
	}
	if p.runningLocked() {
		return nil
	}
	if p.process != nil {
		return errors.New("llama.cpp runner is still stopping")
	}
	return p.startLocked(batch)
}

func (p *ManagedLlamaCPPProvider) startLocked(batch int) error {
	duplicates, err := FindManagedRunnerProcesses(p.runnerPath, 0)
	if err != nil {
		return fmt.Errorf("check for an existing managed llama.cpp process: %w", err)
	}
	if len(duplicates) > 0 {
		return fmt.Errorf("another MagicHandy-managed llama.cpp process is already running (PID %d); review it in the app before loading this model", duplicates[0].PID)
	}
	baseURL, err := selectManagedLlamaBaseURL(p.preferredBaseURL)
	if err != nil {
		return err
	}
	httpOptions := p.httpOptions
	httpOptions.BaseURL = baseURL
	client, err := NewLlamaCPPProvider(httpOptions)
	if err != nil {
		return err
	}
	host, port, err := llamaHostPort(baseURL)
	if err != nil {
		return err
	}
	client.compactGemma = p.catalogModel.ID == gemma12BProfile && p.chatTemplateFile == ""
	p.baseURL = baseURL
	p.client = client
	args := []string{
		"--host", host,
		"--port", strconv.Itoa(port),
		"--alias", p.model,
		"--offline",
		"--no-ui",
		"--ctx-size", strconv.Itoa(p.contextSize),
		"--ubatch-size", strconv.Itoa(batch),
		"--parallel", strconv.Itoa(managedLlamaParallelSlots),
		"--prio", strconv.Itoa(managedLlamaPriority),
		// The pinned build reports GPU layer placement ("offloaded N/M layers
		// to GPU") only at verbosity 4, which the model test needs. At this
		// level it adds load and slot bookkeeping, never prompt or reply text.
		"-lv", strconv.Itoa(managedLlamaLogVerbosity),
		"-m", p.modelPath,
	}
	if client.compactGemma && batch == largeMicrobatch {
		// One interactive slot. Keep its live KV prefix without copying
		// checkpoints or swapping idle prompts to host RAM. The target model
		// checks every n-gram draft against the same grammar and sampler.
		args = append(args, "--cache-ram", "0", "--ctx-checkpoints", "0",
			"--spec-type", "ngram-simple", "--spec-ngram-simple-size-n", "2", "--spec-ngram-simple-size-m", "7")
	}
	if p.chatTemplateFile != "" {
		args = append(args, "--chat-template-file", p.chatTemplateFile)
	}

	// #nosec G204 -- runner/model paths were validated beneath app-owned stores
	// and are passed directly to exec without shell expansion.
	command := exec.Command(p.runnerPath, args...)
	command.Dir = filepath.Dir(p.runnerPath)
	configureManagedLlamaProcess(command)
	p.stderr.Reset()
	p.loadReport.Reset()
	output := io.MultiWriter(p.stderr, p.loadReport)
	command.Stderr = output
	command.Stdout = output
	if err := command.Start(); err != nil {
		return fmt.Errorf("start llama.cpp runner: %w", err)
	}
	lifetime, err := attachManagedLlamaProcess(command)
	if err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		return fmt.Errorf("contain llama.cpp runner process: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- command.Wait()
	}()

	p.microbatch = batch
	p.process = command
	p.done = done
	p.ready = false
	p.stopping = false
	p.lifetime = lifetime
	return nil
}

// ProcessID reports the process currently owned by this provider, if any.
func (p *ManagedLlamaCPPProvider) ProcessID() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.runningLocked() || p.process == nil || p.process.Process == nil {
		return 0
	}
	return p.process.Process.Pid
}

func (p *ManagedLlamaCPPProvider) readyToServe() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.closed && p.runningLocked() && p.ready
}

func (p *ManagedLlamaCPPProvider) clientSnapshot() *LlamaCPPProvider {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.client
}

func (p *ManagedLlamaCPPProvider) setReady(ready bool) {
	p.mu.Lock()
	p.ready = ready && !p.closed
	p.mu.Unlock()
}

func (p *ManagedLlamaCPPProvider) running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.runningLocked()
}

func (p *ManagedLlamaCPPProvider) runningLocked() bool {
	if p.process == nil {
		return false
	}
	select {
	case err := <-p.done:
		p.process = nil
		p.done = nil
		p.ready = false
		p.releaseProcessLifetimeLocked()
		if err != nil && !p.stopping {
			p.stderr.WriteString(err.Error())
		}
		p.stopping = false
		return false
	default:
		return !p.stopping
	}
}

func (p *ManagedLlamaCPPProvider) releaseProcessLifetimeLocked() {
	if p.lifetime == nil {
		return
	}
	if err := p.lifetime.Close(); err != nil {
		p.stderr.WriteString("release managed process containment: " + err.Error())
	}
	p.lifetime = nil
}

func (p *ManagedLlamaCPPProvider) stderrMessage(fallback string) string {
	if stderr := p.stderr.String(); stderr != "" {
		return fallback + ": " + stderr
	}
	return fallback
}

func llamaHostPort(baseURL string) (string, int, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", 0, fmt.Errorf("parse llama.cpp base URL: %w", err)
	}
	host := parsed.Hostname()
	portText := parsed.Port()
	if host == "" {
		return "", 0, fmt.Errorf("llama.cpp base URL %q must include a host", baseURL)
	}
	if parsed.Scheme != "http" {
		return "", 0, errors.New("managed llama.cpp requires an http base URL")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", 0, errors.New("managed llama.cpp base URL must not include a path")
	}
	ip := net.ParseIP(host)
	if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) && (ip == nil || !ip.IsUnspecified()) {
		return "", 0, errors.New("managed llama.cpp must bind to a loopback address")
	}
	if portText == "" {
		switch parsed.Scheme {
		case "http":
			portText = "80"
		case "https":
			portText = "443"
		default:
			return "", 0, fmt.Errorf("llama.cpp base URL %q must include a port", baseURL)
		}
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("llama.cpp base URL %q has invalid port", baseURL)
	}
	if strings.EqualFold(host, "localhost") || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return host, port, nil
}

// selectManagedLlamaBaseURL keeps the configured port when it is available and
// otherwise selects a free loopback port. Managed mode owns its server process,
// so it must not probe or send prompts to an unrelated service on the preferred
// port.
func selectManagedLlamaBaseURL(baseURL string) (string, error) {
	host, preferredPort, err := llamaHostPort(baseURL)
	if err != nil {
		return "", err
	}

	port, err := availableManagedLlamaPort(host, preferredPort)
	if err != nil {
		return "", err
	}
	return (&url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
	}).String(), nil
}

func availableManagedLlamaPort(host string, preferredPort int) (int, error) {
	preferredAddress := net.JoinHostPort(host, strconv.Itoa(preferredPort))
	listener, preferredErr := net.Listen("tcp", preferredAddress)
	if preferredErr == nil {
		if err := listener.Close(); err != nil {
			return 0, fmt.Errorf("release managed llama.cpp endpoint %s: %w", preferredAddress, err)
		}
		return preferredPort, nil
	}

	listener, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return 0, fmt.Errorf("managed llama.cpp endpoint %s is unavailable (%v) and no free loopback port could be selected: %w", preferredAddress, preferredErr, err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		return 0, fmt.Errorf("release managed llama.cpp fallback endpoint: %w", err)
	}
	return port, nil
}

// LoadReport returns what the runner reported while loading the model.
func (p *ManagedLlamaCPPProvider) LoadReport() ManagedLoadReport {
	return p.loadReport.Report()
}

type tailBuffer struct {
	mu    sync.Mutex
	limit int
	data  []byte
}

func newTailBuffer(limit int) *tailBuffer {
	return &tailBuffer{limit: limit}
}

func (b *tailBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, data...)
	if len(b.data) > b.limit {
		start := len(b.data) - b.limit
		for start < len(b.data) && !utf8.RuneStart(b.data[start]) {
			start++
		}
		b.data = b.data[start:]
	}
	return len(data), nil
}

func (b *tailBuffer) WriteString(value string) {
	_, _ = b.Write([]byte(value))
}

func (b *tailBuffer) Reset() {
	b.mu.Lock()
	b.data = nil
	b.mu.Unlock()
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.data))
}

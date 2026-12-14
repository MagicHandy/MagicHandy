package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

const setupJobOutputLimit = 24 * 1024

const (
	setupJobQueued    = "queued"
	setupJobRunning   = "running"
	setupJobComplete  = "complete"
	setupJobFailed    = "failed"
	setupJobCancelled = "cancelled"
)

type setupVoiceModule struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Provider             string   `json:"provider"`
	Summary              string   `json:"summary"`
	License              string   `json:"license"`
	Model                string   `json:"model"`
	ModelLicense         string   `json:"model_license"`
	PythonVersion        string   `json:"python_version"`
	DiskEstimate         string   `json:"disk_estimate"`
	SupportedDevices     []string `json:"supported_devices"`
	RecommendedForNVIDIA bool     `json:"recommended_for_nvidia"`
	ReferenceRequirement string   `json:"reference_requirement"`
	SourceURL            string   `json:"source_url"`
	SourceRevision       string   `json:"source_revision"`
	Port                 int      `json:"port"`
	// ReadyAfterInstall marks a module that can speak with no further setup,
	// so the wizard may turn it on when installation finishes.
	ReadyAfterInstall bool `json:"ready_after_install"`
}

var setupVoiceModules = []setupVoiceModule{
	{
		ID: "faster-qwen3-tts", Name: "Faster Qwen3-TTS", Provider: config.VoiceTTSProviderFasterQwen,
		Summary: "Quick streaming speech and voice cloning on NVIDIA GPUs. Needs more graphics memory, plus a reference WAV and its exact transcript.",
		License: "MIT", Model: config.DefaultFasterQwenModel, ModelLicense: "Apache-2.0",
		PythonVersion: "3.11", DiskEstimate: "Several GiB for Python, CUDA PyTorch, dependencies, and model cache.",
		SupportedDevices: []string{config.TTSDeviceCUDA}, RecommendedForNVIDIA: true,
		ReferenceRequirement: "Configure the required audio sample and exact transcript here, or later in Settings > Voice.",
		SourceURL:            "https://github.com/andimarafioti/faster-qwen3-tts.git",
		SourceRevision:       "a70afc0f81f7f5f8801c3227968f1102f43f211c", Port: 8991,
	},
	{
		ID: "chatterbox", Name: "Chatterbox Turbo", Provider: config.VoiceTTSProviderChatterbox,
		Summary: "A smaller GPU budget and an included English voice. Speaks sentence by sentence on GPU, or more slowly on CPU.",
		License: "MIT", Model: "ResembleAI/chatterbox-turbo", ModelLicense: "MIT",
		PythonVersion: "3.10", DiskEstimate: "Several GiB for Python, PyTorch, dependencies, and model cache.",
		SupportedDevices:     []string{config.TTSDeviceCPU, config.TTSDeviceCUDA},
		ReadyAfterInstall:    true,
		ReferenceRequirement: "The included Emily voice works immediately; a local WAV can be selected later.",
		SourceURL:            "https://github.com/devnen/Chatterbox-TTS-Server.git",
		SourceRevision:       "915ae289340e10c6047f27f47e22eae9bf350c32", Port: 8992,
	},
}

type setupVoiceInstallRequest struct {
	Module     string              `json:"module"`
	Device     string              `json:"device"`
	AutoLaunch bool                `json:"auto_launch"`
	Reference  *setupQwenReference `json:"reference,omitempty"`
	updateFrom *config.VoiceSettings
	// enable is set by an install plan whose user asked for voice to be on
	// when installation finishes.
	enable bool
}

type setupPreferencesRequest struct {
	EdgeKeyboardPreset string              `json:"edge_keyboard_preset,omitempty"`
	UILocale           string              `json:"ui_locale"`
	ChatLocale         string              `json:"chat_locale"`
	DeviceOwner        string              `json:"device_owner"`
	HandyModel         string              `json:"handy_model"`
	ConnectionKey      *string             `json:"connection_key,omitempty"`
	LLM                *config.LLMSettings `json:"llm,omitempty"`
}

type setupCompleteRequest struct {
	AllowUnreadyLLM bool `json:"allow_unready_llm"`
}

type setupVoiceInstallResult struct {
	Module     setupVoiceModule
	Device     string
	AutoLaunch bool
	Enable     bool
	Root       string
	Reference  *setupQwenReference
	updateFrom *config.VoiceSettings
}

type setupParakeetInstallResult struct {
	ServerPath string
	ModelPath  string
	Enable     bool
	Activate   bool
}

type setupJob struct {
	RetryAvailable  bool `json:"retry_available,omitempty"`
	retryPlan       *setupInstallPlanRequest
	ID              string         `json:"id"`
	Kind            string         `json:"kind"`
	Module          string         `json:"module"`
	Device          string         `json:"device"`
	Status          string         `json:"status"`
	Phase           string         `json:"phase,omitempty"`
	UpgradeID       string         `json:"upgrade_id,omitempty"`
	Committed       bool           `json:"committed,omitempty"`
	Message         string         `json:"message"`
	Output          string         `json:"output,omitempty"`
	OutputTruncated bool           `json:"output_truncated,omitempty"`
	Steps           []setupJobStep `json:"steps,omitempty"`
	CompletedSteps  int            `json:"completed_steps,omitempty"`
	TotalSteps      int            `json:"total_steps,omitempty"`
	BytesCompleted  int64          `json:"bytes_completed,omitempty"`
	BytesTotal      int64          `json:"bytes_total,omitempty"`
	StartedAt       string         `json:"started_at"`
	UpdatedAt       string         `json:"updated_at"`
}

type setupJobStep struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Model   string `json:"model,omitempty"`
	Device  string `json:"device,omitempty"`
}

type setupJobState struct {
	setupJob
	cancel     context.CancelFunc
	command    *exec.Cmd
	committing bool
}

type setupManager struct {
	ctx                  context.Context
	cancel               context.CancelFunc
	dataDir              string
	executablePath       string
	logger               *slog.Logger
	onInstalled          func(context.Context, setupVoiceInstallResult) error
	onParakeet           func(context.Context, setupParakeetInstallResult) error
	onASR                func(context.Context, setupASRInstallResult) error
	prepareParakeet      func(context.Context) (bool, error)
	restoreParakeet      func(context.Context) error
	prepareSpeechASR     func(context.Context) (bool, error)
	prepareASRUpgrade    func(context.Context, *asrUpgradeSelection) (bool, error)
	restoreSpeechASR     func(context.Context) error
	restoreAnyASR        func(context.Context) error
	checkVulkanLoader    func() bool
	preflightParakeet    func(string) error
	downloadParakeet     func(context.Context, string) error
	downloadSpeechAsset  func(context.Context, string, parakeetDownloadAsset) error
	extractSpeechRunner  func(string, string) error
	runParakeetInstaller func(context.Context, string, setupParakeetInstallResult) error
	downloadModel        func(context.Context, string, llm.CatalogModel) error
	hardwareMu           sync.Mutex
	hardwareOnce         sync.Once
	hardwareFromHost     bool
	hardware             map[string]any

	mu                sync.Mutex
	job               *setupJobState
	closed            bool
	wg                sync.WaitGroup
	reportMu          sync.Mutex
	lastFailureReport *setupFailureReport
	reportVersion     VersionInfo
	reportSecrets     func() []string
}

func newSetupManager(
	parent context.Context,
	dataDir string,
	executablePath string,
	logger *slog.Logger,
	onInstalled func(context.Context, setupVoiceInstallResult) error,
	onParakeet func(context.Context, setupParakeetInstallResult) error,
) *setupManager {
	ctx, cancel := context.WithCancel(parent)
	manager := &setupManager{
		ctx: ctx, cancel: cancel, dataDir: dataDir, executablePath: executablePath,
		logger: logger, onInstalled: onInstalled, onParakeet: onParakeet,
		hardware: map[string]any{"platform": runtime.GOOS + "/" + runtime.GOARCH, "nvidia": false, "cuda": false},
	}
	manager.preflightParakeet = preflightParakeetInstall
	manager.downloadParakeet = manager.downloadParakeetAssets
	manager.runParakeetInstaller = manager.runParakeetPowerShellInstaller
	manager.loadPersistedSetupJob()
	return manager
}

func (m *setupManager) HardwareSnapshot() map[string]any {
	m.hardwareOnce.Do(func() {
		hardware := setupHardwareSnapshot()
		m.hardwareMu.Lock()
		m.hardware = hardware
		m.hardwareFromHost = true
		m.hardwareMu.Unlock()
	})
	m.hardwareMu.Lock()
	defer m.hardwareMu.Unlock()
	snapshot := make(map[string]any, len(m.hardware))
	for key, value := range m.hardware {
		snapshot[key] = value
	}
	if m.hardwareFromHost {
		// Re-probe the system Vulkan loader dynamically so installing a GPU
		// driver while MagicHandy is open immediately refreshes availability.
		vulkanOK := detectVulkanLoader()
		snapshot["vulkan_loader"] = vulkanOK
		m.hardware["vulkan_loader"] = vulkanOK
	}
	return snapshot
}

func (m *setupManager) hasNVIDIA() bool {
	hardware := m.HardwareSnapshot()
	available, _ := hardware["nvidia"].(bool)
	return available
}

func (m *setupManager) Snapshot() *setupJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil {
		return nil
	}
	job := cloneSetupJob(m.job.setupJob)
	return &job
}

func cloneSetupJob(job setupJob) setupJob {
	job.Steps = append([]setupJobStep(nil), job.Steps...)
	job.retryPlan = cloneSetupInstallPlan(job.retryPlan)
	return job
}

func (m *setupManager) StartVoiceInstall(request setupVoiceInstallRequest) (setupJob, error) {
	module, normalized, err := m.validateVoiceInstall(request)
	if err != nil {
		return setupJob{}, err
	}
	return m.startJob("voice_module", module.ID, normalized.Device, "Voice module installation queued.", func(ctx context.Context, id string) {
		m.runVoiceInstallBody(ctx, id, module, normalized)
	})
}

func (m *setupManager) validateVoiceInstall(request setupVoiceInstallRequest) (setupVoiceModule, setupVoiceInstallRequest, error) {
	module, err := findSetupVoiceModule(request.Module)
	if err != nil {
		return setupVoiceModule{}, request, err
	}
	request.Device = strings.ToLower(strings.TrimSpace(request.Device))
	if request.Device == "" || request.Device == config.TTSDeviceAuto {
		if module.ID == "faster-qwen3-tts" {
			request.Device = config.TTSDeviceCUDA
		} else if m.hasNVIDIA() {
			request.Device = config.TTSDeviceCUDA
		} else {
			request.Device = config.TTSDeviceCPU
		}
	}
	if !stringInSlice(request.Device, module.SupportedDevices) {
		return setupVoiceModule{}, request, fmt.Errorf("%s does not support device %q", module.Name, request.Device)
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return setupVoiceModule{}, request, errors.New("managed voice module installation is currently supported on Windows/amd64 only")
	}
	if module.ID == "faster-qwen3-tts" && !m.hasNVIDIA() {
		return setupVoiceModule{}, request, errors.New("an NVIDIA GPU is required for Faster Qwen3-TTS; choose Chatterbox CPU instead")
	}
	if request.Reference != nil && module.ID != "faster-qwen3-tts" {
		return setupVoiceModule{}, request, errors.New("a sample and transcript are only used for Qwen3-TTS setup")
	}
	request.Reference, err = normalizeSetupQwenReference(request.Reference)
	if err != nil {
		return setupVoiceModule{}, request, err
	}
	return module, request, nil
}

func (m *setupManager) reserveJob(kind, module, device, message string) (context.Context, setupJob, error) {
	id, err := newSetupJobID()
	if err != nil {
		return nil, setupJob{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, setupJob{}, errors.New("setup manager is closed")
	}
	if m.job != nil && (m.job.Status == setupJobQueued || m.job.Status == setupJobRunning) {
		return nil, setupJob{}, errors.New("another setup installation is already running")
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.job = &setupJobState{
		setupJob: setupJob{
			ID: id, Kind: kind, Module: module, Device: device,
			Status: setupJobQueued, Message: message, StartedAt: now, UpdatedAt: now,
		},
		cancel: cancel,
	}
	return ctx, m.job.setupJob, nil
}

// startJob atomically reserves a job and registers it with m.wg under m.mu so
// Close() can never observe wg == 0 while a new job goroutine is starting.
func (m *setupManager) startJob(
	kind, module, device, message string,
	run func(ctx context.Context, id string),
) (setupJob, error) {
	id, err := newSetupJobID()
	if err != nil {
		return setupJob{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return setupJob{}, errors.New("setup manager is closed")
	}
	if m.job != nil && (m.job.Status == setupJobQueued || m.job.Status == setupJobRunning) {
		m.mu.Unlock()
		return setupJob{}, errors.New("another setup installation is already running")
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.job = &setupJobState{
		setupJob: setupJob{
			ID: id, Kind: kind, Module: module, Device: device,
			Status: setupJobQueued, Message: message, StartedAt: now, UpdatedAt: now,
		},
		cancel: cancel,
	}
	job := cloneSetupJob(m.job.setupJob)
	m.wg.Add(1)
	m.mu.Unlock()

	go func() {
		defer m.wg.Done()
		run(ctx, job.ID)
	}()
	return job, nil
}

func (m *setupManager) Cancel(expectedID ...string) (setupJob, error) {
	m.mu.Lock()
	if m.job == nil || (m.job.Status != setupJobQueued && m.job.Status != setupJobRunning) {
		m.mu.Unlock()
		return setupJob{}, errors.New("no setup installation is running")
	}
	if len(expectedID) > 0 && m.job.ID != expectedID[0] {
		m.mu.Unlock()
		return setupJob{}, errors.New("the setup installation changed; refresh before canceling")
	}
	if m.job.committing {
		m.mu.Unlock()
		return setupJob{}, errors.New("speech model activation has already started")
	}
	m.job.cancel()
	command := m.job.command
	job := cloneSetupJob(m.job.setupJob)
	m.mu.Unlock()
	if command != nil {
		_ = killSetupProcess(command)
	}
	return job, nil
}

func (m *setupManager) beginJobCommit(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || ctx.Err() != nil {
		return context.Canceled
	}
	if m.job == nil || m.job.ID != id {
		return context.Canceled
	}
	m.job.committing = true
	return nil
}

func (m *setupManager) markJobCommitted(id string) {
	m.mu.Lock()
	if m.job != nil && m.job.ID == id {
		m.job.Committed = true
	}
	m.mu.Unlock()
}

func (m *setupManager) setJobPhase(id, phase, message string) {
	m.mu.Lock()
	if m.job != nil && m.job.ID == id {
		m.job.Phase = phase
		if message != "" {
			m.job.Message = message
		}
		m.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	m.mu.Unlock()
}

func (m *setupManager) setJobUpgradeID(id, upgradeID string) {
	m.mu.Lock()
	if m.job != nil && m.job.ID == id {
		m.job.UpgradeID = upgradeID
	}
	m.mu.Unlock()
}

func (m *setupManager) Close() {
	m.mu.Lock()
	var command *exec.Cmd
	if !m.closed {
		m.closed = true
		m.cancel()
		if m.job != nil && m.job.command != nil {
			command = m.job.command
		}
	}
	m.mu.Unlock()
	if command != nil {
		_ = killSetupProcess(command)
	}
	m.wg.Wait()
}

func (m *setupManager) runVoiceInstallBody(
	ctx context.Context,
	id string,
	module setupVoiceModule,
	request setupVoiceInstallRequest,
) {
	err := m.installVoice(ctx, id, module, request)
	subject := "Voice module"
	if request.updateFrom != nil {
		subject = "TTS module update"
	}
	m.finishJob(ctx, id, err, subject)
}

func (m *setupManager) installVoice(
	ctx context.Context,
	id string,
	module setupVoiceModule,
	request setupVoiceInstallRequest,
) error {
	m.updateJob(id, setupJobRunning, "Preparing the managed voice installer.", "")

	script, err := resolveTTSInstallerScript(m.executablePath)
	if err != nil {
		return err
	}
	powerShell, err := resolveSetupPowerShell()
	if err != nil {
		return err
	}
	folder := "faster-qwen3-tts"
	if module.ID == "chatterbox" {
		folder = "chatterbox-tts"
	}
	root := filepath.Join(m.dataDir, "voice", folder)
	root, arguments, err := voiceInstallArguments(script, m.dataDir, root, module, request)
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, powerShell, arguments...) // #nosec G204 -- executable and script are app-discovered; arguments are closed enums and app-owned paths.
	configureSetupProcess(command)
	command.Cancel = func() error { return killSetupProcess(command) }
	command.WaitDelay = 15 * time.Second
	writer := &setupOutputWriter{manager: m, id: id}
	command.Stdout = writer
	command.Stderr = writer

	if !m.attachCommand(id, command) {
		return context.Canceled
	}

	err = command.Run()
	m.detachCommand(id, command)
	err = m.voiceInstallFailure(id, err)
	moduleHome := root
	if err == nil {
		root, err = voiceRuntimeFromIndex(moduleHome, "candidate-state.json")
	}
	if err == nil {
		err = verifyInstalledVoiceModule(root, module)
	}
	if err == nil && request.updateFrom != nil {
		update := inspectVoiceModuleUpdate(module.Provider, root, m.executablePath)
		if update.ID == "" || update.Available {
			err = errors.New("the prepared TTS module does not match the bundled adapter version")
		}
	}
	if err == nil {
		worker := resolveFirstPartyWorkerBinary("", m.executablePath, m.dataDir, "voice-openai-tts-worker")
		if !isRegularFile(worker) {
			err = errors.New("voice module install is incomplete: the bundled OpenAI-compatible worker is missing")
		}
	}
	if err == nil && ctx.Err() == nil && m.onInstalled != nil {
		err = m.onInstalled(context.WithoutCancel(ctx), setupVoiceInstallResult{
			Module: module, Device: request.Device, AutoLaunch: request.AutoLaunch, Root: root,
			Enable: request.enable, Reference: request.Reference, updateFrom: request.updateFrom,
		})
		if err == nil {
			err = activateVoiceInstallCandidate(moduleHome, root)
		}
	}
	return err
}

func (m *setupManager) setJobSteps(id string, steps []setupJobStep) setupJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || m.job.ID != id {
		return setupJob{}
	}
	m.job.Steps = append([]setupJobStep(nil), steps...)
	m.job.TotalSteps = len(steps)
	m.job.CompletedSteps = 0
	return cloneSetupJob(m.job.setupJob)
}

func (m *setupManager) updateJobStep(id, stepID, status, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || m.job.ID != id {
		return
	}
	for index := range m.job.Steps {
		if m.job.Steps[index].ID != stepID {
			continue
		}
		m.job.Steps[index].Status = status
		m.job.Steps[index].Message = message
		break
	}
	completed := 0
	for _, step := range m.job.Steps {
		if step.Status == setupJobComplete {
			completed++
		}
	}
	m.job.CompletedSteps = completed
	m.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
}

func (m *setupManager) finishJob(ctx context.Context, id string, err error, subject string) {
	m.mu.Lock()
	committed := m.job != nil && m.job.ID == id && m.job.Committed
	m.mu.Unlock()

	switch {
	case committed && err != nil:
		safeErr := m.setupReportRedactor()(err.Error())
		m.logger.Error("setup activation completed with worker load error", "kind", subject, "error", safeErr)
		m.updateJob(id, setupJobFailed, fmt.Sprintf("%s activated, but speech input did not finish loading: %s", subject, safeErr), "")
	case committed:
		m.updateJob(id, setupJobComplete, subject+" installed.", "")
	case ctx.Err() != nil:
		m.updateJob(id, setupJobCancelled, subject+" installation cancelled. Partial downloads were kept for resume.", "")
	case err != nil:
		safeErr := m.setupReportRedactor()(err.Error())
		m.logger.Error("setup installation failed", "kind", subject, "error", safeErr)
		m.updateJob(id, setupJobFailed, fmt.Sprintf("%s installation failed: %s", subject, safeErr), "")
	default:
		message := subject + " installed."
		if subject == "Voice module" || subject == "Parakeet" {
			message += " Voice remains off until you enable and start it."
		}
		m.updateJob(id, setupJobComplete, message, "")
	}
}

func (m *setupManager) updateJob(id, status, message, output string) {
	m.mu.Lock()
	if m.job == nil || m.job.ID != id {
		m.mu.Unlock()
		return
	}
	m.job.Status = status
	if message != "" {
		m.job.Message = message
	}
	if output != "" {
		m.job.OutputTruncated = m.job.OutputTruncated || len(m.job.Output)+len(output) > setupJobOutputLimit
		m.job.Output = trimSetupOutput(m.job.Output + output)
		if line := lastSetupOutputLine(output); line != "" {
			m.job.Message = line
		}
	}
	m.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	terminal := status == setupJobComplete || status == setupJobFailed || status == setupJobCancelled
	job := cloneSetupJob(m.job.setupJob)
	m.mu.Unlock()
	if terminal {
		m.persistSetupJob(job)
	}
}

func (m *setupManager) updateJobProgress(id, label string, completed, total int64) {
	if completed < 0 {
		completed = 0
	}
	if total < 0 {
		total = 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil || m.job.ID != id {
		return
	}
	m.job.BytesCompleted = completed
	m.job.BytesTotal = total
	if total > 0 {
		m.job.Message = fmt.Sprintf("%s: %.1f MiB of %.1f MiB.", label, float64(completed)/(1<<20), float64(total)/(1<<20))
	} else {
		m.job.Message = fmt.Sprintf("%s: %.1f MiB downloaded.", label, float64(completed)/(1<<20))
	}
	m.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
}

type setupOutputWriter struct {
	manager *setupManager
	id      string
}

func (w *setupOutputWriter) Write(data []byte) (int, error) {
	w.manager.updateJob(w.id, setupJobRunning, "", string(data))
	return len(data), nil
}

func trimSetupOutput(output string) string {
	if len(output) <= setupJobOutputLimit {
		return output
	}
	start := len(output) - setupJobOutputLimit
	for start < len(output) && !utf8.RuneStart(output[start]) {
		start++
	}
	return output[start:]
}

func lastSetupOutputLine(output string) string {
	lines := strings.Split(strings.ReplaceAll(output, "\r", ""), "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		line := strings.TrimSpace(lines[index])
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > 240 {
			return string(runes[:240])
		}
		return line
	}
	return ""
}

func resolveTTSInstallerScript(executablePath string) (string, error) {
	return resolvePackagedSetupScript(executablePath, "install-tts-module.ps1")
}

func resolvePackagedSetupScript(executablePath, name string) (string, error) {
	safeNames := map[string]string{
		"install-llama-runtime.ps1":   "install-llama-runtime.ps1",
		"install-parakeet-module.ps1": "install-parakeet-module.ps1",
		"install-tts-module.ps1":      "install-tts-module.ps1",
	}
	safeName, ok := safeNames[name]
	if !ok {
		return "", fmt.Errorf("unsupported setup helper %q", name)
	}
	var candidates []string
	if executablePath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(executablePath), "scripts", safeName))
	}
	if workingDirectory, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(workingDirectory, "scripts", safeName))
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() {
			return filepath.Abs(candidate)
		}
	}
	return "", fmt.Errorf("setup helper %s is unavailable; repair the MagicHandy installation", safeName)
}

func resolveSetupPowerShell() (string, error) {
	for _, name := range []string{"powershell.exe", "pwsh.exe", "pwsh"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("managed voice installation requires Windows PowerShell 5.1 or PowerShell 7")
}

func verifyInstalledVoiceModule(root string, module setupVoiceModule) error {
	stateFile, err := os.Open(filepath.Join(root, "module-state.json")) // #nosec G304 -- fixed beneath the app-owned voice module root.
	if err != nil {
		return fmt.Errorf("voice module install is incomplete: module-state.json is missing: %w", err)
	}
	defer func() { _ = stateFile.Close() }()
	var state struct {
		SchemaVersion int    `json:"schema_version"`
		Module        string `json:"module"`
		Provider      string `json:"provider"`
		Model         string `json:"model"`
		Voice         string `json:"voice"`
	}
	decoder := json.NewDecoder(io.LimitReader(stateFile, 32*1024))
	if err := decoder.Decode(&state); err != nil {
		return fmt.Errorf("read voice module state: %w", err)
	}
	if state.SchemaVersion != 2 || state.Module != module.ID || state.Provider != module.Provider {
		return errors.New("voice module state does not match the requested module")
	}
	settings := config.DefaultSettings().Voice
	settings.TTSProvider = module.Provider
	settings.TTSModuleRoot = root
	settings.TTSModel = strings.TrimSpace(state.Model)
	settings.TTSVoice = strings.TrimSpace(state.Voice)
	if err := managedTTSRuntimeError(settings, ""); err != nil {
		return fmt.Errorf("voice module install is incomplete: %w", err)
	}
	return nil
}

func findSetupVoiceModule(id string) (setupVoiceModule, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, module := range setupVoiceModules {
		if module.ID == id {
			return module, nil
		}
	}
	return setupVoiceModule{}, fmt.Errorf("unknown managed voice module %q", id)
}

func newSetupJobID() (string, error) {
	data := make([]byte, 12)
	if _, err := rand.Read(data); err != nil {
		return "", fmt.Errorf("create setup job ID: %w", err)
	}
	return "setup-" + hex.EncodeToString(data), nil
}

func stringInSlice(value string, values []string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func (s *Server) setupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/setup", s.handleSetupStatus)
	mux.HandleFunc("POST /api/setup/qwen/reference/check", s.handleSetupQwenReferenceCheck)
	mux.HandleFunc("GET /api/setup/install/{id}/report", s.handleSetupFailureReport)
	mux.HandleFunc("PUT /api/setup/preferences", s.handleSetupPreferences)
	mux.HandleFunc("POST /api/setup/llm/install", s.handleSetupLlamaInstall)
	mux.HandleFunc("POST /api/setup/parakeet/install", s.handleSetupParakeetInstall)
	mux.HandleFunc("POST /api/setup/asr/install", s.handleSetupASRInstall)
	mux.HandleFunc("POST /api/setup/voice/install", s.handleSetupVoiceInstall)
	mux.HandleFunc("POST /api/setup/install", s.handleSetupInstallPlan)
	mux.HandleFunc("POST /api/setup/install/retry", s.handleSetupRetry)
	mux.HandleFunc("DELETE /api/setup/install", s.handleSetupInstallCancel)
	mux.HandleFunc("POST /api/setup/complete", s.handleSetupComplete)
}

func (s *Server) handleSetupPreferences(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request setupPreferencesRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if status, err := normalizeSetupPreferences(&request); err != nil {
		writeError(w, status, err)
		return
	}
	if request.HandyModel != "" && !s.capabilities(r).ConfigureHost {
		writeError(w, http.StatusForbidden, errors.New(administratorHostAccessRequired))
		return
	}

	_, saved, saveErr, runtimeErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		if request.LLM != nil {
			current.LLM = *request.LLM
		}
		if request.EdgeKeyboardPreset != "" {
			keyboard := config.DefaultEdgeKeyboard()
			if current.UI.EdgeKeyboard != nil {
				keyboard = *current.UI.EdgeKeyboard
			}
			keyboard.Preset = request.EdgeKeyboardPreset
			current.UI.EdgeKeyboard = &keyboard
		}
		if request.UILocale != "" {
			promptSet, _ := config.PromptSetForLocale(request.ChatLocale)
			current.UI.Locale = request.UILocale
			current.LLM.PromptSet = promptSet
		}
		if request.DeviceOwner != "" {
			current.Device.HSPDispatchOwner = request.DeviceOwner
		}
		if request.HandyModel != "" {
			current.Motion.HandyModel = request.HandyModel
		}
		if request.ConnectionKey != nil {
			current.Device.HandyConnectionKey = *request.ConnectionKey
		}
		return current, nil
	})
	if saveErr != nil {
		writeError(w, http.StatusBadRequest, errors.New("setup preferences could not be saved"))
		return
	}
	payload := map[string]any{"settings": saved.Public()}
	if runtimeErr != nil {
		payload["warning"] = "preferences were saved, but the selected runtime is not ready yet"
	}
	writeJSON(w, http.StatusOK, payload)
}

// normalizeSetupPreferences trims the request and rejects values outside the
// closed choices the wizard offers.
func normalizeSetupPreferences(request *setupPreferencesRequest) (int, error) {
	if request.EdgeKeyboardPreset != "" && request.EdgeKeyboardPreset != "numpad" && request.EdgeKeyboardPreset != "compact" {
		return http.StatusBadRequest, errors.New("unknown Edge keyboard layout")
	}
	request.UILocale = strings.TrimSpace(request.UILocale)
	request.ChatLocale = strings.TrimSpace(request.ChatLocale)
	request.DeviceOwner = strings.TrimSpace(request.DeviceOwner)
	request.HandyModel = strings.TrimSpace(request.HandyModel)
	if (request.UILocale == "") != (request.ChatLocale == "") {
		return http.StatusBadRequest, errors.New("UI and chat locales must be provided together")
	}
	if request.UILocale != "" && (!config.IsSupportedLocale(request.UILocale) || !config.IsSupportedLocale(request.ChatLocale)) {
		return http.StatusBadRequest, errors.New("setup locale is unsupported")
	}
	if request.DeviceOwner != "" && !stringInSlice(request.DeviceOwner, []string{
		config.DispatchOwnerCloudREST,
		config.DispatchOwnerBrowserBluetooth,
		config.DispatchOwnerNativeBluetooth,
		config.DispatchOwnerIntiface,
	}) {
		return http.StatusBadRequest, errors.New("setup device transport is unsupported")
	}
	if request.HandyModel != "" && !stringInSlice(request.HandyModel, []string{
		config.HandyModelOriginal,
		config.HandyModel2Standard,
		config.HandyModel2Pro,
	}) {
		return http.StatusBadRequest, errors.New("setup Handy model is unsupported")
	}
	if request.ConnectionKey != nil {
		trimmed := strings.TrimSpace(*request.ConnectionKey)
		if trimmed == "" {
			return http.StatusBadRequest, errors.New("connection key cannot be empty")
		}
		request.ConnectionKey = &trimmed
	}
	return http.StatusOK, nil
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	settings, status := s.store.Snapshot()
	parakeet := setupParakeet
	parakeetStatus := inspectParakeetAppModule(settings.Voice.ASRWorkerPath, s.voiceExecutable, status.DataDir)
	parakeet.Preselected = shouldPreselectParakeet(settings.Voice, parakeetStatus)
	hardware := s.setup.HardwareSnapshot()
	vulkanAvailable := true
	if flag, ok := hardware["vulkan_loader"].(bool); ok {
		vulkanAvailable = flag
	}
	workerReady := true
	if s.voiceExecutable != "" {
		workerReady = isRegularFile(resolveWorkerBinary("", s.voiceExecutable, status.DataDir, "voice-parakeet-worker"))
	}
	helpers := map[string]bool{
		"llama":    setupScriptPresent(s.voiceExecutable, "install-llama-runtime.ps1"),
		"parakeet": setupScriptPresent(s.voiceExecutable, "install-parakeet-module.ps1"),
		"asr":      runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && vulkanAvailable && workerReady,
		"voice":    setupScriptPresent(s.voiceExecutable, "install-tts-module.ps1"),
	}
	overrides := setupAssessmentOverrides{
		ChatMode:    strings.TrimSpace(r.URL.Query().Get("chat_mode")),
		ChatModelID: strings.TrimSpace(r.URL.Query().Get("chat_model_id")),
		LocalBackup: strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("local_backup")), "true") || strings.TrimSpace(r.URL.Query().Get("local_backup")) == "1",
		VoiceModule: strings.TrimSpace(r.URL.Query().Get("voice_module")),
		VoiceDevice: strings.TrimSpace(r.URL.Query().Get("voice_device")),
	}
	parakeetInstalled := voiceModuleFlag(parakeetStatus.RunnerInstalled) && voiceModuleFlag(parakeetStatus.ModelInstalled)
	writeJSON(w, http.StatusOK, map[string]any{
		"required":        !settings.UI.SetupCompleted,
		"data_dir":        status.DataDir,
		"hardware":        hardware,
		"assessment":      s.assessSetupWithOverrides(r.Context(), hardware, helpers, status.DataDir, parakeetInstalled, overrides),
		"voice_modules":   setupVoiceModules,
		"llama_runtime":   setupLlamaRuntime,
		"parakeet":        parakeet,
		"asr_models":      localASRModels,
		"installation":    s.setup.Snapshot(),
		"scripts_present": helpers["llama"] && helpers["parakeet"] && helpers["voice"],
		"helpers":         helpers,
	})
}

func shouldPreselectParakeet(settings config.VoiceSettings, status voiceModuleStatus) bool {
	return (settings.ASRProvider == config.VoiceASRProviderParakeet && settings.ParakeetSource == config.ParakeetSourceApp) ||
		voiceModuleFlag(status.RunnerInstalled) || voiceModuleFlag(status.ModelInstalled) || voiceModuleFlag(status.ResumablePartial)
}

func (s *Server) handleSetupVoiceInstall(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request setupVoiceInstallRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if request.Reference != nil && !s.capabilities(r).ConfigureHost {
		writeError(w, http.StatusForbidden, errors.New(administratorHostAccessRequired))
		return
	}
	job, err := s.setup.StartVoiceInstall(request)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installation": job})
}

func (s *Server) handleSetupInstallCancel(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var body struct {
		JobID string `json:"job_id"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	var (
		job setupJob
		err error
	)
	if id := strings.TrimSpace(body.JobID); id != "" {
		job, err = s.setup.Cancel(id)
	} else {
		job, err = s.setup.Cancel()
	}
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"installation": job})
}

func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request setupCompleteRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	session, hasSession := authenticatedSession(r)
	signOutAfterFirstCompletion := false
	_, saved, saveErr, runtimeErr := s.updateSettingsAndRuntime(r.Context(), func(current config.Settings) (config.Settings, error) {
		if err := s.validateSetupConnections(current); err != nil {
			return current, err
		}
		signOutAfterFirstCompletion = !current.UI.SetupCompleted && hasSession
		current.UI.SetupCompleted = true
		return current, nil
	})
	if saveErr != nil {
		writeError(w, http.StatusConflict, saveErr)
		return
	}
	payload := map[string]any{"settings": saved.Public()}
	status := http.StatusOK
	if runtimeErr != nil {
		if request.AllowUnreadyLLM {
			payload["warning"] = "setup was saved without a ready chat model"
		} else {
			status = http.StatusBadGateway
			payload["error"] = "setup was saved, but an active runtime could not apply the final settings"
		}
	}
	if signOutAfterFirstCompletion {
		if err := s.accounts.RevokeSession(r.Context(), session.token); err != nil {
			writeError(w, http.StatusInternalServerError, errors.New("setup was saved, but the temporary setup session could not be revoked"))
			return
		}
		s.clearSessionCookie(w, r)
		w.Header().Set("Clear-Site-Data", `"cookies"`)
		payload["signed_out"] = true
	}
	writeJSON(w, status, payload)
}

func (s *Server) applyInstalledVoiceModule(ctx context.Context, result setupVoiceInstallResult) error {
	// Recheck after the long installation; a deleted/changed sample must not
	// enable speech or partially replace the previous provider's settings.
	reference, err := normalizeSetupQwenReference(result.Reference)
	if err != nil {
		return err
	}
	_, _, saveErr, runtimeErr := s.updateSettingsAndRuntime(ctx, func(current config.Settings) (config.Settings, error) {
		if result.updateFrom != nil {
			voice, err := applyVoiceModuleUpdate(current.Voice, result)
			current.Voice = voice
			return current, err
		}
		current.Voice.Enabled = false
		current.Voice.SpeakReplies = false
		current.Voice.TTSProvider = result.Module.Provider
		current.Voice.TTSWorkerPath = ""
		current.Voice.TTSWorkerArgs = nil
		current.Voice.TTSModuleRoot = result.Root
		current.Voice.TTSBaseURL = fmt.Sprintf("http://127.0.0.1:%d", result.Module.Port)
		current.Voice.TTSServerPort = result.Module.Port
		current.Voice.TTSDevice = result.Device
		current.Voice.TTSAutoLaunch = result.AutoLaunch
		current.Voice.TTSResponseFormat = config.DefaultTTSResponseFormat
		current.Voice.TTSLanguage = "Auto"
		if result.Module.Provider == config.VoiceTTSProviderFasterQwen {
			current.Voice.TTSModel = config.DefaultFasterQwenModel
			current.Voice.TTSVoice = config.DefaultFasterQwenVoice
			current.Voice.TTSHealthPath = config.DefaultTTSHealthPath
			if reference != nil {
				current.Voice.TTSReferenceWAV = reference.WAV
				current.Voice.TTSReferenceText = reference.Transcript
			}
		} else {
			current.Voice.TTSModel = config.DefaultChatterboxModel
			current.Voice.TTSVoice = config.DefaultChatterboxVoice
			current.Voice.TTSHealthPath = config.DefaultChatterboxHealthPath
		}
		// Qwen can speak only when this installation explicitly supplied a
		// validated sample and transcript. Choosing setup later keeps it off.
		if result.Enable && (result.Module.ReadyAfterInstall || (result.Module.Provider == config.VoiceTTSProviderFasterQwen && reference != nil)) {
			current.Voice.Enabled = true
			current.Voice.SpeakReplies = true
		}
		return current, nil
	})
	return errors.Join(saveErr, runtimeErr)
}

func setupScriptPresent(executablePath, name string) bool {
	_, err := resolvePackagedSetupScript(executablePath, name)
	return err == nil
}

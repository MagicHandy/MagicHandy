package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

type setupLlamaInstallRequest struct {
	Backend string `json:"backend"`
}

type setupInstallPlanRequest struct {
	Llama    *setupLlamaInstallRequest  `json:"llama,omitempty"`
	Model    *setupModelDownloadRequest `json:"model,omitempty"`
	Voice    *setupVoiceInstallRequest  `json:"voice,omitempty"`
	ASR      *setupASRInstallRequest    `json:"asr,omitempty"`
	Parakeet bool                       `json:"parakeet"`
	// EnableVoice turns installed voice features on when they need no
	// further setup. It never enables anything that was not installed.
	EnableVoice bool `json:"enable_voice"`
}

// setupModelDownloadRequest names a curated catalog entry; free-form URLs are
// never accepted.
type setupModelDownloadRequest struct {
	CatalogID string `json:"catalog_id"`
}

type setupPlanTask struct {
	step setupJobStep
	run  func(context.Context, string) error
}

type setupLlamaRuntimeCatalog struct {
	Name              string   `json:"name"`
	Summary           string   `json:"summary"`
	License           string   `json:"license"`
	SourceVersion     string   `json:"source_version"`
	DiskEstimate      string   `json:"disk_estimate"`
	BuildDependencies []string `json:"build_dependencies"`
	Backends          []string `json:"backends"`
}

var setupLlamaRuntime = setupLlamaRuntimeCatalog{
	Name:          "Managed llama.cpp",
	Summary:       "A pinned app-owned local LLM runner. Installing it avoids requiring a separate Ollama runtime.",
	License:       "MIT",
	SourceVersion: llm.ManagedLlamaVersion + " (" + llm.ManagedLlamaCommit[:7] + ")",
	DiskEstimate:  "CPU downloads about 19 MiB; CUDA downloads about 626 MiB.",
	BuildDependencies: []string{
		"PowerShell 5.1 or newer",
		"A compatible NVIDIA driver and GPU for CUDA",
	},
	Backends: []string{"auto", "cpu", "cuda"},
}

type setupParakeetCatalog struct {
	Name          string `json:"name"`
	Summary       string `json:"summary"`
	RunnerLicense string `json:"runner_license"`
	ModelLicense  string `json:"model_license"`
	DownloadSize  string `json:"download_size"`
	RunnerVersion string `json:"runner_version"`
	Model         string `json:"model"`
	Preselected   bool   `json:"preselected"`
}

var setupParakeet = setupParakeetCatalog{
	Name:          "Parakeet",
	Summary:       "Local speech recognition for microphone input. It runs outside the pure-Go core in an app-owned worker.",
	RunnerLicense: "MIT",
	ModelLicense:  "CC-BY-4.0",
	DownloadSize:  "About 646 MiB",
	RunnerVersion: "parakeet.cpp v0.4.0",
	Model:         "TDT 0.6B v3 Q4_K",
}

func (m *setupManager) StartLlamaInstall(request setupLlamaInstallRequest) (setupJob, error) {
	backend, err := m.validateLlamaInstall(request)
	if err != nil {
		return setupJob{}, err
	}
	return m.startJob("llama_runtime", "llama.cpp", backend, "Managed llama.cpp installation queued.", func(ctx context.Context, id string) {
		err := m.installLlama(ctx, id, backend)
		m.finishJob(ctx, id, err, "Managed llama.cpp")
	})
}

func (m *setupManager) validateLlamaInstall(request setupLlamaInstallRequest) (string, error) {
	request.Backend = strings.ToLower(strings.TrimSpace(request.Backend))
	if request.Backend == "" {
		request.Backend = "auto"
	}
	if !stringInSlice(request.Backend, setupLlamaRuntime.Backends) {
		return "", fmt.Errorf("unknown managed llama.cpp backend %q", request.Backend)
	}
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return "", errors.New("managed llama.cpp installation is currently supported on Windows/amd64 only")
	}
	if request.Backend == "cuda" && !m.hasNVIDIA() {
		return "", errors.New("the CUDA backend requires a detected NVIDIA GPU; choose CPU instead")
	}
	return request.Backend, nil
}

func (m *setupManager) installLlama(ctx context.Context, id, backend string) error {
	m.updateJob(id, setupJobRunning, "Preparing the verified managed llama.cpp download.", "")
	script, err := resolvePackagedSetupScript(m.executablePath, "install-llama-runtime.ps1")
	if err != nil {
		return err
	}
	powerShell, err := resolveSetupPowerShell()
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, powerShell, // #nosec G204 -- helper is app-discovered and arguments are app-owned paths or closed enums.
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script,
		"-DataDir", m.dataDir, "-Backend", backend, "-Yes",
	)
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
	if err == nil {
		status := llm.InspectManagedLlamaRuntime(m.dataDir)
		if !status.Installed || !status.Current {
			err = fmt.Errorf("runtime verification failed: %s", status.Message)
		}
	}
	return err
}

func (m *setupManager) StartParakeetInstall() (setupJob, error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return setupJob{}, errors.New("managed Parakeet installation is currently supported on Windows/amd64 only")
	}
	// Standalone Settings repair installs assets without overwriting an unsaved
	// or different saved ASR provider.
	return m.startJob("parakeet", "parakeet", "cpu", "Parakeet installation queued.", func(ctx context.Context, id string) {
		err := m.installParakeet(ctx, id, false, false)
		m.finishJob(ctx, id, err, "Parakeet")
	})
}

func (m *setupManager) installParakeet(ctx context.Context, id string, enable, activate bool) error {
	m.updateJob(id, setupJobRunning, "Checking Parakeet storage and worker state.", "")
	if m.preflightParakeet == nil {
		return errors.New("managed Parakeet preflight is unavailable")
	}
	if err := m.preflightParakeet(m.dataDir); err != nil {
		return err
	}
	wasRunning := false
	if m.prepareParakeet != nil {
		var err error
		wasRunning, err = m.prepareParakeet(ctx)
		if err != nil {
			return fmt.Errorf("prepare active Parakeet worker for repair: %w", err)
		}
		if wasRunning {
			m.updateJob(id, setupJobRunning, "Stopped the app-owned Parakeet worker for verified repair.", "")
		}
	}
	if m.downloadParakeet == nil {
		return errors.New("managed Parakeet downloader is unavailable")
	}
	if err := m.downloadParakeet(ctx, id); err != nil {
		return err
	}
	result := parakeetInstallPaths(m.dataDir)
	result.Enable = enable
	result.Activate = activate
	if m.runParakeetInstaller == nil {
		return errors.New("managed Parakeet installer is unavailable")
	}
	if err := m.runParakeetInstaller(ctx, id, result); err != nil {
		return err
	}
	if err := verifyRegularFiles(result.ServerPath, result.ModelPath); err != nil {
		return err
	}
	if ctx.Err() == nil && m.onParakeet != nil {
		if err := m.onParakeet(context.WithoutCancel(ctx), result); err != nil {
			return err
		}
	}
	if wasRunning && m.restoreParakeet != nil {
		m.updateJob(id, setupJobRunning, "Parakeet verified; restoring its previous running state.", "")
		if err := m.restoreParakeet(context.WithoutCancel(ctx)); err != nil {
			return fmt.Errorf("restore Parakeet worker after verified repair: %w", err)
		}
	}
	return nil
}

func (m *setupManager) runParakeetPowerShellInstaller(
	ctx context.Context,
	id string,
	_ setupParakeetInstallResult,
) error {
	m.updateJob(id, setupJobRunning, "Activating the verified Parakeet runner and model.", "")
	script, err := resolvePackagedSetupScript(m.executablePath, "install-parakeet-module.ps1")
	if err != nil {
		return err
	}
	powerShell, err := resolveSetupPowerShell()
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, powerShell, // #nosec G204 -- helper is app-discovered and arguments are app-owned paths.
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script,
		"-DataDir", m.dataDir, "-Yes",
	)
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
	return err
}

func (m *setupManager) StartInstallPlan(request setupInstallPlanRequest) (setupJob, error) {
	tasks := make([]setupPlanTask, 0, 4)
	if request.Llama != nil {
		backend, err := m.validateLlamaInstall(*request.Llama)
		if err != nil {
			return setupJob{}, err
		}
		tasks = append(tasks, setupPlanTask{
			step: setupJobStep{ID: "llama_runtime", Label: "Managed llama.cpp", Status: setupJobQueued},
			run:  func(ctx context.Context, id string) error { return m.installLlama(ctx, id, backend) },
		})
	}
	if request.Model != nil {
		task, err := m.modelDownloadTask(*request.Model)
		if err != nil {
			return setupJob{}, err
		}
		tasks = append(tasks, task)
	}
	if request.Voice != nil {
		module, normalized, err := m.validateVoiceInstall(*request.Voice)
		if err != nil {
			return setupJob{}, err
		}
		normalized.enable = request.EnableVoice
		tasks = append(tasks, setupPlanTask{
			step: setupJobStep{ID: "voice_module", Label: module.Name, Status: setupJobQueued},
			run:  func(ctx context.Context, id string) error { return m.installVoice(ctx, id, module, normalized) },
		})
	}
	if request.ASR != nil && request.Parakeet {
		return setupJob{}, errors.New("choose either local speech recognition or legacy Parakeet, not both")
	}
	if request.ASR != nil {
		spec, normalized, err := m.validateASRInstall(*request.ASR)
		if err != nil {
			return setupJob{}, err
		}
		normalized.enable = request.EnableVoice
		normalized.activate = true
		tasks = append(tasks, setupPlanTask{
			step: setupJobStep{
				ID:     "speech_asr",
				Label:  spec.Name + " speech input",
				Status: setupJobQueued,
				Model:  spec.ID,
				Device: normalized.Device,
			},
			run: func(ctx context.Context, id string) error { return m.installSpeechASR(ctx, id, spec, normalized) },
		})
	}
	if request.Parakeet {
		if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
			return setupJob{}, errors.New("managed Parakeet installation is currently supported on Windows/amd64 only")
		}
		enable := request.EnableVoice
		tasks = append(tasks, setupPlanTask{
			step: setupJobStep{ID: "parakeet", Label: "Parakeet speech input", Status: setupJobQueued},
			run:  func(ctx context.Context, id string) error { return m.installParakeet(ctx, id, enable, true) },
		})
	}
	if len(tasks) == 0 {
		return setupJob{}, errors.New("select at least one component to install")
	}

	steps := make([]setupJobStep, len(tasks))
	for index, task := range tasks {
		steps[index] = task.step
	}
	job, err := m.startPlanJob(steps, cloneSetupInstallPlan(&request), func(ctx context.Context, id string) {
		m.runInstallPlan(ctx, id, tasks)
	})
	if err != nil {
		return setupJob{}, err
	}
	return job, nil
}

func (m *setupManager) startPlanJob(
	steps []setupJobStep,
	retryPlan *setupInstallPlanRequest,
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
			ID:             id,
			Kind:           "install_plan",
			Module:         "selected_components",
			Status:         setupJobQueued,
			Message:        "Selected component installation queued.",
			Steps:          append([]setupJobStep(nil), steps...),
			TotalSteps:     len(steps),
			RetryAvailable: true,
			retryPlan:      retryPlan,
			StartedAt:      now,
			UpdatedAt:      now,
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

func (m *setupManager) modelDownloadTask(request setupModelDownloadRequest) (setupPlanTask, error) {
	model, ok := llm.FindCatalogModel(request.CatalogID)
	if !ok {
		return setupPlanTask{}, fmt.Errorf("unknown catalog model %q", strings.TrimSpace(request.CatalogID))
	}
	if m.downloadModel == nil {
		return setupPlanTask{}, errors.New("model downloads are unavailable in this build")
	}
	return setupPlanTask{
		step: setupJobStep{ID: "chat_model", Label: model.DisplayName, Status: setupJobQueued},
		run:  func(ctx context.Context, id string) error { return m.downloadModel(ctx, id, model) },
	}, nil
}

func (m *setupManager) runInstallPlan(ctx context.Context, id string, tasks []setupPlanTask) {
	m.updateJob(id, setupJobRunning, "Installing selected components.", "")
	for index, task := range tasks {
		if err := ctx.Err(); err != nil {
			m.cancelPlanSteps(id, tasks[index:])
			m.finishJob(ctx, id, err, "Selected components")
			return
		}
		m.updateJobStep(id, task.step.ID, setupJobRunning, "Installing")
		m.updateJob(id, setupJobRunning, "Installing "+task.step.Label+".", "")
		if err := task.run(ctx, id); err != nil {
			if ctx.Err() != nil {
				m.cancelPlanSteps(id, tasks[index:])
				m.finishJob(ctx, id, err, "Selected components")
				return
			}
			safeErr := m.setupReportRedactor()(err.Error())
			m.updateJobStep(id, task.step.ID, setupJobFailed, safeErr)
			m.finishJob(ctx, id, err, task.step.Label)
			return
		}
		if err := ctx.Err(); err != nil {
			m.cancelPlanSteps(id, tasks[index:])
			m.finishJob(ctx, id, err, "Selected components")
			return
		}
		m.updateJobStep(id, task.step.ID, setupJobComplete, "Installed")
	}
	if err := ctx.Err(); err != nil {
		m.finishJob(ctx, id, err, "Selected components")
		return
	}
	m.updateJob(id, setupJobComplete, "Selected components installed and verified.", "")
}

func (m *setupManager) cancelPlanSteps(id string, tasks []setupPlanTask) {
	for index, task := range tasks {
		message := "Not started"
		if index == 0 {
			message = "Cancelled"
		}
		m.updateJobStep(id, task.step.ID, setupJobCancelled, message)
	}
}

func (m *setupManager) attachCommand(id string, command *exec.Cmd) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.job == nil || m.job.ID != id {
		return false
	}
	m.job.command = command
	return true
}

func (m *setupManager) detachCommand(id string, command *exec.Cmd) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job != nil && m.job.ID == id && m.job.command == command {
		m.job.command = nil
	}
}

func verifyRegularFiles(paths ...string) error {
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("installed setup asset is missing: %s", filepath.Base(path))
		}
	}
	return nil
}

func (s *Server) handleSetupLlamaInstall(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request setupLlamaInstallRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	job, err := s.setup.StartLlamaInstall(request)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installation": job})
}

func (s *Server) handleSetupParakeetInstall(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	job, err := s.setup.StartParakeetInstall()
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installation": job})
}

func (s *Server) handleSetupInstallPlan(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request setupInstallPlanRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if request.Voice != nil && request.Voice.Reference != nil && !s.capabilities(r).ConfigureHost {
		writeError(w, http.StatusForbidden, errors.New(administratorHostAccessRequired))
		return
	}
	job, err := s.setup.StartInstallPlan(request)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installation": job})
}

func (s *Server) applyInstalledParakeet(ctx context.Context, result setupParakeetInstallResult) error {
	if !result.Activate && !result.Enable {
		s.reconcileVoiceRuntime()
		return nil
	}
	_, _, saveErr, runtimeErr := s.updateSettingsAndRuntime(ctx, func(current config.Settings) (config.Settings, error) {
		current.Voice.ASRProvider = config.VoiceASRProviderParakeet
		current.Voice.ParakeetSource = config.ParakeetSourceApp
		current.Voice.ParakeetServerPath = result.ServerPath
		current.Voice.ParakeetModelPath = result.ModelPath
		current.Voice.ParakeetServerPort = config.DefaultParakeetServerPort
		if result.Enable {
			current.Voice.Enabled = true
		}
		return current, nil
	})
	return errors.Join(saveErr, runtimeErr)
}

func (s *Server) prepareParakeetRepair(ctx context.Context) (bool, error) {
	if s.voice == nil {
		return false, nil
	}
	settings, _ := s.store.Snapshot()
	if settings.Voice.ASRProvider != config.VoiceASRProviderParakeet ||
		settings.Voice.ParakeetSource != config.ParakeetSourceApp {
		return false, nil
	}
	return s.stopActiveASRWorker(ctx)
}

func (s *Server) prepareSpeechASRRepair(ctx context.Context) (bool, error) {
	if s.voice == nil {
		return false, nil
	}
	settings, _ := s.store.Snapshot()
	if settings.Voice.ASRProvider != config.VoiceASRProviderLocal {
		return false, nil
	}
	return s.stopActiveASRWorker(ctx)
}

func (s *Server) stopActiveASRWorker(ctx context.Context) (bool, error) {
	worker := s.voice.Worker(voice.RoleASR)
	state := worker.Status().State
	if state != voice.StateRunning && state != voice.StateStarting {
		return false, nil
	}
	stopCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := worker.Stop(stopCtx); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Server) prepareASRUpgradeWorker(ctx context.Context, previous *asrUpgradeSelection) (bool, error) {
	if s.voice == nil {
		return false, nil
	}
	current, _ := s.store.Snapshot()
	if previous != nil && !previous.matches(current.Voice) {
		return false, errASRSelectionChanged
	}
	return s.stopActiveASRWorker(ctx)
}

func (s *Server) restoreAnyASRAfterRollback(ctx context.Context) error {
	if s.voice == nil {
		return nil
	}
	settings, _ := s.store.Snapshot()
	if !settings.Voice.Enabled || settings.Voice.ASRProvider == config.VoiceProviderNone {
		return nil
	}
	loadCtx, cancel := context.WithTimeout(ctx, voiceModelLoadTimeout)
	defer cancel()
	return ensureVoiceWorkerReady(loadCtx, s.voice.Worker(voice.RoleASR))
}

func (s *Server) restoreSpeechASRAfterRepair(ctx context.Context) error {
	if s.voice == nil {
		return nil
	}
	settings, _ := s.store.Snapshot()
	if !settings.Voice.Enabled || settings.Voice.ASRProvider != config.VoiceASRProviderLocal {
		return nil
	}
	loadCtx, cancel := context.WithTimeout(ctx, voiceModelLoadTimeout)
	defer cancel()
	return ensureVoiceWorkerReady(loadCtx, s.voice.Worker(voice.RoleASR))
}

func (s *Server) restoreParakeetAfterRepair(ctx context.Context) error {
	if s.voice == nil {
		return nil
	}
	loadCtx, cancel := context.WithTimeout(ctx, voiceModelLoadTimeout)
	defer cancel()
	return ensureVoiceWorkerReady(loadCtx, s.voice.Worker(voice.RoleASR))
}

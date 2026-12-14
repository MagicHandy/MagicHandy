package httpapi

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

const (
	asrUpgradeActionNone          = "none"
	asrUpgradeActionUpgrade       = "upgrade"
	asrUpgradeActionUpdate        = "update"
	asrUpgradeActionSwitchLighter = "switch_lighter"

	asrUpgradeReasonUpToDate       = "up_to_date"
	asrUpgradeReasonLegacy         = "legacy_upgrade"
	asrUpgradeReasonLocale         = "locale_upgrade"
	asrUpgradeReasonHigherAccuracy = "higher_accuracy_fits"
	asrUpgradeReasonRuntimeUpdate  = "runtime_update"
	asrUpgradeReasonLighterFit     = "budget_recommends_lighter"

	asrInstallStateMissing     = "missing"
	asrInstallStateIncomplete  = "incomplete"
	asrInstallStateVerified    = "verified"
	asrInstallStateUnsupported = "unsupported"

	asrUpgradeUnsupportedPlatform  = "platform"
	asrUpgradeUnsupportedVulkan    = "vulkan_missing"
	asrUpgradeUnsupportedWorker    = "worker_missing"
	asrUpgradeLegacyCurrentModelID = "parakeet_legacy"
	asrUpgradeCacheTTL             = 30 * time.Second
)

// voiceASRBudget captures the estimated host performance and specification
// budget used to decide whether an updating user should upgrade, update,
// switch, or keep their managed local speech recognition model.
type voiceASRBudget struct {
	CPUThreads        int    `json:"cpu_threads"`
	RAMMiB            int    `json:"ram_mib"`
	NVIDIA            bool   `json:"nvidia"`
	GPUName           string `json:"gpu_name,omitempty"`
	AvailableVRAMMiB  int    `json:"available_vram_mib"`
	ChatVRAMMiB       int    `json:"chat_vram_mib"`
	TTSVRAMMiB        int    `json:"tts_vram_mib"`
	DesktopReserveMiB int    `json:"desktop_reserve_mib"`
	SpareVRAMMiB      int    `json:"spare_vram_mib"`
	VRAMKnown         bool   `json:"vram_known"`
	FreeDiskBytes     uint64 `json:"free_disk_bytes"`
	RequiredBytes     uint64 `json:"required_bytes"`
	DownloadBytes     uint64 `json:"download_bytes"`
	EffectiveLanguage string `json:"effective_language"`
	FitsGPU           bool   `json:"fits_gpu"`
	FitsSpec          bool   `json:"fits_spec"`
	DiskChecked       bool   `json:"disk_checked"`
	DiskSufficient    bool   `json:"disk_sufficient"`
}

// voiceASRUpgrade describes the backend-authoritative upgrade/update verdict
// for updating users with a managed local speech recognition provider.
type voiceASRUpgrade struct {
	Checked              bool            `json:"checked"`
	Available            bool            `json:"available"`
	Supported            bool            `json:"supported"`
	InstallState         string          `json:"install_state,omitempty"`
	UnsupportedReason    string          `json:"unsupported_reason,omitempty"`
	ID                   string          `json:"id,omitempty"`
	Action               string          `json:"action,omitempty"`
	Reason               string          `json:"reason,omitempty"`
	CurrentProvider      string          `json:"current_provider,omitempty"`
	CurrentModel         string          `json:"current_model,omitempty"`
	CurrentDevice        string          `json:"current_device,omitempty"`
	RecommendedProvider  string          `json:"recommended_provider,omitempty"`
	RecommendedModel     string          `json:"recommended_model,omitempty"`
	RecommendedModelName string          `json:"recommended_model_name,omitempty"`
	RecommendedDevice    string          `json:"recommended_device,omitempty"`
	TargetDevice         string          `json:"target_device,omitempty"`
	RunnerVersion        string          `json:"runner_version,omitempty"`
	Budget               *voiceASRBudget `json:"budget,omitempty"`
	Busy                 bool            `json:"busy,omitempty"`
	LastActivatedJobID   string          `json:"last_activated_job_id,omitempty"`
	Job                  *setupJob       `json:"job,omitempty"`
}

type voiceASRUpgradeInput struct {
	Settings         config.Settings
	Hardware         map[string]any
	ExecutablePath   string
	DataDir          string
	PlatformWindows  bool
	ChatRequirement  setupRequirement
	FreeDiskBytes    uint64
	HasDiskCheck     bool
	AssetsVerifiedOK *bool // optional test override; nil uses speechAssets.verifyModel
}

type voiceASRUpgradeCache struct {
	mu         sync.Mutex
	generation uint64
	key        string
	expires    time.Time
	value      voiceASRUpgrade
}

func (c *voiceASRUpgradeCache) invalidate() {
	c.mu.Lock()
	c.generation++
	c.key = ""
	c.expires = time.Time{}
	c.mu.Unlock()
}

func managedLocalASRProvider(voice config.VoiceSettings) bool {
	switch voice.ASRProvider {
	case config.VoiceASRProviderLocal:
		return true
	case config.VoiceASRProviderParakeet:
		source := strings.ToLower(strings.TrimSpace(voice.ParakeetSource))
		return source == "" || source == config.ParakeetSourceApp
	default:
		return false
	}
}

func (s *Server) asrModelUpgrade(settings config.Settings, force bool) voiceASRUpgrade {
	if !managedLocalASRProvider(settings.Voice) {
		// Even when the saved provider is unmanaged, keep exposing an active
		// upgrade job so progress and cancellation remain visible.
		return s.attachASRUpgradeJob(voiceASRUpgrade{}, false)
	}
	conv := settings.LLM.ConversationSettings()
	convBaseURL := ""
	if conv.ActiveConnection != nil {
		convBaseURL = conv.ActiveConnection.BaseURL
	}
	key := strings.Join([]string{
		settings.Voice.ASRProvider,
		settings.Voice.ParakeetSource,
		settings.Voice.ASRLocalModel,
		settings.Voice.ASRDevice,
		settings.Voice.ASRLanguage,
		settings.Voice.TTSProvider,
		settings.Voice.TTSDevice,
		settings.UI.Locale,
		conv.Provider,
		convBaseURL,
		conv.Model,
		settings.LLM.Provider,
		settings.LLM.Model,
		strconv.FormatBool(settings.LLM.RetryRefusalLocally),
		settings.LLM.LlamaCPPMode,
		strconv.Itoa(settings.LLM.LlamaCPPContextSize),
		s.voiceExecutable,
		s.voiceDataDir,
	}, "\x00")

	s.voiceASRUpgrades.mu.Lock()
	gen := s.voiceASRUpgrades.generation
	cached := !force && key == s.voiceASRUpgrades.key && time.Now().Before(s.voiceASRUpgrades.expires)
	value := s.voiceASRUpgrades.value
	s.voiceASRUpgrades.mu.Unlock()

	if !cached {
		value = s.computeASRModelUpgrade(settings)
		s.voiceASRUpgrades.mu.Lock()
		if gen == s.voiceASRUpgrades.generation {
			s.voiceASRUpgrades.key = key
			s.voiceASRUpgrades.expires = time.Now().Add(asrUpgradeCacheTTL)
			s.voiceASRUpgrades.value = value
		}
		s.voiceASRUpgrades.mu.Unlock()
	}
	return s.attachASRUpgradeJob(value, true)
}

func (s *Server) computeASRModelUpgrade(settings config.Settings) voiceASRUpgrade {
	var hardware map[string]any
	if s.setup != nil {
		hardware = s.setup.HardwareSnapshot()
	} else {
		hardware = map[string]any{
			"platform":      runtime.GOOS + "/" + runtime.GOARCH,
			"vulkan_loader": detectVulkanLoader(),
			"cpu_threads":   runtime.NumCPU(),
			"ram_mib":       detectSystemRAMMiB(),
		}
	}
	nvidia, _ := hardware["nvidia"].(bool)
	vram := 0
	if text, ok := hardware["vram_mib"].(string); ok {
		vram, _ = strconv.Atoi(text)
	}
	chatReq := s.assessSavedChatForASRBudget(settings, nvidia, vram)
	freeDisk, diskErr := setupAvailableBytes(s.voiceDataDir)
	return inspectVoiceASRUpgrade(voiceASRUpgradeInput{
		Settings:        settings,
		Hardware:        hardware,
		ExecutablePath:  s.voiceExecutable,
		DataDir:         s.voiceDataDir,
		PlatformWindows: runtime.GOOS == "windows" && runtime.GOARCH == "amd64",
		ChatRequirement: chatReq,
		FreeDiskBytes:   freeDisk,
		HasDiskCheck:    diskErr == nil,
	})
}

func (s *Server) attachASRUpgradeJob(upgrade voiceASRUpgrade, managed bool) voiceASRUpgrade {
	if s.setup == nil {
		return upgrade
	}
	job := s.setup.Snapshot()
	if job == nil {
		return upgrade
	}
	active := job.Status == setupJobQueued || job.Status == setupJobRunning
	upgrade.Busy = active
	if job.Kind != "asr_upgrade" {
		return upgrade
	}
	if active {
		job.Output, job.Steps = "", nil
		upgrade.Job = job
		return upgrade
	}
	if !managed {
		return upgrade
	}
	if job.Committed {
		upgrade.LastActivatedJobID = job.ID
	}
	if !shouldAttachTerminalASRUpgradeJob(job, upgrade) {
		return upgrade
	}
	job.Output, job.Steps = "", nil
	upgrade.Job = job
	return upgrade
}

func shouldAttachTerminalASRUpgradeJob(job *setupJob, upgrade voiceASRUpgrade) bool {
	// Suppress stale completed jobs once the recommendation is resolved.
	if job.Status == setupJobComplete && !upgrade.Available {
		return false
	}
	// Keep committed activation failures (e.g., settings switched to
	// speech_local, then worker restoration failed) visible even after
	// upgrade.Available flips false.
	if job.Status == setupJobFailed && job.Committed && (upgrade.CurrentModel == "" || job.Module == upgrade.CurrentModel) {
		return true
	}
	// Attach terminal failures/cancellations only when relevant to the active
	// upgrade offer or current target model.
	if job.Status == setupJobFailed || job.Status == setupJobCancelled {
		matchesID := job.UpgradeID != "" && upgrade.ID != "" && job.UpgradeID == upgrade.ID
		matchesModel := job.UpgradeID == "" && job.Module == upgrade.RecommendedModel
		return upgrade.Available && (matchesID || matchesModel)
	}
	return true
}

func (s *Server) assessSavedChatForASRBudget(settings config.Settings, nvidia bool, vram int) setupRequirement {
	conv := settings.LLM.ConversationSettings()
	if conv.IsHosted() && !settings.LLM.RetryRefusalLocally {
		if conv.Provider == config.LLMProviderCompatible && conv.ActiveConnection != nil && isLoopbackBaseURL(conv.ActiveConnection.BaseURL) {
			return setupRequirement{Status: setupRequirementPartial, Reason: "existing_server"}
		}
		return setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"}
	}
	if settings.LLM.Provider == config.LLMProviderOllama || settings.LLM.LlamaCPPMode == config.LlamaCPPModeExternal {
		return setupRequirement{Status: setupRequirementPartial, Reason: "existing_server"}
	}
	if strings.TrimSpace(settings.LLM.Model) == "" {
		return setupRequirement{Status: setupRequirementUnmet, Reason: "none"}
	}
	if s.models == nil {
		return setupRequirement{Status: setupRequirementPartial, Reason: "model_unknown"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	selected, err := s.models.Model(ctx, settings.LLM.Model)
	if err != nil {
		if errors.Is(err, llm.ErrModelNotFound) {
			return setupRequirement{Status: setupRequirementUnmet, Reason: "none"}
		}
		return setupRequirement{Status: setupRequirementPartial, Reason: "model_unknown"}
	}
	if selected.State != "ready" {
		return setupRequirement{Status: setupRequirementUnmet, Reason: "none"}
	}
	var scratch setupAssessment
	scratch.RuntimeBackend = config.TTSDeviceCPU
	if nvidia {
		scratch.RuntimeBackend = config.TTSDeviceCUDA
	}
	if req, ok := s.assessSelectedSetupChat(ctx, &scratch, settings.LLM, nvidia, vram); ok {
		return req
	}
	return setupRequirement{Status: setupRequirementPartial, Reason: "model_unknown"}
}

func isLoopbackBaseURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func inspectVoiceASRUpgrade(input voiceASRUpgradeInput) voiceASRUpgrade {
	voice := input.Settings.Voice
	if !managedLocalASRProvider(voice) {
		return voiceASRUpgrade{}
	}

	nvidia, _ := input.Hardware["nvidia"].(bool)
	gpuName, _ := input.Hardware["gpu_name"].(string)
	vram := 0
	if text, ok := input.Hardware["vram_mib"].(string); ok {
		vram, _ = strconv.Atoi(text)
	}
	cpuThreads := hardwareInt(input.Hardware, "cpu_threads")
	if cpuThreads <= 0 {
		cpuThreads = runtime.NumCPU()
	}
	ramMiB := hardwareInt(input.Hardware, "ram_mib")
	effectiveLang := effectiveASRLang(setupLocaleFromSettings(input.Settings), voice.ASRLanguage)

	supported, unsupportedReason := speechUpgradeHostSupport(input)
	vramBudget, vramKnown := computeSavedASRVramBudget(input.ChatRequirement, voice, nvidia, vram)

	options := make([]setupASROption, 0, len(localASRModels))
	for _, spec := range localASRModels {
		options = append(options, assessSetupASROption(spec, supported, nvidia, vramBudget.SpareVRAMMiB, effectiveLang, input.DataDir))
	}
	recommended := pickSpecRecommendedASROption(options, cpuThreads, ramMiB)
	recSpec, _ := findLocalASRModel(recommended.Model)

	currentModel, currentDevice := currentASRModelAndDevice(voice)
	currentVerified := verifyCurrentSpeechAssets(input, currentModel)
	installState := classifyASRInstallState(voice, supported, currentVerified, input.DataDir)
	action, reason := classifyASRUpgrade(voice, currentModel, recommended, options, cpuThreads, ramMiB, input.DataDir, currentVerified)

	targetDevice := recommended.Device
	if action == asrUpgradeActionUpdate {
		// Runtime/model refreshes preserve a deliberately selected execution device.
		targetDevice = currentDevice
	}

	plan := planSpeechASRInstall(input.DataDir, recSpec)
	requiredBytes := plan.RequiredBytes
	downloadBytes := plan.DownloadBytes
	if action == asrUpgradeActionUpdate && !currentVerified && downloadBytes == 0 {
		downloadBytes = uint64(speechRunnerZipBytes + speechSileroBytes)
		requiredBytes = downloadBytes + uint64(speechExeBytes+speechDllBytes) + speechInstallSpaceSlack
	}
	diskOK := input.HasDiskCheck && (requiredBytes == 0 || input.FreeDiskBytes >= requiredBytes)
	if !input.HasDiskCheck && requiredBytes == 0 {
		diskOK = true
	}

	budget := &voiceASRBudget{
		CPUThreads:        cpuThreads,
		RAMMiB:            ramMiB,
		NVIDIA:            nvidia,
		GPUName:           gpuName,
		AvailableVRAMMiB:  vramBudget.AvailableVRAMMiB,
		ChatVRAMMiB:       vramBudget.ChatVRAMMiB,
		TTSVRAMMiB:        vramBudget.TTSVRAMMiB,
		DesktopReserveMiB: vramBudget.DesktopReserveMiB,
		SpareVRAMMiB:      vramBudget.SpareVRAMMiB,
		VRAMKnown:         vramKnown,
		FreeDiskBytes:     input.FreeDiskBytes,
		RequiredBytes:     requiredBytes,
		DownloadBytes:     downloadBytes,
		EffectiveLanguage: effectiveLang,
		FitsGPU:           recommended.Device == config.ASRDeviceGPU,
		FitsSpec:          recommended.Model != config.ASRLocalModelCohere2Q4 || cohereMeetsSpecBudget(recommended, cpuThreads, ramMiB),
		DiskChecked:       input.HasDiskCheck,
		DiskSufficient:    diskOK,
	}

	upgrade := voiceASRUpgrade{
		Checked:              true,
		Available:            action != asrUpgradeActionNone,
		Supported:            supported,
		InstallState:         installState,
		UnsupportedReason:    unsupportedReason,
		Action:               action,
		Reason:               reason,
		CurrentProvider:      voice.ASRProvider,
		CurrentModel:         currentModel,
		CurrentDevice:        currentDevice,
		RecommendedProvider:  config.VoiceASRProviderLocal,
		RecommendedModel:     recommended.Model,
		RecommendedModelName: recommended.Name,
		RecommendedDevice:    recommended.Device,
		TargetDevice:         targetDevice,
		RunnerVersion:        speechRunnerVersion,
		Budget:               budget,
	}
	if upgrade.Available {
		upgrade.ID = buildASRUpgradeID(upgrade, recSpec.SHA256)
	}
	return upgrade
}

func verifyCurrentSpeechAssets(input voiceASRUpgradeInput, currentModel string) bool {
	if input.AssetsVerifiedOK != nil {
		return *input.AssetsVerifiedOK
	}
	if input.Settings.Voice.ASRProvider != config.VoiceASRProviderLocal {
		return false
	}
	return speechAssets.verifyModel(input.DataDir, currentModel).AllOK()
}

func classifyASRInstallState(voice config.VoiceSettings, supported, currentVerified bool, dataDir string) string {
	if !supported {
		return asrInstallStateUnsupported
	}
	if voice.ASRProvider == config.VoiceASRProviderParakeet {
		serverPath, modelPath := parakeetAppPaths(dataDir)
		if isRegularFile(serverPath) && isRegularFile(modelPath) {
			return asrInstallStateVerified
		}
		if isRegularFile(serverPath) || isRegularFile(modelPath) {
			return asrInstallStateIncomplete
		}
		return asrInstallStateMissing
	}
	if currentVerified {
		return asrInstallStateVerified
	}
	if hasExistingSpeechAssets(dataDir) {
		return asrInstallStateIncomplete
	}
	return asrInstallStateMissing
}

func speechUpgradeHostSupport(input voiceASRUpgradeInput) (bool, string) {
	if !input.PlatformWindows {
		return false, asrUpgradeUnsupportedPlatform
	}
	vulkanAvailable := true
	if flag, ok := input.Hardware["vulkan_loader"].(bool); ok {
		vulkanAvailable = flag
	}
	if !vulkanAvailable {
		return false, asrUpgradeUnsupportedVulkan
	}
	if input.ExecutablePath != "" {
		worker := resolveWorkerBinary("", input.ExecutablePath, input.DataDir, "voice-parakeet-worker")
		if !isRegularFile(worker) {
			return false, asrUpgradeUnsupportedWorker
		}
	}
	return true, ""
}

func computeSavedASRVramBudget(chat setupRequirement, voice config.VoiceSettings, nvidia bool, vramMiB int) (setupASRVramBudget, bool) {
	budget := setupASRVramBudget{
		AvailableVRAMMiB:  vramMiB,
		DesktopReserveMiB: setupDesktopVRAMMiB,
	}
	if !nvidia || vramMiB <= 0 {
		return budget, false
	}
	if chat.Reason == "model_unknown" || chat.Reason == "existing_server" || chat.Reason == "vram_unknown" {
		return budget, false
	}
	if chat.Status != setupRequirementUnmet {
		budget.ChatVRAMMiB = chat.VRAMMiB
	}
	switch voice.TTSProvider {
	case config.VoiceTTSProviderFasterQwen:
		budget.TTSVRAMMiB = setupQwenVRAMMiB
	case config.VoiceTTSProviderChatterbox:
		if strings.ToLower(strings.TrimSpace(voice.TTSDevice)) != config.TTSDeviceCPU {
			budget.TTSVRAMMiB = setupChatterboxVRAMMiB
		}
	}
	used := budget.DesktopReserveMiB + budget.ChatVRAMMiB + budget.TTSVRAMMiB
	if diff := vramMiB - used; diff > 0 {
		budget.SpareVRAMMiB = diff
	}
	return budget, true
}

func currentASRModelAndDevice(voice config.VoiceSettings) (string, string) {
	if voice.ASRProvider == config.VoiceASRProviderParakeet {
		return asrUpgradeLegacyCurrentModelID, config.ASRDeviceCPU
	}
	model := strings.ToLower(strings.TrimSpace(voice.ASRLocalModel))
	if model == "" {
		model = config.DefaultASRLocalModel
	}
	device := strings.ToLower(strings.TrimSpace(voice.ASRDevice))
	if device == "" {
		device = config.ASRDeviceAuto
	}
	return model, device
}

func classifyASRUpgrade(
	voice config.VoiceSettings,
	currentModel string,
	recommended setupASROption,
	options []setupASROption,
	cpuThreads, ramMiB int,
	dataDir string,
	currentVerified bool,
) (action string, reason string) {
	if voice.ASRProvider == config.VoiceASRProviderParakeet {
		return asrUpgradeActionUpgrade, asrUpgradeReasonLegacy
	}
	if currentModel == config.ASRLocalModelParakeetV3Q8 && recommended.Model == config.ASRLocalModelCohere2Q4 {
		parakeetOpt, hasParakeet := findOptionByModel(options, config.ASRLocalModelParakeetV3Q8)
		if hasParakeet && parakeetOpt.Requirement.Reason == "locale_unsupported" {
			return asrUpgradeActionUpgrade, asrUpgradeReasonLocale
		}
		return asrUpgradeActionUpgrade, asrUpgradeReasonHigherAccuracy
	}
	if currentModel == config.ASRLocalModelCohere2Q4 && recommended.Model == config.ASRLocalModelParakeetV3Q8 {
		cohereOpt, hasCohere := findOptionByModel(options, config.ASRLocalModelCohere2Q4)
		if hasCohere && !cohereMeetsSpecBudget(cohereOpt, cpuThreads, ramMiB) {
			return asrUpgradeActionSwitchLighter, asrUpgradeReasonLighterFit
		}
	}
	// Already on the recommended speech_local model: offer an update/repair
	// when existing files on disk do not match current verified digests.
	if hasExistingSpeechAssets(dataDir) && !currentVerified {
		return asrUpgradeActionUpdate, asrUpgradeReasonRuntimeUpdate
	}
	return asrUpgradeActionNone, asrUpgradeReasonUpToDate
}

func hasExistingSpeechAssets(dataDir string) bool {
	root := speechASRRoot(dataDir)
	if root == "" {
		return false
	}
	exe, dll, vad := speechRunnerPaths(dataDir)
	for _, candidate := range []string{exe, dll, vad} {
		if info, err := os.Lstat(candidate); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "models"))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".gguf") {
			return true
		}
	}
	return false
}

func buildASRUpgradeID(upgrade voiceASRUpgrade, modelSHA string) string {
	digest := sha256.New()
	_, _ = fmt.Fprintf(
		digest,
		"%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s",
		upgrade.CurrentProvider,
		upgrade.CurrentModel,
		upgrade.CurrentDevice,
		upgrade.RecommendedModel,
		upgrade.TargetDevice,
		upgrade.Action,
		upgrade.Reason,
		speechRunnerVersion,
		speechExeSHA,
		speechDllSHA,
		speechSileroSHA,
		modelSHA,
	)
	return fmt.Sprintf("%x", digest.Sum(nil))
}

func (m *setupManager) StartASRUpgrade(previous config.VoiceSettings, modelID, device, upgradeID string) (setupJob, error) {
	spec, normalized, err := m.validateASRInstall(setupASRInstallRequest{
		Model:  modelID,
		Device: device,
	})
	if err != nil {
		return setupJob{}, err
	}
	selection := snapshotASRSelection(previous)
	normalized.activate = true
	normalized.enable = false
	normalized.upgradeFrom = &selection
	normalized.upgradeID = upgradeID
	job, err := m.startJob("asr_upgrade", spec.ID, normalized.Device, spec.Name+" upgrade queued.", func(ctx context.Context, id string) {
		m.setJobUpgradeID(id, upgradeID)
		err := m.installSpeechASR(ctx, id, spec, normalized)
		m.finishJob(ctx, id, err, spec.Name+" upgrade")
	})
	if err == nil {
		job.UpgradeID = upgradeID
	}
	return job, err
}

func (s *Server) handleASRModelUpgrade(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request struct {
		UpdateID string `json:"update_id"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	settings, _ := s.store.Snapshot()
	upgrade := s.asrModelUpgrade(settings, true)
	if !upgrade.Available || !upgrade.Supported || request.UpdateID == "" || request.UpdateID != upgrade.ID {
		writeError(w, http.StatusConflict, errors.New("the speech model upgrade changed or is unavailable; refresh Voice settings"))
		return
	}
	if upgrade.Budget != nil && !upgrade.Budget.DiskSufficient {
		if !upgrade.Budget.DiskChecked {
			writeError(w, http.StatusConflict, errors.New("could not check free disk space for the speech model upgrade; verify storage permissions and try again"))
			return
		}
		writeError(w, http.StatusConflict, fmt.Errorf(
			"not enough free space for %s: %d MiB available, about %d MiB still required",
			upgrade.RecommendedModelName, upgrade.Budget.FreeDiskBytes/(1<<20), upgrade.Budget.RequiredBytes/(1<<20),
		))
		return
	}
	device := upgrade.TargetDevice
	if device == "" {
		device = upgrade.RecommendedDevice
	}
	job, err := s.setup.StartASRUpgrade(settings.Voice, upgrade.RecommendedModel, device, upgrade.ID)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installation": job})
}

func (s *Server) handleASRModelUpgradeCancel(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request struct {
		JobID string `json:"job_id"`
	}
	if err := decodeJSON(r, &request); err != nil || request.JobID == "" {
		writeError(w, http.StatusBadRequest, errors.New("a speech model upgrade job ID is required"))
		return
	}
	if snapshot := s.setup.Snapshot(); snapshot == nil || snapshot.Kind != "asr_upgrade" {
		writeError(w, http.StatusConflict, errors.New("no speech model upgrade is running"))
		return
	}
	job, err := s.setup.Cancel(request.JobID)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"installation": job})
}

package httpapi

import (
	"runtime"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/llm"
)

const (
	// Hosts with at least 8 logical threads and 12 GiB RAM comfortably run
	// Cohere Transcribe 2.0 Q4_K on CPU when GPU VRAM is reserved for local
	// LLM + TTS. Smaller machines default to Parakeet v3 Q8.
	setupASRCohereMinCPUThreads = 8
	setupASRCohereMinRAMMiB     = 12 * 1024
)

type setupASROption struct {
	Model                 string           `json:"model"`
	Name                  string           `json:"name"`
	Summary               string           `json:"summary"`
	Device                string           `json:"device"` // gpu or cpu
	Installed             bool             `json:"installed"`
	DownloadSize          string           `json:"download_size"`
	DownloadBytes         uint64           `json:"download_bytes"`
	License               string           `json:"license"`
	ModelLicense          string           `json:"model_license"`
	VRAMMiB               int              `json:"vram_mib"`
	RAMMiB                int              `json:"ram_mib"`
	SupportsCJK           bool             `json:"supports_cjk"`
	SupportedAppLanguages []string         `json:"supported_app_languages"`
	Requirement           setupRequirement `json:"requirement"`
}

type setupASRVramBudget struct {
	AvailableVRAMMiB  int `json:"available_vram_mib"`
	ChatVRAMMiB       int `json:"chat_vram_mib"`
	TTSVRAMMiB        int `json:"tts_vram_mib"`
	DesktopReserveMiB int `json:"desktop_reserve_mib"`
	SpareVRAMMiB      int `json:"spare_vram_mib"`
}

// setupAssessmentOverrides carries optional in-progress wizard choices from
// GET /api/setup query parameters so backend VRAM/locale assessment stays
// accurate before the user clicks Continue.
type setupAssessmentOverrides struct {
	ChatMode    string // "", "local", "hosted", "skip"
	ChatModelID string // optional catalog model ID selected in Custom Setup
	LocalBackup bool   // hosted chat with local backup model
	VoiceModule string // "", "none", "faster-qwen3-tts", "chatterbox", "external"
	VoiceDevice string // "", "cpu", "cuda"
}

func hardwareInt(hardware map[string]any, key string) int {
	switch value := hardware[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

func effectiveASRLang(locale, override string) string {
	override = strings.ToLower(strings.TrimSpace(override))
	if override != "" && override != config.ASRLanguageAuto {
		return override
	}
	return config.LocaleToASRLanguage(locale)
}

// assessSetupASR evaluates both curated local speech.cpp models (Cohere
// Transcribe 2.0 Q4_K and Parakeet v3 Q8_0) against the machine's spare GPU
// VRAM (after selected chat LLM + selected TTS + desktop reserve), CPU cores,
// system RAM, and selected locale.
func assessSetupASR(
	chat setupRequirement,
	voiceOutput setupVoiceOption,
	hardware map[string]any,
	available bool,
	nvidia bool,
	vramMiB int,
	locale string,
	savedModel string,
	asrLangOverride string,
	overrides setupAssessmentOverrides,
	dataDir string,
) (modelID string, device string, options []setupASROption, summary setupRequirement, budget setupASRVramBudget) {
	cpuThreads := hardwareInt(hardware, "cpu_threads")
	if cpuThreads <= 0 {
		cpuThreads = runtime.NumCPU()
	}
	ramMiB := hardwareInt(hardware, "ram_mib")
	effectiveLang := effectiveASRLang(locale, asrLangOverride)

	budget = computeASRVramBudget(chat, voiceOutput, nvidia, vramMiB, overrides)

	options = make([]setupASROption, 0, len(localASRModels))
	for _, spec := range localASRModels {
		options = append(options, assessSetupASROption(spec, available, nvidia, budget.SpareVRAMMiB, effectiveLang, dataDir))
	}
	recommended := pickRecommendedASROption(options, cpuThreads, ramMiB, savedModel)
	return recommended.Model, recommended.Device, options, recommended.Requirement, budget
}

func computeASRVramBudget(
	chat setupRequirement,
	voiceOutput setupVoiceOption,
	nvidia bool,
	vramMiB int,
	overrides setupAssessmentOverrides,
) setupASRVramBudget {
	budget := setupASRVramBudget{
		AvailableVRAMMiB:  vramMiB,
		DesktopReserveMiB: setupDesktopVRAMMiB,
	}
	if !nvidia || vramMiB <= 0 {
		return budget
	}
	chatMode := strings.ToLower(strings.TrimSpace(overrides.ChatMode))
	switch {
	case chatMode == "skip" || (chatMode == "hosted" && !overrides.LocalBackup):
		budget.ChatVRAMMiB = 0
	case overrides.ChatModelID != "":
		if catalogVRAM, ok := catalogModelVRAMMiB(overrides.ChatModelID); ok {
			budget.ChatVRAMMiB = catalogVRAM
		} else {
			return budget
		}
	default:
		// An unmeasured local model or an external local Ollama/llama.cpp server
		// has unknown GPU usage; treat spare VRAM conservatively as 0 (CPU).
		if chat.Reason == "model_unknown" || chat.Reason == "existing_server" {
			return budget
		}
		if chat.Status != setupRequirementUnmet {
			budget.ChatVRAMMiB = chat.VRAMMiB
		}
	}

	voiceModule := strings.ToLower(strings.TrimSpace(overrides.VoiceModule))
	voiceDevice := strings.ToLower(strings.TrimSpace(overrides.VoiceDevice))
	switch voiceModule {
	case "none", "external":
		budget.TTSVRAMMiB = 0
	case "faster-qwen3-tts", "chatterbox":
		if voiceDevice == "" || voiceDevice == config.TTSDeviceCUDA {
			budget.TTSVRAMMiB = ttsModuleVRAMMiB(voiceModule)
		}
	default:
		if voiceOutput.Device == config.TTSDeviceCUDA {
			budget.TTSVRAMMiB = voiceOutput.Memory.VoiceVRAMMiB
		}
	}

	used := budget.DesktopReserveMiB + budget.ChatVRAMMiB + budget.TTSVRAMMiB
	if diff := vramMiB - used; diff > 0 {
		budget.SpareVRAMMiB = diff
	}
	return budget
}

func catalogModelVRAMMiB(modelID string) (int, bool) {
	modelID = strings.TrimSpace(modelID)
	for _, model := range llm.CatalogModels() {
		if strings.EqualFold(model.ID, modelID) {
			return model.VRAMMiB, true
		}
	}
	return 0, false
}

func ttsModuleVRAMMiB(module string) int {
	switch module {
	case "faster-qwen3-tts", config.VoiceTTSProviderFasterQwen:
		return setupQwenVRAMMiB
	case "chatterbox", config.VoiceTTSProviderChatterbox:
		return setupChatterboxVRAMMiB
	default:
		return 0
	}
}

func assessSetupASROption(
	spec localASRModelSpec,
	available, nvidia bool,
	spareVRAM int,
	effectiveLang string,
	dataDir string,
) setupASROption {
	installed := speechModelInstalled(dataDir, spec.ID)
	langSupported := spec.supportsAppLanguage(effectiveLang)
	optDevice := config.ASRDeviceCPU
	if nvidia && spareVRAM >= spec.VRAMMiB {
		optDevice = config.ASRDeviceGPU
	}
	downloadRemaining := speechModelDownloadRemainingBytes(dataDir, spec)
	var req setupRequirement
	switch {
	case !available:
		req = setupRequirement{Status: setupRequirementUnmet, Reason: "unavailable"}
	case !langSupported:
		req = setupRequirement{
			Status: setupRequirementPartial,
			Reason: "locale_unsupported",
			Bytes:  speechModelRemainingBytes(dataDir, spec),
		}
	case installed:
		req = setupRequirement{Status: setupRequirementMet, Reason: "installed"}
	case optDevice == config.ASRDeviceGPU:
		req = setupRequirement{
			Status:  setupRequirementMet,
			Reason:  "gpu",
			Bytes:   speechModelRemainingBytes(dataDir, spec),
			VRAMMiB: spec.VRAMMiB,
		}
	default:
		req = setupRequirement{
			Status: setupRequirementMet,
			Reason: "cpu",
			Bytes:  speechModelRemainingBytes(dataDir, spec),
		}
	}
	return setupASROption{
		Model:                 spec.ID,
		Name:                  spec.Name,
		Summary:               spec.Summary,
		Device:                optDevice,
		Installed:             installed,
		DownloadSize:          spec.DownloadSize,
		DownloadBytes:         downloadRemaining,
		License:               spec.RunnerLicense,
		ModelLicense:          spec.ModelLicense,
		VRAMMiB:               spec.VRAMMiB,
		RAMMiB:                spec.RAMMiB,
		SupportsCJK:           spec.SupportsCJK,
		SupportedAppLanguages: append([]string(nil), spec.SupportedAppLanguages...),
		Requirement:           req,
	}
}

func findOptionByModel(options []setupASROption, modelID string) (setupASROption, bool) {
	for _, opt := range options {
		if opt.Model == modelID {
			return opt, true
		}
	}
	return setupASROption{}, false
}

func cohereMeetsSpecBudget(cohere setupASROption, cpuThreads, ramMiB int) bool {
	if cohere.Device == config.ASRDeviceGPU {
		return true
	}
	return cpuThreads >= setupASRCohereMinCPUThreads && ramMiB >= setupASRCohereMinRAMMiB
}

// pickSpecRecommendedASROption selects the best speech.cpp model purely from
// hardware specifications, VRAM budget, and language support (ignoring any
// previously saved or installed legacy model).
func pickSpecRecommendedASROption(options []setupASROption, cpuThreads, ramMiB int) setupASROption {
	if len(options) == 0 {
		return setupASROption{}
	}
	cohere, hasCohere := findOptionByModel(options, config.ASRLocalModelCohere2Q4)
	parakeet, hasParakeet := findOptionByModel(options, config.ASRLocalModelParakeetV3Q8)
	if !hasCohere {
		cohere = options[0]
	}

	// 1. Unsupported language on Parakeet (Japanese/Chinese) -> Cohere is mandatory.
	// 2. Spare Vulkan VRAM >= 1536 MiB -> Cohere on GPU.
	// 3. Modern CPU (>= 8 threads and >= 12 GiB RAM, or unknown RAM) -> Cohere on CPU.
	// 4. Constrained CPU/RAM -> Parakeet v3 (faster/lighter).
	if hasParakeet && parakeet.Requirement.Reason != "locale_unsupported" && !cohereMeetsSpecBudget(cohere, cpuThreads, ramMiB) {
		return parakeet
	}
	return cohere
}

func pickRecommendedASROption(options []setupASROption, cpuThreads, ramMiB int, savedModel string) setupASROption {
	if len(options) == 0 {
		return setupASROption{}
	}
	// If the user's saved model is installed and compatible with the language, preserve it.
	if savedOpt, ok := findOptionByModel(options, savedModel); ok && savedOpt.Installed && savedOpt.Requirement.Reason != "locale_unsupported" {
		return savedOpt
	}
	// If only one curated model is already installed and compatible, prefer it.
	for _, opt := range options {
		if opt.Installed && opt.Requirement.Reason != "locale_unsupported" {
			return opt
		}
	}
	return pickSpecRecommendedASROption(options, cpuThreads, ramMiB)
}

// setupLocaleFromSettings follows the app UI locale directly, matching the
// "Follow app language" speech language policy in Settings > Voice.
func setupLocaleFromSettings(settings config.Settings) string {
	locale := strings.TrimSpace(settings.UI.Locale)
	if locale == "" {
		return config.LocaleEnglish
	}
	return locale
}

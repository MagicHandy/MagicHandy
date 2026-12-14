package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

type asrUpgradeBudgetCase struct {
	name            string
	voice           config.VoiceSettings
	locale          string
	hardware        map[string]any
	chat            setupRequirement
	seedSpeechModel string
	assetsVerified  bool
	freeDiskBytes   uint64
	hasDiskCheck    bool
	wantChecked     bool
	wantAvailable   bool
	wantSupported   bool
	wantUnsupported string
	wantAction      string
	wantReason      string
	wantModel       string
	wantDevice      string
	wantDiskOK      bool
}

var asrUpgradeBudgetCases = []asrUpgradeBudgetCase{
	{
		name:        "ignores none provider",
		voice:       config.VoiceSettings{ASRProvider: config.VoiceProviderNone},
		hardware:    map[string]any{"nvidia": true, "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 16, "ram_mib": 32768},
		chat:        setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		wantChecked: false,
	},
	{
		name:        "ignores custom local parakeet",
		voice:       config.VoiceSettings{ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceCustom},
		hardware:    map[string]any{"nvidia": true, "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 16, "ram_mib": 32768},
		chat:        setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		wantChecked: false,
	},
	{
		name:          "legacy parakeet on 16GB GPU with hosted LLM upgrades to Cohere GPU",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceApp},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": true, "gpu_name": "RTX 5070 Ti", "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 24, "ram_mib": 32768},
		chat:          setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		freeDiskBytes: 10 << 30,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonLegacy,
		wantModel:     config.ASRLocalModelCohere2Q4,
		wantDevice:    config.ASRDeviceGPU,
		wantDiskOK:    true,
	},
	{
		name: "legacy parakeet on 12GB GPU with 6GB LLM and Qwen GPU TTS uses Cohere CPU on modern CPU",
		voice: config.VoiceSettings{
			ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceApp,
			TTSProvider: config.VoiceTTSProviderFasterQwen, TTSDevice: config.TTSDeviceCUDA,
		},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": true, "vram_mib": "12288", "vulkan_loader": true, "cpu_threads": 16, "ram_mib": 32768},
		chat:          setupRequirement{Status: setupRequirementMet, Reason: "gpu_fits", VRAMMiB: 6144},
		freeDiskBytes: 10 << 30,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonLegacy,
		wantModel:     config.ASRLocalModelCohere2Q4,
		wantDevice:    config.ASRDeviceCPU,
		wantDiskOK:    true,
	},
	{
		name:          "legacy parakeet on constrained CPU upgrades to Parakeet v3 CPU",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceApp},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": false, "vulkan_loader": true, "cpu_threads": 4, "ram_mib": 8192},
		chat:          setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		freeDiskBytes: 10 << 30,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonLegacy,
		wantModel:     config.ASRLocalModelParakeetV3Q8,
		wantDevice:    config.ASRDeviceCPU,
		wantDiskOK:    true,
	},
	{
		name:          "speech_local parakeet v3 in Japanese upgrades to Cohere for locale support",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderLocal, ASRLocalModel: config.ASRLocalModelParakeetV3Q8, ASRDevice: config.ASRDeviceCPU},
		locale:        config.LocaleJapanese,
		hardware:      map[string]any{"nvidia": false, "vulkan_loader": true, "cpu_threads": 4, "ram_mib": 8192},
		chat:          setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		freeDiskBytes: 10 << 30,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonLocale,
		wantModel:     config.ASRLocalModelCohere2Q4,
		wantDevice:    config.ASRDeviceCPU,
		wantDiskOK:    true,
	},
	{
		name:          "speech_local parakeet v3 on capable host offers upgrade to Cohere",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderLocal, ASRLocalModel: config.ASRLocalModelParakeetV3Q8, ASRDevice: config.ASRDeviceCPU},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": true, "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 16, "ram_mib": 32768},
		chat:          setupRequirement{Status: setupRequirementPartial, Reason: "existing_server"},
		freeDiskBytes: 10 << 30,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonHigherAccuracy,
		wantModel:     config.ASRLocalModelCohere2Q4,
		wantDevice:    config.ASRDeviceCPU,
		wantDiskOK:    true,
	},
	{
		name:          "speech_local cohere on constrained European host recommends lighter Parakeet v3",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderLocal, ASRLocalModel: config.ASRLocalModelCohere2Q4, ASRDevice: config.ASRDeviceCPU},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": false, "vulkan_loader": true, "cpu_threads": 4, "ram_mib": 8192},
		chat:          setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		freeDiskBytes: 10 << 30,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionSwitchLighter,
		wantReason:    asrUpgradeReasonLighterFit,
		wantModel:     config.ASRLocalModelParakeetV3Q8,
		wantDevice:    config.ASRDeviceCPU,
		wantDiskOK:    true,
	},
	{
		name:          "legacy parakeet with unknown RAM defaults conservatively to Parakeet v3 CPU",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceApp},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": false, "vulkan_loader": true, "cpu_threads": 16, "ram_mib": 0},
		chat:          setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		freeDiskBytes: 10 << 30,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonLegacy,
		wantModel:     config.ASRLocalModelParakeetV3Q8,
		wantDevice:    config.ASRDeviceCPU,
		wantDiskOK:    true,
	},
	{
		name:            "speech_local cohere with outdated runner digest offers runtime update and preserves CPU device",
		voice:           config.VoiceSettings{ASRProvider: config.VoiceASRProviderLocal, ASRLocalModel: config.ASRLocalModelCohere2Q4, ASRDevice: config.ASRDeviceCPU},
		locale:          config.LocaleEnglish,
		hardware:        map[string]any{"nvidia": true, "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 24, "ram_mib": 32768},
		chat:            setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		seedSpeechModel: config.ASRLocalModelCohere2Q4,
		assetsVerified:  false,
		freeDiskBytes:   10 << 30,
		hasDiskCheck:    true,
		wantChecked:     true,
		wantAvailable:   true,
		wantSupported:   true,
		wantAction:      asrUpgradeActionUpdate,
		wantReason:      asrUpgradeReasonRuntimeUpdate,
		wantModel:       config.ASRLocalModelCohere2Q4,
		wantDevice:      config.ASRDeviceGPU,
		wantDiskOK:      true,
	},
	{
		name:            "speech_local cohere verified and within budget is up to date",
		voice:           config.VoiceSettings{ASRProvider: config.VoiceASRProviderLocal, ASRLocalModel: config.ASRLocalModelCohere2Q4, ASRDevice: config.ASRDeviceAuto},
		locale:          config.LocaleEnglish,
		hardware:        map[string]any{"nvidia": true, "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 24, "ram_mib": 32768},
		chat:            setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		seedSpeechModel: config.ASRLocalModelCohere2Q4,
		assetsVerified:  true,
		wantChecked:     true,
		wantAvailable:   false,
		wantSupported:   true,
		wantAction:      asrUpgradeActionNone,
		wantReason:      asrUpgradeReasonUpToDate,
		wantModel:       config.ASRLocalModelCohere2Q4,
		wantDevice:      config.ASRDeviceGPU,
		wantDiskOK:      true,
	},
	{
		name:            "missing Vulkan loader marks upgrade unsupported",
		voice:           config.VoiceSettings{ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceApp},
		locale:          config.LocaleEnglish,
		hardware:        map[string]any{"nvidia": false, "vulkan_loader": false, "cpu_threads": 16, "ram_mib": 32768},
		chat:            setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		freeDiskBytes:   10 << 30,
		hasDiskCheck:    true,
		wantChecked:     true,
		wantAvailable:   true,
		wantSupported:   false,
		wantUnsupported: asrUpgradeUnsupportedVulkan,
		wantAction:      asrUpgradeActionUpgrade,
		wantReason:      asrUpgradeReasonLegacy,
		wantModel:       config.ASRLocalModelCohere2Q4,
		wantDevice:      config.ASRDeviceCPU,
		wantDiskOK:      true,
	},
	{
		name:          "unknown free disk space is not reported as sufficient",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceApp},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": true, "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 24, "ram_mib": 32768},
		chat:          setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		hasDiskCheck:  false,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonLegacy,
		wantModel:     config.ASRLocalModelCohere2Q4,
		wantDevice:    config.ASRDeviceGPU,
		wantDiskOK:    false,
	},
	{
		name:          "low disk space flags disk_sufficient false",
		voice:         config.VoiceSettings{ASRProvider: config.VoiceASRProviderParakeet, ParakeetSource: config.ParakeetSourceApp},
		locale:        config.LocaleEnglish,
		hardware:      map[string]any{"nvidia": true, "vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 24, "ram_mib": 32768},
		chat:          setupRequirement{Status: setupRequirementUnmet, Reason: "hosted"},
		freeDiskBytes: 200 << 20,
		hasDiskCheck:  true,
		wantChecked:   true,
		wantAvailable: true,
		wantSupported: true,
		wantAction:    asrUpgradeActionUpgrade,
		wantReason:    asrUpgradeReasonLegacy,
		wantModel:     config.ASRLocalModelCohere2Q4,
		wantDevice:    config.ASRDeviceGPU,
		wantDiskOK:    false,
	},
}

func TestInspectVoiceASRUpgradeBudgetScenarios(t *testing.T) {
	t.Parallel()
	for _, tc := range asrUpgradeBudgetCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dataDir := t.TempDir()
			if tc.seedSpeechModel != "" {
				seedExactSizeSpeechFiles(t, dataDir, tc.seedSpeechModel)
			}
			settings := config.DefaultSettings()
			settings.Voice = tc.voice
			if tc.locale != "" {
				settings.UI.Locale = tc.locale
			}
			verifiedOverride := tc.assetsVerified
			if tc.seedSpeechModel != "" && tc.assetsVerified {
				root := speechASRRoot(dataDir)
				spec, _ := findLocalASRModel(tc.seedSpeechModel)
				exe, dll, vad := speechRunnerPaths(dataDir)
				speechAssets.recordVerified(root, exe, speechExeSHA, speechExeBytes)
				speechAssets.recordVerified(root, dll, speechDllSHA, speechDllBytes)
				speechAssets.recordVerified(root, vad, speechSileroSHA, speechSileroBytes)
				speechAssets.recordVerified(root, speechModelFilePath(dataDir, spec), spec.SHA256, spec.SizeBytes)
			}
			got := inspectVoiceASRUpgrade(voiceASRUpgradeInput{
				Settings:         settings,
				Hardware:         tc.hardware,
				DataDir:          dataDir,
				PlatformWindows:  true,
				ChatRequirement:  tc.chat,
				FreeDiskBytes:    tc.freeDiskBytes,
				HasDiskCheck:     tc.hasDiskCheck,
				AssetsVerifiedOK: &verifiedOverride,
			})
			assertASRUpgradeCase(t, got, tc)
			if tc.wantAction == asrUpgradeActionUpdate && got.TargetDevice != tc.voice.ASRDevice {
				t.Fatalf("runtime update changed target device to %q, want preserved %q", got.TargetDevice, tc.voice.ASRDevice)
			}
		})
	}
}

func assertASRUpgradeCase(t *testing.T, got voiceASRUpgrade, tc asrUpgradeBudgetCase) {
	t.Helper()
	if got.Checked != tc.wantChecked {
		t.Fatalf("checked = %v, want %v (%+v)", got.Checked, tc.wantChecked, got)
	}
	if !tc.wantChecked {
		return
	}
	if got.Available != tc.wantAvailable || got.Supported != tc.wantSupported {
		t.Fatalf("available/supported = %v/%v, want %v/%v (reason=%q)", got.Available, got.Supported, tc.wantAvailable, tc.wantSupported, got.UnsupportedReason)
	}
	if tc.wantUnsupported != "" && got.UnsupportedReason != tc.wantUnsupported {
		t.Fatalf("unsupported_reason = %q, want %q", got.UnsupportedReason, tc.wantUnsupported)
	}
	if got.Action != tc.wantAction || got.Reason != tc.wantReason {
		t.Fatalf("action/reason = %q/%q, want %q/%q", got.Action, got.Reason, tc.wantAction, tc.wantReason)
	}
	if got.RecommendedModel != tc.wantModel || got.RecommendedDevice != tc.wantDevice {
		t.Fatalf("recommended = %s/%s, want %s/%s", got.RecommendedModel, got.RecommendedDevice, tc.wantModel, tc.wantDevice)
	}
	if got.Budget == nil || got.Budget.DiskSufficient != tc.wantDiskOK {
		t.Fatalf("budget.DiskSufficient = %+v, want %v", got.Budget, tc.wantDiskOK)
	}
	if got.Available && got.ID == "" {
		t.Fatalf("expected non-empty deterministic update ID when upgrade is available")
	}
}

func writeSizedTestFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	file, err := os.Create(path) // #nosec G304 -- test writes into t.TempDir().
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	if err := file.Truncate(size); err != nil {
		_ = file.Close()
		t.Fatalf("truncate %s: %v", path, err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

func seedExactSizeSpeechFiles(t *testing.T, dataDir, modelID string) {
	t.Helper()
	spec, ok := findLocalASRModel(modelID)
	if !ok {
		t.Fatalf("unknown model %q", modelID)
	}
	exe, dll, vad := speechRunnerPaths(dataDir)
	writeSizedTestFile(t, exe, speechExeBytes)
	writeSizedTestFile(t, dll, speechDllBytes)
	writeSizedTestFile(t, vad, speechSileroBytes)
	writeSizedTestFile(t, speechModelFilePath(dataDir, spec), spec.SizeBytes)
}

func setASRUpgradeTestHardware(server *Server, hardware map[string]any) {
	server.setup.hardwareOnce.Do(func() {})
	server.setup.hardwareMu.Lock()
	server.setup.hardware = hardware
	server.setup.hardwareMu.Unlock()
	server.setup.checkVulkanLoader = func() bool { return true }
	server.setup.executablePath = ""
	server.voiceExecutable = ""
}

func stubSpeechUpgradeInstallers(t *testing.T, server *Server) {
	t.Helper()
	server.setup.downloadSpeechAsset = func(_ context.Context, _ string, asset parakeetDownloadAsset) error {
		writeSizedTestFile(t, asset.destination, asset.expectedBytes)
		return nil
	}
	server.setup.extractSpeechRunner = func(_, runnerDir string) error {
		writeSizedTestFile(t, filepath.Join(runnerDir, "speech.exe"), speechExeBytes)
		writeSizedTestFile(t, filepath.Join(runnerDir, "speech.dll"), speechDllBytes)
		return nil
	}
}

func waitForSetupJobStatus(t *testing.T, server *Server, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job := server.setup.Snapshot()
		if job != nil && job.Status == want {
			return
		}
		if job != nil && want == setupJobComplete && job.Status == setupJobFailed {
			t.Fatalf("upgrade job failed: %s", job.Message)
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("setup job did not reach %q: %+v", want, server.setup.Snapshot())
}

func fetchVoiceASRUpgrade(t *testing.T, server *Server) *voiceASRUpgrade {
	t.Helper()
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/voice/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("voice status %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Voice struct {
			Modules struct {
				SpeechLocal struct {
					Upgrade *voiceASRUpgrade `json:"upgrade"`
				} `json:"speech_local"`
			} `json:"modules"`
		} `json:"voice"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode voice status: %v", err)
	}
	return payload.Voice.Modules.SpeechLocal.Upgrade
}

func TestASRModelUpgradeHTTPFlowAndGuardrails(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("managed speech.cpp upgrade tests run on windows/amd64")
	}

	server := newTestServer(t)
	setASRUpgradeTestHardware(server, map[string]any{
		"platform": "windows/amd64", "nvidia": true, "gpu_name": "RTX 5070 Ti",
		"vram_mib": "16384", "vulkan_loader": true, "cpu_threads": 24, "ram_mib": 32768,
	})
	stubSpeechUpgradeInstallers(t, server)

	_, _, err := server.store.Update(func(current config.Settings) (config.Settings, error) {
		current.LLM.Connections = []config.ModelConnection{{
			ID: "router", Name: "OpenRouter", Provider: config.LLMProviderOpenRouter,
			BaseURL: "https://openrouter.ai/api/v1", Model: "deepseek/deepseek-chat",
		}}
		current.LLM.ConversationConnectionID = "router"
		current.Voice.Enabled = true
		current.Voice.ASRProvider = config.VoiceASRProviderParakeet
		current.Voice.ParakeetSource = config.ParakeetSourceApp
		current.Voice.ParakeetServerPort = 8995
		current.Voice.ASRLanguage = "es"
		current.Voice.InputAudioProcessing = config.VoiceInputProcessingRaw
		current.Voice.TTSProvider = config.VoiceTTSProviderElevenLabs
		current.Voice.ElevenLabsAPIKey = "secret-test-key"
		return current, nil
	})
	if err != nil {
		t.Fatalf("seed legacy settings: %v", err)
	}

	// Non-controller and stale update_id are rejected.
	noCtrlRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(noCtrlRec, httptest.NewRequest(http.MethodPost, "/api/voice/asr/upgrade", strings.NewReader(`{"update_id":"abc"}`)))
	if noCtrlRec.Code != http.StatusConflict && noCtrlRec.Code != http.StatusForbidden {
		t.Fatalf("expected controller rejection, got %d", noCtrlRec.Code)
	}
	staleRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(staleRec, withController(jsonAPIRequest(t, http.MethodPost, "/api/voice/asr/upgrade", map[string]string{"update_id": "stale"})))
	if staleRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale update_id, got %d", staleRec.Code)
	}

	upgrade := fetchVoiceASRUpgrade(t, server)
	if upgrade == nil || !upgrade.Available || upgrade.RecommendedModel != config.ASRLocalModelCohere2Q4 || upgrade.RecommendedDevice != config.ASRDeviceGPU {
		t.Fatalf("unexpected upgrade payload: %+v", upgrade)
	}

	upRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(upRec, withController(jsonAPIRequest(t, http.MethodPost, "/api/voice/asr/upgrade", map[string]string{"update_id": upgrade.ID})))
	if upRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d: %s", upRec.Code, upRec.Body.String())
	}
	waitForSetupJobStatus(t, server, setupJobComplete)

	after, _ := server.store.Snapshot()
	assertUpgradedVoiceSettings(t, after.Voice)
}

func assertUpgradedVoiceSettings(t *testing.T, voice config.VoiceSettings) {
	t.Helper()
	if voice.ASRProvider != config.VoiceASRProviderLocal ||
		voice.ASRLocalModel != config.ASRLocalModelCohere2Q4 ||
		voice.ASRDevice != config.ASRDeviceGPU {
		t.Fatalf("unexpected upgraded ASR settings: %+v", voice)
	}
	if !voice.Enabled || voice.ParakeetServerPort != 8995 ||
		voice.ASRLanguage != "es" || voice.InputAudioProcessing != config.VoiceInputProcessingRaw ||
		voice.TTSProvider != config.VoiceTTSProviderElevenLabs || voice.ElevenLabsAPIKey != "secret-test-key" {
		t.Fatalf("upgrade clobbered unrelated settings: %+v", voice)
	}
}

func TestASRModelUpgradeDoesNotOverwriteConcurrentSelectionChange(t *testing.T) {
	server := newTestServer(t)

	_, _, err := server.store.Update(func(current config.Settings) (config.Settings, error) {
		current.Voice.ASRProvider = config.VoiceASRProviderOpenAICompat
		current.Voice.ASRBaseURL = "http://127.0.0.1:8080/v1"
		current.Voice.ASRModel = "custom-remote"
		return current, nil
	})
	if err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	previous := config.VoiceSettings{
		ASRProvider:    config.VoiceASRProviderParakeet,
		ParakeetSource: config.ParakeetSourceApp,
	}
	selection := snapshotASRSelection(previous)
	err = server.applyInstalledASR(context.Background(), setupASRInstallResult{
		Model:       config.ASRLocalModelCohere2Q4,
		Device:      config.ASRDeviceGPU,
		Activate:    true,
		UpgradeFrom: &selection,
	})
	if err == nil || !strings.Contains(err.Error(), "selection changed during the upgrade") {
		t.Fatalf("expected selection-changed error, got %v", err)
	}
	after, _ := server.store.Snapshot()
	if after.Voice.ASRProvider != config.VoiceASRProviderOpenAICompat {
		t.Fatalf("concurrent selection was overwritten: %+v", after.Voice)
	}
}

func TestASRModelUpgradeCancelEndpoint(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("managed speech.cpp upgrade tests run on windows/amd64")
	}
	server := newTestServer(t)
	setASRUpgradeTestHardware(server, map[string]any{
		"platform": "windows/amd64", "nvidia": false,
		"vulkan_loader": true, "cpu_threads": 4, "ram_mib": 8192,
	})

	_, _, err := server.store.Update(func(current config.Settings) (config.Settings, error) {
		current.Voice.ASRProvider = config.VoiceASRProviderParakeet
		current.Voice.ParakeetSource = config.ParakeetSourceApp
		return current, nil
	})
	if err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	started := make(chan struct{})
	server.setup.downloadSpeechAsset = func(ctx context.Context, _ string, _ parakeetDownloadAsset) error {
		select {
		case <-started:
		default:
			close(started)
		}
		<-ctx.Done()
		return errors.New("canceled")
	}

	settings, _ := server.store.Snapshot()
	upgrade := server.asrModelUpgrade(settings, true)
	if !upgrade.Available || upgrade.RecommendedModel != config.ASRLocalModelParakeetV3Q8 {
		t.Fatalf("expected Parakeet v3 upgrade on constrained host, got %+v", upgrade)
	}

	upRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(upRec, withController(jsonAPIRequest(t, http.MethodPost, "/api/voice/asr/upgrade", map[string]string{"update_id": upgrade.ID})))
	if upRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", upRec.Code, upRec.Body.String())
	}
	var startedResp struct {
		Installation setupJob `json:"installation"`
	}
	_ = json.Unmarshal(upRec.Body.Bytes(), &startedResp)

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatalf("upgrade download did not start: %+v", server.setup.Snapshot())
	}
	cancelRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(cancelRec, withController(jsonAPIRequest(t, http.MethodDelete, "/api/voice/asr/upgrade", map[string]string{"job_id": startedResp.Installation.ID})))
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on cancel, got %d: %s", cancelRec.Code, cancelRec.Body.String())
	}
	waitForSetupJobStatus(t, server, setupJobCancelled)

	after, _ := server.store.Snapshot()
	if after.Voice.ASRProvider != config.VoiceASRProviderParakeet {
		t.Fatalf("canceled upgrade mutated ASRProvider: %+v", after.Voice)
	}
}

func TestSpeechAssetCorruptionBlocksExecutionAndTriggersUpdate(t *testing.T) {
	dataDir := t.TempDir()
	appDir := t.TempDir()
	fakeExe := filepath.Join(appDir, "magichandy.exe")
	fakeWorker := filepath.Join(appDir, "voice-parakeet-worker.exe")
	if runtime.GOOS != "windows" {
		fakeExe = filepath.Join(appDir, "magichandy")
		fakeWorker = filepath.Join(appDir, "voice-parakeet-worker")
	}
	writeSizedTestFile(t, fakeExe, 16)
	writeSizedTestFile(t, fakeWorker, 16)

	seedSizedSpeechAssets(t, dataDir, config.ASRLocalModelCohere2Q4, config.ASRLocalModelParakeetV3Q8)
	// Corrupt 1 byte of the Cohere model without changing its file size and
	// advance mtime so the verifier re-hashes via real SHA-256.
	cohereSpec, _ := findLocalASRModel(config.ASRLocalModelCohere2Q4)
	coherePath := speechModelFilePath(dataDir, cohereSpec)
	f, err := os.OpenFile(coherePath, os.O_RDWR, 0) // #nosec G304 -- test file in t.TempDir().
	if err != nil {
		t.Fatalf("open cohere model: %v", err)
	}
	if _, err := f.WriteAt([]byte{0xFF}, 0); err != nil {
		_ = f.Close()
		t.Fatalf("corrupt byte: %v", err)
	}
	_ = f.Close()
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(coherePath, future, future)

	// Corrupted Cohere model must not be executable while unaffected Parakeet remains usable.
	settings := config.DefaultSettings().Voice
	settings.Enabled = true
	settings.ASRProvider = config.VoiceASRProviderLocal
	settings.ASRLocalModel = config.ASRLocalModelCohere2Q4
	if cfg := voiceManagerConfigWithLocale(settings, config.LocaleEnglish, fakeExe, dataDir); cfg.ASR.Command != "" {
		t.Fatalf("corrupted Cohere model was still configured for execution: %+v", cfg.ASR)
	}
	settings.ASRLocalModel = config.ASRLocalModelParakeetV3Q8
	if cfg := voiceManagerConfigWithLocale(settings, config.LocaleEnglish, fakeExe, dataDir); cfg.ASR.Command != fakeWorker {
		t.Fatalf("unaffected Parakeet model stopped being executable: %+v", cfg.ASR)
	}
}

func TestActivateStagedSpeechRunnerRollsBackOnSecondFileFailure(t *testing.T) {
	runnerDir := t.TempDir()
	stagedDir := t.TempDir()

	// Seed existing valid runner files.
	if err := os.WriteFile(filepath.Join(runnerDir, "speech.dll"), []byte("old-dll"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runnerDir, "speech.exe"), []byte("old-exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Stage speech.dll only; leave speech.exe missing in stagedDir so second
	// deterministic swap fails after speech.dll has already been swapped.
	if err := os.WriteFile(filepath.Join(stagedDir, "speech.dll"), []byte("new-dll"), 0o600); err != nil {
		t.Fatal(err)
	}
	expected := map[string]speechArchiveExpectation{
		"speech.dll": {},
		"speech.exe": {},
	}
	if _, err := activateStagedSpeechRunner(t.Context(), stagedDir, runnerDir, expected); err == nil {
		t.Fatal("expected activation error when second staged file is missing")
	}
	gotDLL, err := os.ReadFile(filepath.Join(runnerDir, "speech.dll")) // #nosec G304 -- test file in t.TempDir().
	if err != nil {
		t.Fatalf("read rolled back speech.dll: %v", err)
	}
	if string(gotDLL) != "old-dll" {
		t.Fatalf("speech.dll after rollback = %q, want %q", string(gotDLL), "old-dll")
	}
	gotEXE, err := os.ReadFile(filepath.Join(runnerDir, "speech.exe")) // #nosec G304 -- test file in t.TempDir().
	if err != nil {
		t.Fatalf("read rolled back speech.exe: %v", err)
	}
	if string(gotEXE) != "old-exe" {
		t.Fatalf("speech.exe after rollback = %q, want %q", string(gotEXE), "old-exe")
	}
}

func TestRemainingPartialBytesDoesNotHashCompletePartial(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "cohere.gguf")
	const sha = "abc123"
	partial := dest + "." + sha + ".partial"
	payload := []byte("complete-partial-payload")
	if err := os.WriteFile(partial, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	hashed := false
	speechAssets.mu.Lock()
	prevHash := speechAssets.hashFn
	speechAssets.hashFn = func(string, string) (bool, error) {
		hashed = true
		return true, nil
	}
	speechAssets.mu.Unlock()
	t.Cleanup(func() {
		speechAssets.mu.Lock()
		speechAssets.hashFn = prevHash
		speechAssets.mu.Unlock()
		speechAssets.invalidate()
	})
	// Uncached full-size partial must stay conservative (expectedBytes) without
	// opening/hashing the file so it neither races os.Rename nor promises zero download.
	if got := remainingPartialBytes(dest, sha, int64(len(payload))); got != uint64(len(payload)) {
		t.Fatalf("uncached remainingPartialBytes = %d, want %d", got, len(payload))
	}
	if hashed {
		t.Fatal("remainingPartialBytes opened/hashed .partial file during read-only planning")
	}
	// Once verified in cache, metadata-only check returns 0 without hashing.
	speechAssets.recordVerified(dir, partial, sha, int64(len(payload)))
	if got := remainingPartialBytes(dest, sha, int64(len(payload))); got != 0 {
		t.Fatalf("cached remainingPartialBytes = %d, want 0", got)
	}
	if hashed {
		t.Fatal("cached remainingPartialBytes unexpectedly hashed .partial file")
	}
}

func TestRenameFileWithRetryRetriesTransientSharingErrorOnly(t *testing.T) {
	transientErr := errors.New("sharing violation")
	permanentErr := errors.New("not found")
	retryable := func(err error) bool { return errors.Is(err, transientErr) }
	fastBackoff := []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}

	attempts := 0
	retried, err := renameFileWithRetry(t.Context(), "src", "dst", func(string, string) error {
		attempts++
		if attempts < 3 {
			return transientErr
		}
		return nil
	}, retryable, fastBackoff)
	if err != nil || !retried || attempts != 3 {
		t.Fatalf("transient retry = (retried=%t, err=%v, %d attempts), want (true, nil, 3)", retried, err, attempts)
	}

	attempts = 0
	retried, err = renameFileWithRetry(t.Context(), "src", "dst", func(string, string) error {
		attempts++
		return permanentErr
	}, retryable, fastBackoff)
	if !errors.Is(err, permanentErr) || retried || attempts != 1 {
		t.Fatalf("permanent error = (retried=%t, err=%v, %d attempts), want (false, permanentErr, 1)", retried, err, attempts)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	attempts = 0
	retried, err = renameFileWithRetry(ctx, "src", "dst", func(string, string) error {
		attempts++
		return transientErr
	}, retryable, []time.Duration{5 * time.Second})
	if !errors.Is(err, context.Canceled) || !retried || attempts != 1 {
		t.Fatalf("cancelled retry = (retried=%t, err=%v, %d attempts), want (true, context.Canceled, 1)", retried, err, attempts)
	}
}

func TestTryActivateCompletePartialChecksCorruptRemovalAndDiskSpace(t *testing.T) {
	dir := t.TempDir()
	goodPayload := []byte("verified-cohere-payload")
	sum := sha256.Sum256(goodPayload)
	goodSHA := hex.EncodeToString(sum[:])

	asset := parakeetDownloadAsset{
		label:         "Cohere Transcribe 2.0 model",
		destination:   filepath.Join(dir, "cohere.gguf"),
		sha256:        goodSHA,
		expectedBytes: int64(len(goodPayload)),
	}
	partial := parakeetPartialPath(asset)

	// 1. Valid complete partial activates without network access.
	if err := os.WriteFile(partial, goodPayload, 0o600); err != nil {
		t.Fatal(err)
	}
	m := &setupManager{ctx: t.Context(), dataDir: dir}
	activated, err := m.tryActivateCompletePartial(t.Context(), "job-1", asset, partial)
	if err != nil || !activated {
		t.Fatalf("valid complete partial = (%t, %v), want (true, nil)", activated, err)
	}
	if _, err := os.Stat(asset.destination); err != nil {
		t.Fatalf("activated destination missing: %v", err)
	}

	// 2. Corrupt full-size partial is removed and re-checks free disk space before re-download.
	_ = os.Remove(asset.destination)
	corruptPayload := []byte("CORRUPT-cohere-payload!")
	if err := os.WriteFile(partial, corruptPayload, 0o600); err != nil {
		t.Fatal(err)
	}
	prevSpace := checkFreeDiskSpace
	checkFreeDiskSpace = func(string) (uint64, error) { return 1024, nil }
	t.Cleanup(func() { checkFreeDiskSpace = prevSpace })
	activated, err = m.tryActivateCompletePartial(t.Context(), "job-2", asset, partial)
	if activated || err == nil || !strings.Contains(err.Error(), "not enough free space") {
		t.Fatalf("corrupt partial with low disk = (%t, %v), want insufficient-space error", activated, err)
	}
	if _, statErr := os.Stat(partial); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("corrupt partial was not deleted: %v", statErr)
	}
}

func TestActivateStagedSpeechRunnerSurfacesRollbackFailureAndPreservesBackup(t *testing.T) {
	runnerDir := t.TempDir()
	stagedDir := t.TempDir()
	for _, name := range []string{"speech.dll", "speech.exe"} {
		if err := os.WriteFile(filepath.Join(runnerDir, name), []byte("old-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stagedDir, name), []byte("new-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	expected := map[string]speechArchiveExpectation{"speech.dll": {}, "speech.exe": {}}
	activateFail := errors.New("exe busy")
	rollbackFail := errors.New("dll still locked")
	_, err := activateStagedSpeechRunnerWithRename(t.Context(), stagedDir, runnerDir, expected, func(_ context.Context, src, dst string) (bool, error) {
		if filepath.Base(src) == "speech.exe" && filepath.Dir(src) == stagedDir {
			return false, activateFail
		}
		if strings.HasSuffix(src, "speech.dll.rollback.bak") {
			return true, rollbackFail
		}
		return false, os.Rename(src, dst)
	})
	if !errors.Is(err, activateFail) || !errors.Is(err, rollbackFail) {
		t.Fatalf("err = %v, want both activateFail and rollbackFail joined", err)
	}
	if _, statErr := os.Stat(filepath.Join(runnerDir, "speech.dll.rollback.bak")); statErr != nil {
		t.Fatalf("recovery backup was destroyed after failed rollback: %v", statErr)
	}
}

func TestRevalidateActivatedAssetRejectsTamperedFileAfterRetry(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "cohere.gguf")
	want := []byte("original-verified-bytes")
	sum := sha256.Sum256(want)
	if err := os.WriteFile(dest, []byte("tampered-during-retries"), 0o600); err != nil {
		t.Fatal(err)
	}
	asset := parakeetDownloadAsset{
		label:       "Cohere Transcribe 2.0 model",
		destination: dest,
		sha256:      hex.EncodeToString(sum[:]),
	}
	if err := revalidateActivatedAsset(t.Context(), asset); err == nil {
		t.Fatal("revalidateActivatedAsset accepted tampered content")
	}
}

func TestAttachASRUpgradeJobSetsReceiptAndKeepsCommittedWorkerFailure(t *testing.T) {
	server := &Server{setup: &setupManager{}}
	server.setup.job = &setupJobState{
		setupJob: setupJob{
			ID:        "job-complete-1",
			Kind:      "asr_upgrade",
			Module:    config.ASRLocalModelCohere2Q4,
			Status:    setupJobComplete,
			Committed: true,
		},
	}
	resolved := server.attachASRUpgradeJob(voiceASRUpgrade{
		Checked:      true,
		Available:    false,
		CurrentModel: config.ASRLocalModelCohere2Q4,
	}, true)
	if resolved.Job != nil {
		t.Fatalf("clean completed upgrade should still omit job card: %+v", resolved.Job)
	}
	if resolved.LastActivatedJobID != "job-complete-1" {
		t.Fatalf("LastActivatedJobID = %q, want job-complete-1", resolved.LastActivatedJobID)
	}

	// Committed activation followed by worker restoration failure must stay visible
	// even though upgrade.Available is now false.
	server.setup.job = &setupJobState{
		setupJob: setupJob{
			ID:        "job-restore-fail-2",
			Kind:      "asr_upgrade",
			Module:    config.ASRLocalModelCohere2Q4,
			Status:    setupJobFailed,
			Committed: true,
			Message:   "Cohere Transcribe 2.0 activated, but speech input did not finish loading: timeout",
		},
	}
	failedAfterCommit := server.attachASRUpgradeJob(voiceASRUpgrade{
		Checked:      true,
		Available:    false,
		CurrentModel: config.ASRLocalModelCohere2Q4,
	}, true)
	if failedAfterCommit.Job == nil || failedAfterCommit.Job.ID != "job-restore-fail-2" || !failedAfterCommit.Job.Committed {
		t.Fatalf("committed worker failure was hidden: %+v", failedAfterCommit)
	}
	if failedAfterCommit.LastActivatedJobID != "job-restore-fail-2" {
		t.Fatalf("LastActivatedJobID = %q, want job-restore-fail-2", failedAfterCommit.LastActivatedJobID)
	}
}

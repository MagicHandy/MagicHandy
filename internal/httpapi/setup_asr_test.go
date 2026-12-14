package httpapi

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

func TestAssessSetupASRSelectsModelAndDeviceByHardware(t *testing.T) {
	dataDir := t.TempDir()
	gpuChatHeavy := setupRequirement{Status: setupRequirementMet, Reason: "gpu_fits", VRAMMiB: 10200}
	gpuChatMid := setupRequirement{Status: setupRequirementMet, Reason: "gpu_fits", VRAMMiB: 8400}
	existingServer := setupRequirement{Status: setupRequirementPartial, Reason: "existing_server"}
	noChat := setupRequirement{Status: setupRequirementUnmet, Reason: "no_nvidia"}
	unmeasured := setupRequirement{Status: setupRequirementPartial, Reason: "model_unknown"}
	qwenCUDA := setupVoiceOption{Module: "faster-qwen3-tts", Device: config.TTSDeviceCUDA, Memory: setupVoiceMemory{VoiceVRAMMiB: 5120}}
	chatterboxCUDA := setupVoiceOption{Module: "chatterbox", Device: config.TTSDeviceCUDA, Memory: setupVoiceMemory{VoiceVRAMMiB: 2048}}
	chatterboxCPU := setupVoiceOption{Module: "chatterbox", Device: config.TTSDeviceCPU}
	gpu16 := map[string]any{"nvidia": true, "vram_mib": "16384", "cpu_threads": 16, "ram_mib": 32768}
	gpu12 := map[string]any{"nvidia": true, "vram_mib": "12288", "cpu_threads": 16, "ram_mib": 32768}
	cpu12 := map[string]any{"nvidia": false, "cpu_threads": 12, "ram_mib": 16384}
	cpu4 := map[string]any{"nvidia": false, "cpu_threads": 4, "ram_mib": 8192}

	cases := []struct {
		name, wantModel, wantDevice, wantStatus, wantReason string
		chat                                                setupRequirement
		voice                                               setupVoiceOption
		overrides                                           setupAssessmentOverrides
		hw                                                  map[string]any
		available, nvidia                                   bool
		vram                                                int
	}{
		{"16GB hosted picks Cohere GPU", config.ASRLocalModelCohere2Q4, config.ASRDeviceGPU, setupRequirementMet, "gpu", existingServer, qwenCUDA, setupAssessmentOverrides{ChatMode: "hosted"}, gpu16, true, true, 16384},
		{"12GB local chat no TTS picks Cohere GPU", config.ASRLocalModelCohere2Q4, config.ASRDeviceGPU, setupRequirementMet, "gpu", gpuChatMid, chatterboxCUDA, setupAssessmentOverrides{VoiceModule: "none"}, gpu12, true, true, 12288},
		{"12GB local chat + Chatterbox CUDA picks Cohere CPU", config.ASRLocalModelCohere2Q4, config.ASRDeviceCPU, setupRequirementMet, "cpu", gpuChatMid, chatterboxCUDA, setupAssessmentOverrides{VoiceModule: "chatterbox", VoiceDevice: "cuda"}, gpu12, true, true, 12288},
		{"16GB heavy LLM + Qwen picks Cohere CPU", config.ASRLocalModelCohere2Q4, config.ASRDeviceCPU, setupRequirementMet, "cpu", gpuChatHeavy, qwenCUDA, setupAssessmentOverrides{}, gpu16, true, true, 16303},
		{"existing Ollama server stays conservative CPU", config.ASRLocalModelCohere2Q4, config.ASRDeviceCPU, setupRequirementMet, "cpu", existingServer, chatterboxCPU, setupAssessmentOverrides{}, gpu16, true, true, 16384},
		{"modern CPU-only picks Cohere CPU", config.ASRLocalModelCohere2Q4, config.ASRDeviceCPU, setupRequirementMet, "cpu", noChat, chatterboxCPU, setupAssessmentOverrides{}, cpu12, true, false, 0},
		{"constrained CPU/RAM picks Parakeet CPU", config.ASRLocalModelParakeetV3Q8, config.ASRDeviceCPU, setupRequirementMet, "cpu", noChat, chatterboxCPU, setupAssessmentOverrides{}, cpu4, true, false, 0},
		{"unavailable helper marks unmet", config.ASRLocalModelCohere2Q4, config.ASRDeviceGPU, setupRequirementUnmet, "unavailable", gpuChatMid, chatterboxCPU, setupAssessmentOverrides{}, gpu16, false, true, 16384},
		{"unmeasured local LLM keeps GPU conservative", config.ASRLocalModelCohere2Q4, config.ASRDeviceCPU, setupRequirementMet, "cpu", unmeasured, chatterboxCPU, setupAssessmentOverrides{}, gpu16, true, true, 16384},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model, device, options, summary, _ := assessSetupASR(
				tc.chat, tc.voice, tc.hw, tc.available, tc.nvidia, tc.vram,
				config.LocaleEnglish, "", "", tc.overrides, dataDir,
			)
			if model != tc.wantModel || device != tc.wantDevice {
				t.Fatalf("got (%q, %q), want (%q, %q)", model, device, tc.wantModel, tc.wantDevice)
			}
			if summary.Status != tc.wantStatus || summary.Reason != tc.wantReason {
				t.Fatalf("summary = %+v, want %s/%s", summary, tc.wantStatus, tc.wantReason)
			}
			if len(options) != 2 {
				t.Fatalf("options count = %d, want 2", len(options))
			}
		})
	}
}

func TestAssessSetupASRCJKLocalesRequireCohere(t *testing.T) {
	dataDir := t.TempDir()
	noChat := setupRequirement{Status: setupRequirementUnmet, Reason: "no_nvidia"}
	chatterboxCPU := setupVoiceOption{Module: "chatterbox", Device: config.TTSDeviceCPU}
	hw := map[string]any{"nvidia": false, "cpu_threads": 4, "ram_mib": 8192}

	for _, locale := range []string{config.LocaleJapanese, config.LocaleSimplifiedChinese} {
		model, device, options, _, _ := assessSetupASR(
			noChat, chatterboxCPU, hw, true, false, 0,
			locale, "", "", setupAssessmentOverrides{}, dataDir,
		)
		if model != config.ASRLocalModelCohere2Q4 || device != config.ASRDeviceCPU {
			t.Fatalf("locale %q: got (%q, %q), want Cohere/cpu", locale, model, device)
		}
		if options[1].Requirement.Status != setupRequirementPartial || options[1].Requirement.Reason != "locale_unsupported" {
			t.Fatalf("locale %q: Parakeet requirement = %+v, want partial/locale_unsupported", locale, options[1].Requirement)
		}
	}
}

func TestVoiceManagerConfigWithLocaleBuildsSpeechLocalArgs(t *testing.T) {
	dataDir := t.TempDir()
	appDir := t.TempDir()
	fakeExe := filepath.Join(appDir, "magichandy.exe")
	fakeWorker := filepath.Join(appDir, "voice-parakeet-worker.exe")
	if runtime.GOOS != "windows" {
		fakeExe = filepath.Join(appDir, "magichandy")
		fakeWorker = filepath.Join(appDir, "voice-parakeet-worker")
	}
	seedSizedFile(t, fakeExe, 16)
	seedSizedFile(t, fakeWorker, 16)

	seedSizedSpeechAssets(t, dataDir, config.ASRLocalModelCohere2Q4, config.ASRLocalModelParakeetV3Q8)
	exe, _, vad := speechRunnerPaths(dataDir)
	cohereSpec, _ := findLocalASRModel(config.ASRLocalModelCohere2Q4)
	coherePath := speechModelFilePath(dataDir, cohereSpec)

	settings := config.DefaultSettings().Voice
	settings.Enabled = true
	settings.ASRProvider = config.VoiceASRProviderLocal
	// Stale custom ASRWorkerPath must be ignored in favor of the bundled worker.
	settings.ASRWorkerPath = `C:\stale\custom-worker.exe`
	settings.ASRLocalModel = config.ASRLocalModelCohere2Q4
	settings.ASRDevice = config.ASRDeviceGPU
	settings.ASRLanguage = ""

	got := voiceManagerConfigWithLocale(settings, config.LocaleJapanese, fakeExe, dataDir)
	if !got.ASR.Enabled || got.ASR.Command != fakeWorker {
		t.Fatalf("ASR config = %+v, want bundled worker %q", got.ASR, fakeWorker)
	}
	want := []string{
		"-server-engine", "speech",
		"-server-path", exe,
		"-server-model", coherePath,
		"-server-vad-model", vad,
		"-server-device", "gpu",
		"-server-port", "8990",
		"-language", "ja",
	}
	if !slices.Equal(got.ASR.Args, want) {
		t.Fatalf("ASR args = %v, want %v", got.ASR.Args, want)
	}

	// Parakeet v3 must never receive -language ja (speech.cpp rejects it with HTTP 400).
	settings.ASRLocalModel = config.ASRLocalModelParakeetV3Q8
	gotParakeetJA := voiceManagerConfigWithLocale(settings, config.LocaleJapanese, fakeExe, dataDir)
	if slices.Contains(gotParakeetJA.ASR.Args, "-language") {
		t.Fatalf("Parakeet v3 received unsupported Japanese language flag: %v", gotParakeetJA.ASR.Args)
	}

	// Explicit "auto" language omits -language for Cohere as well.
	settings.ASRLocalModel = config.ASRLocalModelCohere2Q4
	settings.ASRLanguage = config.ASRLanguageAuto
	gotAuto := voiceManagerConfigWithLocale(settings, config.LocaleEnglish, fakeExe, dataDir)
	if slices.Contains(gotAuto.ASR.Args, "-language") {
		t.Fatalf("explicit auto language should omit -language: %v", gotAuto.ASR.Args)
	}

	// Truncated model must not be treated as ready.
	if err := os.WriteFile(coherePath, []byte("truncated"), 0o600); err != nil {
		t.Fatal(err)
	}
	gotTruncated := voiceManagerConfigWithLocale(settings, config.LocaleEnglish, "", dataDir)
	if gotTruncated.ASR.Command != "" {
		t.Fatalf("truncated model should not configure ASR worker: %+v", gotTruncated.ASR)
	}
}

func TestExtractVerifiedSpeechZipStagesAllEntriesBeforeReplacingLiveFiles(t *testing.T) {
	dir := t.TempDir()
	runnerDir := filepath.Join(dir, "runner")
	if err := os.MkdirAll(runnerDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runnerDir, "speech.exe"), []byte("old-exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runnerDir, "speech.dll"), []byte("old-dll"), 0o600); err != nil {
		t.Fatal(err)
	}

	validExe := []byte("new-valid-exe-bytes")
	validExeSum := sha256.Sum256(validExe)
	validDll := []byte("new-valid-dll-bytes")
	validDllSum := sha256.Sum256(validDll)
	expected := map[string]speechArchiveExpectation{
		"speech.exe": {sha: hex.EncodeToString(validExeSum[:]), maxBytes: 1 << 20},
		"speech.dll": {sha: hex.EncodeToString(validDllSum[:]), maxBytes: 1 << 20},
	}

	// First entry matches SHA, second entry is tampered -> neither live file may change!
	badZip := writeTestZip(t, filepath.Join(dir, "partial-bad.zip"), map[string][]byte{
		"../../evil.dll": []byte("evil"),
		"bin/speech.exe": validExe,
		"bin/speech.dll": []byte("tampered-dll"),
	})
	err := extractVerifiedSpeechZipWithExpected(context.Background(), badZip, runnerDir, expected)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 error, got %v", err)
	}
	gotExe, _ := os.ReadFile(filepath.Join(runnerDir, "speech.exe")) // #nosec G304 -- test file.
	if string(gotExe) != "old-exe" {
		t.Fatalf("live speech.exe was overwritten despite failed speech.dll: %q", string(gotExe))
	}

	// Now valid archive with both entries -> both live files atomically updated.
	goodZip := writeTestZip(t, filepath.Join(dir, "good.zip"), map[string][]byte{
		"bin/speech.exe": validExe,
		"bin/speech.dll": validDll,
	})
	if err := extractVerifiedSpeechZipWithExpected(context.Background(), goodZip, runnerDir, expected); err != nil {
		t.Fatalf("expected valid extraction to succeed, got %v", err)
	}
	gotExe, _ = os.ReadFile(filepath.Join(runnerDir, "speech.exe"))  // #nosec G304 -- test file.
	gotDll, _ := os.ReadFile(filepath.Join(runnerDir, "speech.dll")) // #nosec G304 -- test file.
	if string(gotExe) != string(validExe) || string(gotDll) != string(validDll) {
		t.Fatalf("activated files mismatch")
	}
}

func TestSetupASRInstallPlanAppliesSettingsAndClearsStaleCustomWorker(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("managed ASR installation requires Windows/amd64")
	}
	server := newTestServer(t)
	installMockSpeechASR(t, server)
	saveSettings(t, server.store, func(settings config.Settings) config.Settings {
		settings.Voice.ASRProvider = config.VoiceProviderCustom
		settings.Voice.ASRWorkerPath = `C:\custom\old-worker.exe`
		settings.Voice.ASRWorkerArgs = []string{"--old"}
		settings.Voice.ParakeetServerPort = 9005
		return settings
	})

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, withController(jsonAPIRequest(t, http.MethodPost, "/api/setup/install", map[string]any{
		"asr":          map[string]any{"model": config.ASRLocalModelCohere2Q4, "device": config.ASRDeviceCPU},
		"enable_voice": true,
	})))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("install plan status = %d, want 202: %s", rec.Code, rec.Body.String())
	}

	job := waitForSetupJobTerminal(t, server.setup)
	if job.Status != setupJobComplete {
		t.Fatalf("final job = %+v, want complete", job)
	}
	saved, _ := server.store.Snapshot()
	if !saved.Voice.Enabled || saved.Voice.ASRProvider != config.VoiceASRProviderLocal ||
		saved.Voice.ASRLocalModel != config.ASRLocalModelCohere2Q4 || saved.Voice.ASRDevice != config.ASRDeviceCPU {
		t.Fatalf("saved voice settings = %+v", saved.Voice)
	}
	if saved.Voice.ASRWorkerPath != "" || len(saved.Voice.ASRWorkerArgs) != 0 {
		t.Fatalf("stale custom worker override was not cleared: path=%q args=%v", saved.Voice.ASRWorkerPath, saved.Voice.ASRWorkerArgs)
	}
	if saved.Voice.ParakeetServerPort != 9005 {
		t.Fatalf("existing server port was overwritten: got %d, want 9005", saved.Voice.ParakeetServerPort)
	}
}

func TestStandaloneASRInstallReconcilesSupervisorWithoutOverwritingSavedSelection(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("managed ASR installation requires Windows/amd64")
	}
	server := newTestServer(t)
	// Provide a stub bundled worker next to a synthetic executable so the supervisor can configure it.
	binDir := t.TempDir()
	workerBin := filepath.Join(binDir, "voice-parakeet-worker.exe")
	if err := os.WriteFile(workerBin, []byte("worker"), 0o600); err != nil {
		t.Fatal(err)
	}
	server.voiceExecutable = filepath.Join(binDir, "magichandy.exe")
	server.setup.executablePath = server.voiceExecutable
	installMockSpeechASR(t, server)

	// 1. Save speech_local + Cohere BEFORE assets exist.
	saveSettings(t, server.store, func(settings config.Settings) config.Settings {
		settings.Voice.Enabled = true
		settings.Voice.ASRProvider = config.VoiceASRProviderLocal
		settings.Voice.ASRLocalModel = config.ASRLocalModelCohere2Q4
		settings.Voice.ASRDevice = config.ASRDeviceCPU
		return settings
	})
	server.reconcileVoiceRuntime()
	if server.voice.Worker(voice.RoleASR).Status().Configured {
		t.Fatal("ASR worker should not be configured before assets are installed")
	}

	// 2. Standalone install of a DIFFERENT model (Parakeet v3) must NOT overwrite saved Cohere!
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, withController(jsonAPIRequest(t, http.MethodPost, "/api/setup/asr/install", map[string]any{
		"model":  config.ASRLocalModelParakeetV3Q8,
		"device": config.ASRDeviceCPU,
	})))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("standalone parakeet install status = %d, want 202: %s", rec.Code, rec.Body.String())
	}
	if job := waitForSetupJobTerminal(t, server.setup); job.Status != setupJobComplete {
		t.Fatalf("parakeet standalone job = %+v", job)
	}
	saved, _ := server.store.Snapshot()
	if saved.Voice.ASRLocalModel != config.ASRLocalModelCohere2Q4 {
		t.Fatalf("standalone install overwrote saved model: got %q, want Cohere", saved.Voice.ASRLocalModel)
	}

	// 3. Standalone install of saved Cohere must reconcile the supervisor immediately!
	rec2 := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec2, withController(jsonAPIRequest(t, http.MethodPost, "/api/setup/asr/install", map[string]any{
		"model":  config.ASRLocalModelCohere2Q4,
		"device": config.ASRDeviceCPU,
	})))
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("standalone cohere install status = %d, want 202: %s", rec2.Code, rec2.Body.String())
	}
	if job := waitForSetupJobTerminal(t, server.setup); job.Status != setupJobComplete {
		t.Fatalf("cohere standalone job = %+v", job)
	}
	if !server.voice.Worker(voice.RoleASR).Status().Configured {
		t.Fatal("supervisor remained unconfigured after installing the already-saved model")
	}
}

func TestSetupASRFailsPreflightWhenVulkanLoaderMissingAndRespectsCancellation(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("managed ASR installation requires Windows/amd64")
	}
	server := newTestServer(t)
	server.setup.checkVulkanLoader = func() bool { return false }

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, withController(jsonAPIRequest(t, http.MethodPost, "/api/setup/asr/install", map[string]any{
		"model": config.ASRLocalModelCohere2Q4,
	})))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}
	job := waitForSetupJobTerminal(t, server.setup)
	if job.Status != setupJobFailed || !strings.Contains(job.Message, "Vulkan") {
		t.Fatalf("missing Vulkan loader job = %+v, want failed with Vulkan detail", job)
	}

	// Verify job cancellation with job_id never reports complete.
	server.setup.checkVulkanLoader = func() bool { return true }
	started := make(chan struct{}, 1)
	server.setup.downloadSpeechAsset = func(ctx context.Context, _ string, _ parakeetDownloadAsset) error {
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return ctx.Err()
	}
	rec2 := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec2, withController(jsonAPIRequest(t, http.MethodPost, "/api/setup/install", map[string]any{
		"asr": map[string]any{"model": config.ASRLocalModelCohere2Q4, "device": config.ASRDeviceCPU},
	})))
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("plan status = %d", rec2.Code)
	}
	var accepted struct {
		Installation setupJob `json:"installation"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &accepted)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatalf("download did not start: %+v", server.setup.Snapshot())
	}

	// Mismatched job_id must be rejected with 409.
	wrongCancel := httptest.NewRecorder()
	server.Handler().ServeHTTP(wrongCancel, withController(jsonAPIRequest(t, http.MethodDelete, "/api/setup/install", map[string]any{
		"job_id": "setup-other",
	})))
	if wrongCancel.Code != http.StatusConflict {
		t.Fatalf("wrong job_id cancel status = %d, want 409", wrongCancel.Code)
	}

	// Matching job_id cancels cleanly.
	cancelRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(cancelRec, withController(jsonAPIRequest(t, http.MethodDelete, "/api/setup/install", map[string]any{
		"job_id": accepted.Installation.ID,
	})))
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("matching cancel status = %d, want 200: %s", cancelRec.Code, cancelRec.Body.String())
	}
	cancelledJob := waitForSetupJobTerminal(t, server.setup)
	if cancelledJob.Status != setupJobCancelled {
		t.Fatalf("cancelled job status = %q, want cancelled", cancelledJob.Status)
	}
}

func TestVoiceInputAudioProcessingPreferenceAndClientProjection(t *testing.T) {
	server := newTestServer(t)
	prefRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(prefRec, withController(jsonAPIRequest(t, http.MethodPut, "/api/voice/input-preferences", map[string]any{
		"input_audio_processing": config.VoiceInputProcessingRaw,
	})))
	if prefRec.Code != http.StatusOK {
		t.Fatalf("input preferences status = %d, want 200: %s", prefRec.Code, prefRec.Body.String())
	}
	var prefBody struct {
		AudioProcessing string `json:"input_audio_processing"`
	}
	if err := json.Unmarshal(prefRec.Body.Bytes(), &prefBody); err != nil {
		t.Fatal(err)
	}
	if prefBody.AudioProcessing != config.VoiceInputProcessingRaw {
		t.Fatalf("input_audio_processing = %q, want %q", prefBody.AudioProcessing, config.VoiceInputProcessingRaw)
	}

	// Verify non-admin reduced settings projection preserves InputAudioProcessing.
	settings, _ := server.store.Snapshot()
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	projected := server.clientSettings(req, settings.Public())
	if projected.Voice.InputAudioProcessing != config.VoiceInputProcessingRaw {
		t.Fatalf("clientSettings dropped InputAudioProcessing: got %q, want %q", projected.Voice.InputAudioProcessing, config.VoiceInputProcessingRaw)
	}

	badPref := httptest.NewRecorder()
	server.Handler().ServeHTTP(badPref, withController(jsonAPIRequest(t, http.MethodPut, "/api/voice/input-preferences", map[string]any{
		"input_audio_processing": "magic",
	})))
	if badPref.Code != http.StatusBadRequest {
		t.Fatalf("invalid input_audio_processing status = %d, want 400", badPref.Code)
	}
}

func writeTestZip(t *testing.T, zipPath string, files map[string][]byte) string {
	t.Helper()
	file, err := os.Create(zipPath) // #nosec G304 -- test temporary file.
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, body := range files {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func seedSizedFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path) // #nosec G304 -- test temp path.
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func seedSizedSpeechAssets(t *testing.T, dataDir string, modelIDs ...string) {
	t.Helper()
	root := speechASRRoot(dataDir)
	exe, dll, vad := speechRunnerPaths(dataDir)
	seedSizedFile(t, exe, speechExeBytes)
	seedSizedFile(t, dll, speechDllBytes)
	seedSizedFile(t, vad, speechSileroBytes)
	speechAssets.recordVerified(root, exe, speechExeSHA, speechExeBytes)
	speechAssets.recordVerified(root, dll, speechDllSHA, speechDllBytes)
	speechAssets.recordVerified(root, vad, speechSileroSHA, speechSileroBytes)
	for _, id := range modelIDs {
		spec, ok := findLocalASRModel(id)
		if !ok {
			t.Fatalf("unknown model %q", id)
		}
		modelPath := speechModelFilePath(dataDir, spec)
		seedSizedFile(t, modelPath, spec.SizeBytes)
		speechAssets.recordVerified(root, modelPath, spec.SHA256, spec.SizeBytes)
	}
}

func installMockSpeechASR(t *testing.T, server *Server) {
	t.Helper()
	server.setup.checkVulkanLoader = func() bool { return true }
	server.setup.downloadSpeechAsset = func(_ context.Context, _ string, asset parakeetDownloadAsset) error {
		size := asset.expectedBytes
		if size <= 0 {
			size = 16
		}
		seedSizedFile(t, asset.destination, size)
		return nil
	}
	server.setup.extractSpeechRunner = func(_ string, runnerDir string) error {
		seedSizedFile(t, filepath.Join(runnerDir, "speech.exe"), speechExeBytes)
		seedSizedFile(t, filepath.Join(runnerDir, "speech.dll"), speechDllBytes)
		return nil
	}
}

func waitForSetupJobTerminal(t *testing.T, setup *setupManager) *setupJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job := setup.Snapshot()
		if job != nil && (job.Status == setupJobComplete || job.Status == setupJobFailed || job.Status == setupJobCancelled) {
			return job
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for setup job: %+v", setup.Snapshot())
	return nil
}

package httpapi

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

const (
	speechRunnerVersion  = "speech.cpp v0.18.0"
	speechRunnerLicense  = "MIT"
	speechRunnerZipName  = "speech-0.18.0-windows-x64-vulkan.zip"
	speechRunnerURL      = "https://github.com/nyosegawa/speech.cpp/releases/download/v0.18.0/" + speechRunnerZipName
	speechRunnerZipSHA   = "b77068a7a03bad90e9d3f1727f064f3bdd1a379d28ad59f43ac4669f256f6d6c"
	speechRunnerZipBytes = int64(30192722)
	speechRunnerMaxBytes = int64(64 << 20)
	speechExeSHA         = "edb20cde1f6a3a80718af0cc8acfe4591a97d50e27fdb8b0e91dc4264bdb8623"
	speechExeBytes       = int64(47808000)
	speechDllSHA         = "940476607ac0dd7cd52d7529aa230c90a488738cca9c9590c294aee67e0d5952"
	speechDllBytes       = int64(46047744)

	speechSileroFile     = "silero-vad-309K-v6.2-F32.gguf"
	speechSileroRevision = "7fcb7aa2a70c312f8579fc987b3e1cdecf9321ca"
	speechSileroURL      = "https://huggingface.co/sakasegawa/silero-vad-GGUF/resolve/" + speechSileroRevision + "/" + speechSileroFile + "?download=true"
	speechSileroSHA      = "2fc312514e5fc4fa4ffd02b25c76a4853fa4130e8fb9777d01502183b01238cb"
	speechSileroBytes    = int64(1238624)
	speechSileroMaxBytes = int64(8 << 20)

	speechInstallSpaceSlack = uint64(128 << 20)
)

// localASRModelSpec describes one curated speech.cpp GGUF model managed by MagicHandy.
type localASRModelSpec struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	Summary               string   `json:"summary"`
	ModelLabel            string   `json:"model"`
	RunnerVersion         string   `json:"runner_version"`
	RunnerLicense         string   `json:"runner_license"`
	ModelLicense          string   `json:"model_license"`
	DownloadSize          string   `json:"download_size"`
	SizeBytes             int64    `json:"size_bytes"`
	DownloadBytes         int64    `json:"download_bytes"`
	VRAMMiB               int      `json:"vram_mib"`
	RAMMiB                int      `json:"ram_mib"`
	SupportsCJK           bool     `json:"supports_cjk"`
	SupportedAppLanguages []string `json:"supported_app_languages"`
	FileName              string   `json:"-"`
	URL                   string   `json:"-"`
	SHA256                string   `json:"-"`
	MaxBytes              int64    `json:"-"`
}

func (s localASRModelSpec) supportsAppLanguage(lang string) bool {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "" || lang == config.ASRLanguageAuto {
		return true
	}
	return slices.Contains(s.SupportedAppLanguages, lang)
}

var localASRModels = []localASRModelSpec{
	{
		ID:                    config.ASRLocalModelCohere2Q4,
		Name:                  "Cohere Transcribe 2.0",
		Summary:               "Best accuracy for conversation. Supports all five app languages.",
		ModelLabel:            "Cohere Transcribe 2.0 2.1B Q4_K + Silero VAD",
		RunnerVersion:         speechRunnerVersion,
		RunnerLicense:         speechRunnerLicense,
		ModelLicense:          "Apache-2.0",
		DownloadSize:          "1.17 GiB",
		SizeBytes:             1223161888,
		DownloadBytes:         1223161888 + speechRunnerZipBytes + speechSileroBytes,
		VRAMMiB:               1536,
		RAMMiB:                1536,
		SupportsCJK:           true,
		SupportedAppLanguages: []string{"en", "es", "pt", "ja", "zh"},
		FileName:              "cohere-transcribe-2.1B-v2.0-Q4_K.gguf",
		URL:                   "https://huggingface.co/sakasegawa/cohere-transcribe-2.0-GGUF/resolve/2216e3e003943341daeebb0bdcd82cf9f749c188/cohere-transcribe-2.1B-v2.0-Q4_K.gguf?download=true",
		SHA256:                "f211ccfaa8babe6765906848b49d4e348d40f7132cae4634ba68664f440615c2",
		MaxBytes:              1600 << 20,
	},
	{
		ID:                    config.ASRLocalModelParakeetV3Q8,
		Name:                  "Parakeet v3",
		Summary:               "Smaller, faster model for English, Spanish, and Portuguese.",
		ModelLabel:            "Parakeet TDT 0.6B v3 Q8_0 + Silero VAD",
		RunnerVersion:         speechRunnerVersion,
		RunnerLicense:         speechRunnerLicense,
		ModelLicense:          "CC-BY-4.0",
		DownloadSize:          "670 MiB",
		SizeBytes:             668107680,
		DownloadBytes:         668107680 + speechRunnerZipBytes + speechSileroBytes,
		VRAMMiB:               1024,
		RAMMiB:                1024,
		SupportsCJK:           false,
		SupportedAppLanguages: []string{"en", "es", "pt"},
		FileName:              "parakeet-tdt-0.6B-v3-Q8_0.gguf",
		URL:                   "https://huggingface.co/sakasegawa/parakeet-tdt-0.6b-v3-GGUF/resolve/b7ed82dbfba6e63da0ef9cf5104f5fc67da44414/parakeet-tdt-0.6B-v3-Q8_0.gguf?download=true",
		SHA256:                "7e61f3f5bb8db536ae649a541eb23349833d3d62565aff1da5bcd7c4f163639a",
		MaxBytes:              1 << 30,
	},
}

func findLocalASRModel(id string) (localASRModelSpec, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		id = config.DefaultASRLocalModel
	}
	for _, spec := range localASRModels {
		if spec.ID == id {
			return spec, true
		}
	}
	return localASRModelSpec{}, false
}

func speechASRRoot(dataDir string) string {
	if strings.TrimSpace(dataDir) == "" {
		return ""
	}
	return filepath.Join(dataDir, "voice", "speech")
}

func speechRunnerPaths(dataDir string) (exe, dll, vad string) {
	root := speechASRRoot(dataDir)
	if root == "" {
		return "", "", ""
	}
	return filepath.Join(root, "runner", "speech.exe"),
		filepath.Join(root, "runner", "speech.dll"),
		filepath.Join(root, speechSileroFile)
}

func speechModelFilePath(dataDir string, spec localASRModelSpec) string {
	root := speechASRRoot(dataDir)
	if root == "" {
		return ""
	}
	return filepath.Join(root, "models", spec.FileName)
}

func isRegularFileOfSize(path string, expectedBytes int64) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false
	}
	if expectedBytes > 0 {
		return info.Size() == expectedBytes
	}
	return info.Size() > 0
}

func speechRunnerBinariesReady(dataDir string) bool {
	exe, dll, _ := speechRunnerPaths(dataDir)
	return isRegularFileOfSize(exe, speechExeBytes) && isRegularFileOfSize(dll, speechDllBytes)
}

func speechASRDownloadAssets(dataDir string, spec localASRModelSpec, includeRunnerZip bool) []parakeetDownloadAsset {
	root := speechASRRoot(dataDir)
	assets := make([]parakeetDownloadAsset, 0, 3)
	if includeRunnerZip {
		assets = append(assets, parakeetDownloadAsset{
			label:         "speech.cpp runtime",
			url:           speechRunnerURL,
			destination:   filepath.Join(root, speechRunnerZipName),
			sha256:        speechRunnerZipSHA,
			expectedBytes: speechRunnerZipBytes,
			maxBytes:      speechRunnerMaxBytes,
		})
	}
	assets = append(assets,
		parakeetDownloadAsset{
			label:         "Silero VAD model",
			url:           speechSileroURL,
			destination:   filepath.Join(root, speechSileroFile),
			sha256:        speechSileroSHA,
			expectedBytes: speechSileroBytes,
			maxBytes:      speechSileroMaxBytes,
		},
		parakeetDownloadAsset{
			label:         spec.Name + " model",
			url:           spec.URL,
			destination:   speechModelFilePath(dataDir, spec),
			sha256:        spec.SHA256,
			expectedBytes: spec.SizeBytes,
			maxBytes:      spec.MaxBytes,
		},
	)
	return assets
}

func speechModelInstalled(dataDir, modelID string) bool {
	return speechAssets.verifyModel(dataDir, modelID).AllOK()
}

// speechModelDownloadRemainingBytes reports only the network bytes still needed
// to download the selected model and any missing or unverified runtime assets.
func speechModelDownloadRemainingBytes(dataDir string, spec localASRModelSpec) uint64 {
	return planSpeechASRInstall(dataDir, spec).DownloadBytes
}

// speechModelRemainingBytes reports the free disk space needed (download bytes
// plus extracted runner footprint and staging peak).
func speechModelRemainingBytes(dataDir string, spec localASRModelSpec) uint64 {
	return planSpeechASRInstall(dataDir, spec).RequiredBytes
}

func inspectSpeechASRPartial(dataDir string, spec localASRModelSpec) (int64, bool) {
	var bytes int64
	found := false
	for _, asset := range speechASRDownloadAssets(dataDir, spec, !speechRunnerBinariesReady(dataDir)) {
		if info, err := os.Lstat(parakeetPartialPath(asset)); err == nil &&
			info.Mode()&os.ModeSymlink == 0 && info.Mode().IsRegular() && info.Size() > 0 {
			bytes += info.Size()
			found = true
		}
	}
	return bytes, found
}

type voiceSubmoduleStatus struct {
	State            string `json:"state"`
	Installed        bool   `json:"installed"`
	PartialBytes     int64  `json:"partial_bytes,omitempty"`
	ResumablePartial bool   `json:"resumable_partial,omitempty"`
	DownloadBytes    uint64 `json:"download_bytes,omitempty"`
	Message          string `json:"message"`
}

func inspectSpeechASRModelEntry(workerInstalled bool, dataDir string, spec localASRModelSpec) voiceSubmoduleStatus {
	verified := speechAssets.verifyModel(dataDir, spec.ID)
	runnerInstalled := verified.RunnerOK && verified.DLLOK && verified.VADOK
	modelInstalled := verified.ModelOK
	partialBytes, resumablePartial := inspectSpeechASRPartial(dataDir, spec)
	if workerInstalled && runnerInstalled && modelInstalled {
		return voiceSubmoduleStatus{
			State:     "ready",
			Installed: true,
			Message:   fmt.Sprintf("%s, speech.cpp runtime, and Silero VAD are installed.", spec.Name),
		}
	}
	state := "missing"
	if runnerInstalled || modelInstalled || resumablePartial || hasExistingSpeechAssets(dataDir) {
		state = "incomplete"
	}
	missing := make([]string, 0, 3)
	if !workerInstalled {
		missing = append(missing, "worker")
	}
	if !runnerInstalled {
		missing = append(missing, "speech.cpp runtime")
	}
	if !modelInstalled {
		missing = append(missing, spec.Name+" model")
	}
	msg := fmt.Sprintf("%s is not installed. Missing: %s.", spec.Name, strings.Join(missing, ", "))
	if resumablePartial {
		msg += fmt.Sprintf(" Resumable download saved: %.1f MiB.", float64(partialBytes)/(1<<20))
	}
	return voiceSubmoduleStatus{
		State:            state,
		Installed:        false,
		PartialBytes:     partialBytes,
		ResumablePartial: resumablePartial,
		DownloadBytes:    speechModelDownloadRemainingBytes(dataDir, spec),
		Message:          msg,
	}
}

func inspectSpeechASRModule(_, executablePath, dataDir, modelID, device string) voiceModuleStatus {
	spec, ok := findLocalASRModel(modelID)
	if !ok {
		return voiceModuleStatus{
			State:   "missing",
			Message: fmt.Sprintf("Unknown local speech recognition model %q.", modelID),
		}
	}
	worker := resolveWorkerBinary("", executablePath, dataDir, "voice-parakeet-worker")
	workerInstalled := isRegularFile(worker)
	verified := speechAssets.verifyModel(dataDir, spec.ID)
	runnerInstalled := verified.RunnerOK && verified.DLLOK && verified.VADOK
	modelInstalled := verified.ModelOK
	runtimeInstalled := runnerInstalled && modelInstalled
	partialBytes, resumablePartial := inspectSpeechASRPartial(dataDir, spec)

	models := make(map[string]voiceSubmoduleStatus, len(localASRModels))
	for _, candidate := range localASRModels {
		models[candidate.ID] = inspectSpeechASRModelEntry(workerInstalled, dataDir, candidate)
	}
	selected := models[spec.ID]
	status := voiceModuleStatus{
		State:            selected.State,
		Installed:        selected.Installed,
		WorkerInstalled:  workerInstalled,
		RuntimeInstalled: runtimeInstalled,
		RunnerInstalled:  optionalBool(runnerInstalled),
		ModelInstalled:   optionalBool(modelInstalled),
		ResumablePartial: optionalBool(resumablePartial),
		PartialBytes:     partialBytes,
		RuntimeBackend:   device,
		Message:          selected.Message,
		Models:           models,
	}
	if workerInstalled && !selected.Installed && status.State == "missing" {
		status.State = "incomplete"
	}
	return status
}

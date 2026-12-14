package httpapi

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

type speechVerifiedEntry struct {
	sha     string
	size    int64
	modNano int64
	ok      bool
}

type speechAssetVerification struct {
	RunnerOK bool
	DLLOK    bool
	VADOK    bool
	ModelOK  bool
}

func (v speechAssetVerification) AllOK() bool {
	return v.RunnerOK && v.DLLOK && v.VADOK && v.ModelOK
}

// speechAssetVerifier caches SHA-256 verification per file identity (size +
// mtime + expected digest) with symlink-free path checks and post-hash stat
// revalidation. Production always executes real SHA-256 hashing; unit tests
// using sparse truncated files may override hashFn via withSpeechHashVerifier.
type speechAssetVerifier struct {
	mu         sync.Mutex
	generation uint64
	entries    map[string]speechVerifiedEntry
	hashFn     func(path, expectedSHA string) (bool, error)
}

var speechAssets = &speechAssetVerifier{
	entries: make(map[string]speechVerifiedEntry),
	hashFn:  fileMatchesSHA256,
}

func (v *speechAssetVerifier) invalidate() {
	v.mu.Lock()
	v.generation++
	clear(v.entries)
	v.mu.Unlock()
}

func (v *speechAssetVerifier) recordVerified(root, path, expectedSHA string, expectedBytes int64) {
	if !isRegularFileWithoutLinks(root, path) {
		return
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || (expectedBytes > 0 && info.Size() != expectedBytes) {
		return
	}
	key := filepath.Clean(path)
	v.mu.Lock()
	v.entries[key] = speechVerifiedEntry{
		sha:     expectedSHA,
		size:    info.Size(),
		modNano: info.ModTime().UnixNano(),
		ok:      true,
	}
	v.mu.Unlock()
}

func statVerifiedRegularFile(path string, expectedBytes int64) (int64, int64, bool) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return 0, 0, false
	}
	if expectedBytes > 0 && info.Size() != expectedBytes {
		return 0, 0, false
	}
	return info.Size(), info.ModTime().UnixNano(), true
}

func (v *speechAssetVerifier) invalidateFile(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	key := filepath.Clean(path)
	v.mu.Lock()
	delete(v.entries, key)
	v.mu.Unlock()
}

// isVerifiedCached checks only the in-memory verification cache against file
// metadata (os.Lstat) without opening or hashing the file.
func (v *speechAssetVerifier) isVerifiedCached(root, path, expectedSHA string, expectedBytes int64) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(path) == "" || !isRegularFileWithoutLinks(root, path) {
		return false
	}
	size, modNano, ok := statVerifiedRegularFile(path, expectedBytes)
	if !ok {
		return false
	}
	key := filepath.Clean(path)
	v.mu.Lock()
	cached, hit := v.entries[key]
	v.mu.Unlock()
	return hit && cached.ok && cached.sha == expectedSHA && cached.size == size && cached.modNano == modNano
}

func (v *speechAssetVerifier) verifyFile(root, path, expectedSHA string, expectedBytes int64) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(path) == "" || !isRegularFileWithoutLinks(root, path) {
		return false
	}
	size, modNano, ok := statVerifiedRegularFile(path, expectedBytes)
	if !ok {
		return false
	}
	key := filepath.Clean(path)

	v.mu.Lock()
	gen := v.generation
	if cached, hit := v.entries[key]; hit && cached.sha == expectedSHA && cached.size == size && cached.modNano == modNano {
		result := cached.ok
		v.mu.Unlock()
		return result
	}
	hashFn := v.hashFn
	v.mu.Unlock()

	if hashFn == nil {
		hashFn = fileMatchesSHA256
	}
	match, hashErr := hashFn(path, expectedSHA)
	verified := hashErr == nil && match

	// Revalidate file identity after hashing so concurrent mutations are never cached as valid.
	afterSize, afterMod, afterOK := statVerifiedRegularFile(path, expectedBytes)
	if !afterOK || afterSize != size || afterMod != modNano {
		return false
	}

	v.mu.Lock()
	if gen == v.generation {
		v.entries[key] = speechVerifiedEntry{
			sha:     expectedSHA,
			size:    size,
			modNano: modNano,
			ok:      verified,
		}
	}
	v.mu.Unlock()
	return verified
}

func (v *speechAssetVerifier) verifyModel(dataDir, modelID string) speechAssetVerification {
	root := speechASRRoot(dataDir)
	spec, ok := findLocalASRModel(modelID)
	if root == "" || !ok {
		return speechAssetVerification{}
	}
	exe, dll, vad := speechRunnerPaths(dataDir)
	modelPath := speechModelFilePath(dataDir, spec)
	return speechAssetVerification{
		RunnerOK: v.verifyFile(root, exe, speechExeSHA, speechExeBytes),
		DLLOK:    v.verifyFile(root, dll, speechDllSHA, speechDllBytes),
		VADOK:    v.verifyFile(root, vad, speechSileroSHA, speechSileroBytes),
		ModelOK:  v.verifyFile(root, modelPath, spec.SHA256, spec.SizeBytes),
	}
}

type speechInstallPlan struct {
	NeedRunner    bool
	NeedVAD       bool
	NeedModel     bool
	DownloadBytes uint64
	StagingBytes  uint64
	RequiredBytes uint64
}

// planSpeechASRInstall builds a single verified installation plan shared by
// disk preflight, Setup sizing, and the updating-user upgrade check.
func planSpeechASRInstall(dataDir string, spec localASRModelSpec) speechInstallPlan {
	verified := speechAssets.verifyModel(dataDir, spec.ID)
	plan := speechInstallPlan{
		NeedRunner: !verified.RunnerOK || !verified.DLLOK,
		NeedVAD:    !verified.VADOK,
		NeedModel:  !verified.ModelOK,
	}
	if !plan.NeedRunner && !plan.NeedVAD && !plan.NeedModel {
		return plan
	}
	root := speechASRRoot(dataDir)
	if plan.NeedRunner {
		zipPath := filepath.Join(root, speechRunnerZipName)
		if !speechAssets.verifyFile(root, zipPath, speechRunnerZipSHA, speechRunnerZipBytes) {
			plan.DownloadBytes += remainingPartialBytes(zipPath, speechRunnerZipSHA, speechRunnerZipBytes)
		}
		// Zip plus extracted staging copies alongside any existing live binaries.
		plan.StagingBytes += uint64(speechRunnerZipBytes + speechExeBytes + speechDllBytes)
	}
	if plan.NeedVAD {
		_, _, vad := speechRunnerPaths(dataDir)
		plan.DownloadBytes += remainingPartialBytes(vad, speechSileroSHA, speechSileroBytes)
		plan.StagingBytes += uint64(speechSileroBytes)
	}
	if plan.NeedModel && spec.SizeBytes > 0 {
		modelPath := speechModelFilePath(dataDir, spec)
		plan.DownloadBytes += remainingPartialBytes(modelPath, spec.SHA256, spec.SizeBytes)
		plan.StagingBytes += uint64(spec.SizeBytes) //nolint:gosec // SizeBytes is strictly positive.
	}
	plan.RequiredBytes = plan.DownloadBytes + plan.StagingBytes + speechInstallSpaceSlack
	// Avoid double-counting model bytes already counted in DownloadBytes when
	// no previous copy occupies the live destination.
	if plan.NeedModel && spec.SizeBytes > 0 {
		modelPath := speechModelFilePath(dataDir, spec)
		if _, err := os.Lstat(modelPath); err != nil {
			plan.RequiredBytes -= uint64(spec.SizeBytes) //nolint:gosec // SizeBytes is strictly positive.
		}
	}
	return plan
}

func remainingPartialBytes(destination, sha string, expectedBytes int64) uint64 {
	if expectedBytes <= 0 {
		return 0
	}
	partial := destination + "." + sha + ".partial"
	info, err := os.Lstat(partial)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return uint64(expectedBytes)
	}
	if info.Size() == expectedBytes {
		// Never open or SHA-256 hash a .partial file from read-only status or
		// planning paths: an active download may finish and rename it
		// concurrently, and holding a read handle on Windows causes
		// ERROR_SHARING_VIOLATION. Only treat a full-length partial as zero
		// remaining bytes if it already has a metadata-matched cache hit;
		// otherwise budget conservatively until tryActivateCompletePartial
		// verifies it during installation.
		if speechAssets.isVerifiedCached(filepath.Dir(partial), partial, sha, expectedBytes) {
			return 0
		}
		return uint64(expectedBytes)
	}
	if info.Size() > 0 && info.Size() < expectedBytes {
		return uint64(expectedBytes - info.Size()) //nolint:gosec // difference is strictly positive.
	}
	return uint64(expectedBytes)
}

func configureSpeechLocalASR(asr *voice.WorkerConfig, settings config.VoiceSettings, locale, executablePath, dataDir string) {
	spec, ok := findLocalASRModel(settings.ASRLocalModel)
	if !ok {
		return
	}
	if !speechAssets.verifyModel(dataDir, spec.ID).AllOK() {
		return
	}
	exe, _, vad := speechRunnerPaths(dataDir)
	modelPath := speechModelFilePath(dataDir, spec)
	// Managed speech_local only executes the bundled first-party worker; never
	// fall back to a leftover custom ASRWorkerPath.
	command := resolveWorkerBinary("", executablePath, dataDir, "voice-parakeet-worker")
	if command == "" {
		return
	}
	asr.Command = command
	device := settings.ASRDevice
	if device == "" {
		device = config.ASRDeviceAuto
	}
	args := []string{
		"-server-engine", "speech",
		"-server-path", exe,
		"-server-model", modelPath,
		"-server-vad-model", vad,
		"-server-device", device,
		"-server-port", strconv.Itoa(settings.ParakeetServerPort),
	}
	if lang := config.ResolveASRLanguage(settings, locale); lang != "" {
		args = append(args, "-language", lang)
	}
	asr.Args = args
}

// applyVoiceSettingsTransition reconfigures workers after a settings save and
// restores every role whose persisted policy says it should be ready. Callers
// hold s.motion.life.HoldSettings() via updateSettingsAndRuntime.
func (s *Server) applyVoiceSettingsTransition(previous, next config.Settings) {
	nextConfig := voiceManagerConfigWithLocale(next.Voice, setupLocaleFromSettings(next), s.voiceExecutable, s.voiceDataDir)
	previousRoles := voiceAutoloadRoles(previous.Voice)
	nextRoles := voiceAutoloadRoles(next.Voice)
	if s.voice.Worker(voice.RoleASR).MatchesConfig(nextConfig.ASR) &&
		s.voice.Worker(voice.RoleTTS).MatchesConfig(nextConfig.TTS) &&
		slices.Equal(previousRoles, nextRoles) {
		return
	}
	s.stopVoiceAutoload()
	s.voice.Configure(nextConfig)
	s.startVoiceAutoload(next.Voice)
}

// reconcileVoiceRuntime re-evaluates worker configs against disk after a
// standalone asset download without mutating persisted settings, serialized
// with normal settings saves under s.motion.life.HoldSettings().
func (s *Server) reconcileVoiceRuntime() {
	if s.voice == nil {
		return
	}
	release := s.motion.life.HoldSettings()
	defer release()
	current, _ := s.store.Snapshot()
	nextConfig := voiceManagerConfigWithLocale(current.Voice, setupLocaleFromSettings(current), s.voiceExecutable, s.voiceDataDir)
	if s.voice.Worker(voice.RoleASR).MatchesConfig(nextConfig.ASR) &&
		s.voice.Worker(voice.RoleTTS).MatchesConfig(nextConfig.TTS) {
		return
	}
	s.stopVoiceAutoload()
	s.voice.Configure(nextConfig)
	s.startVoiceAutoload(current.Voice)
}

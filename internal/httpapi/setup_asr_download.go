package httpapi

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
)

var errASRSelectionChanged = errors.New("speech input selection changed during the upgrade; the downloaded model was kept without changing your settings")

// asrUpgradeSelection captures only the non-secret ASR selection fields needed
// to ensure an upgrade never overwrites a concurrent user settings change.
type asrUpgradeSelection struct {
	ASRProvider        string
	ParakeetSource     string
	ASRLocalModel      string
	ASRDevice          string
	ASRLanguage        string
	ParakeetServerPort int
	ASRWorkerPath      string
	ASRWorkerArgs      []string
}

func snapshotASRSelection(v config.VoiceSettings) asrUpgradeSelection {
	return asrUpgradeSelection{
		ASRProvider:        v.ASRProvider,
		ParakeetSource:     v.ParakeetSource,
		ASRLocalModel:      v.ASRLocalModel,
		ASRDevice:          v.ASRDevice,
		ASRLanguage:        v.ASRLanguage,
		ParakeetServerPort: v.ParakeetServerPort,
		ASRWorkerPath:      v.ASRWorkerPath,
		ASRWorkerArgs:      append([]string(nil), v.ASRWorkerArgs...),
	}
}

func (s asrUpgradeSelection) matches(v config.VoiceSettings) bool {
	return s.ASRProvider == v.ASRProvider &&
		s.ParakeetSource == v.ParakeetSource &&
		s.ASRLocalModel == v.ASRLocalModel &&
		s.ASRDevice == v.ASRDevice &&
		s.ASRLanguage == v.ASRLanguage &&
		s.ParakeetServerPort == v.ParakeetServerPort &&
		s.ASRWorkerPath == v.ASRWorkerPath &&
		slices.Equal(s.ASRWorkerArgs, v.ASRWorkerArgs)
}

type setupASRInstallRequest struct {
	Model  string `json:"model"`
	Device string `json:"device,omitempty"`
	// enable turns voice on when installation completes (used by Setup install plans).
	enable bool
	// activate switches saved settings to speech_local + model + device when
	// installation completes. Setup install plans set activate=true; standalone
	// Settings > Voice downloads leave activate=false so unsaved drafts never
	// race or collide with Settings > Save.
	activate bool
	// upgradeFrom records the non-secret ASR selection fields for an updating-user
	// upgrade so concurrent ASR edits are never overwritten or interrupted.
	upgradeFrom *asrUpgradeSelection
	upgradeID   string
}

type setupASRInstallResult struct {
	Model       string
	Device      string
	Enable      bool
	Activate    bool
	UpgradeFrom *asrUpgradeSelection
}

type speechArchiveExpectation struct {
	sha      string
	maxBytes int64
}

var speechRunnerArchiveExpected = map[string]speechArchiveExpectation{
	"speech.exe": {sha: speechExeSHA, maxBytes: 80 << 20},
	"speech.dll": {sha: speechDllSHA, maxBytes: 80 << 20},
}

func (m *setupManager) validateASRInstall(request setupASRInstallRequest) (localASRModelSpec, setupASRInstallRequest, error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return localASRModelSpec{}, request, errors.New("managed local speech recognition installation is currently supported on Windows/amd64 only")
	}
	modelID := strings.ToLower(strings.TrimSpace(request.Model))
	if modelID == "" {
		modelID = config.DefaultASRLocalModel
	}
	spec, ok := findLocalASRModel(modelID)
	if !ok {
		return localASRModelSpec{}, request, fmt.Errorf("unknown local speech recognition model %q", request.Model)
	}
	device := strings.ToLower(strings.TrimSpace(request.Device))
	if device == "" {
		device = config.ASRDeviceAuto
	}
	if device != config.ASRDeviceAuto && device != config.ASRDeviceGPU && device != config.ASRDeviceCPU {
		return localASRModelSpec{}, request, fmt.Errorf("unknown local speech recognition device %q", request.Device)
	}
	request.Model = spec.ID
	request.Device = device
	return spec, request, nil
}

func (m *setupManager) StartASRInstall(request setupASRInstallRequest) (setupJob, error) {
	spec, normalized, err := m.validateASRInstall(request)
	if err != nil {
		return setupJob{}, err
	}
	// Standalone Settings > Voice downloads never silently overwrite saved settings.
	normalized.activate = false
	normalized.enable = false
	return m.startJob("speech_asr", spec.ID, normalized.Device, spec.Name+" installation queued.", func(ctx context.Context, id string) {
		err := m.installSpeechASR(ctx, id, spec, normalized)
		m.finishJob(ctx, id, err, spec.Name)
	})
}

func (m *setupManager) installSpeechASR(ctx context.Context, id string, spec localASRModelSpec, request setupASRInstallRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.setJobPhase(id, "checking_storage", "Checking storage and prerequisites for "+spec.Name+".")
	m.updateJob(id, setupJobRunning, "Checking storage and prerequisites for "+spec.Name+".", "")
	if err := m.preflightSpeechASRInstall(spec); err != nil {
		return err
	}
	plan := planSpeechASRInstall(m.dataDir, spec)
	m.setJobPhase(id, "downloading", "Downloading "+spec.Name+" assets.")
	if err := m.downloadSpeechASRAssets(ctx, id, spec, plan.NeedRunner); err != nil {
		return err
	}
	wasRunning, err := m.stageAndActivateSpeechRunner(ctx, id, spec, plan.NeedRunner, request)
	if err != nil {
		m.rollbackStoppedASRWorker(wasRunning)
		return err
	}
	result := setupASRInstallResult{
		Model:       spec.ID,
		Device:      request.Device,
		Enable:      request.enable,
		Activate:    request.activate,
		UpgradeFrom: request.upgradeFrom,
	}
	if m.onASR != nil {
		if err := m.onASR(context.WithoutCancel(ctx), result); err != nil {
			m.rollbackStoppedASRWorker(wasRunning)
			return err
		}
	}
	m.markJobCommitted(id)
	if wasRunning && m.restoreSpeechASR != nil {
		m.setJobPhase(id, "restoring_worker", spec.Name+" verified; loading speech input worker.")
		m.updateJob(id, setupJobRunning, spec.Name+" verified; restoring speech input worker.", "")
		// Observe the server lifecycle context (m.ctx) so shutdown cancels
		// cleanly instead of blocking up to voiceModelLoadTimeout.
		if err := m.restoreSpeechASR(m.ctx); err != nil {
			return fmt.Errorf("restart speech input worker after install: %w", err)
		}
	}
	return nil
}

func (m *setupManager) rollbackStoppedASRWorker(wasRunning bool) {
	if !wasRunning || m.restoreAnyASR == nil {
		return
	}
	_ = m.restoreAnyASR(m.ctx)
}

func (m *setupManager) downloadSpeechASRAssets(ctx context.Context, id string, spec localASRModelSpec, includeRunnerZip bool) error {
	downloader := m.downloadSpeechAsset
	if downloader == nil {
		downloader = m.downloadVerifiedParakeetAsset
	}
	root := speechASRRoot(m.dataDir)
	for _, asset := range speechASRDownloadAssets(m.dataDir, spec, includeRunnerZip) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := downloader(ctx, id, asset); err != nil {
			return err
		}
		speechAssets.recordVerified(root, asset.destination, asset.sha256, asset.expectedBytes)
	}
	return ctx.Err()
}

func (m *setupManager) stageAndActivateSpeechRunner(
	ctx context.Context,
	id string,
	spec localASRModelSpec,
	needsRunnerReplace bool,
	request setupASRInstallRequest,
) (bool, error) {
	exe, dll, vad := speechRunnerPaths(m.dataDir)
	modelPath := speechModelFilePath(m.dataDir, spec)
	runnerDir := filepath.Dir(exe)
	zipPath := filepath.Join(speechASRRoot(m.dataDir), speechRunnerZipName)

	var stagedDir string
	if needsRunnerReplace && m.extractSpeechRunner == nil {
		m.setJobPhase(id, "verifying", "Extracting and verifying speech.cpp runtime.")
		m.updateJob(id, setupJobRunning, "Extracting and verifying speech.cpp runtime.", "")
		var err error
		stagedDir, err = stageVerifiedSpeechZip(ctx, zipPath, runnerDir, speechRunnerArchiveExpected)
		if err != nil {
			return false, err
		}
		defer func() { _ = os.RemoveAll(stagedDir) }()
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}

	// Atomically guard against late cancellation before stopping any running
	// worker or modifying live files/settings.
	if err := m.beginJobCommit(ctx, id); err != nil {
		return false, err
	}
	m.setJobPhase(id, "activating", "Activating "+spec.Name+".")

	// Only stop an active ASR worker right before replacing its binaries or
	// switching active settings, never during the long network download.
	wasRunning := false
	if request.upgradeFrom != nil && m.prepareASRUpgrade != nil {
		var err error
		wasRunning, err = m.prepareASRUpgrade(m.ctx, request.upgradeFrom)
		if err != nil {
			if errors.Is(err, errASRSelectionChanged) {
				return false, err
			}
			return false, fmt.Errorf("stop active speech input worker before activation: %w", err)
		}
		if wasRunning {
			m.updateJob(id, setupJobRunning, "Stopped the active speech input worker for activation.", "")
		}
	} else if (needsRunnerReplace || request.activate) && m.prepareSpeechASR != nil {
		var err error
		wasRunning, err = m.prepareSpeechASR(m.ctx)
		if err != nil {
			return false, fmt.Errorf("stop active speech input worker before activation: %w", err)
		}
		if wasRunning {
			m.updateJob(id, setupJobRunning, "Stopped the active speech input worker for activation.", "")
		}
	}

	if needsRunnerReplace {
		if err := m.replaceSpeechRunnerFiles(zipPath, stagedDir, runnerDir, spec); err != nil {
			return wasRunning, err
		}
	}
	return wasRunning, verifyRegularFiles(exe, dll, vad, modelPath)
}

func (m *setupManager) replaceSpeechRunnerFiles(zipPath, stagedDir, runnerDir string, spec localASRModelSpec) error {
	speechAssets.invalidate()
	if m.extractSpeechRunner != nil {
		if err := m.extractSpeechRunner(zipPath, runnerDir); err != nil {
			return err
		}
	} else {
		retried, err := activateStagedSpeechRunner(m.ctx, stagedDir, runnerDir, speechRunnerArchiveExpected)
		if err != nil {
			return err
		}
		if retried && !allRunnerFilesMatch(m.ctx, runnerDir, speechRunnerArchiveExpected) {
			return errors.New("speech.cpp runtime SHA-256 verification failed after rename retry")
		}
	}
	exe, dll, vad := speechRunnerPaths(m.dataDir)
	modelPath := speechModelFilePath(m.dataDir, spec)
	root := speechASRRoot(m.dataDir)
	speechAssets.recordVerified(root, exe, speechExeSHA, speechExeBytes)
	speechAssets.recordVerified(root, dll, speechDllSHA, speechDllBytes)
	speechAssets.recordVerified(root, vad, speechSileroSHA, speechSileroBytes)
	speechAssets.recordVerified(root, modelPath, spec.SHA256, spec.SizeBytes)
	return nil
}

func (m *setupManager) preflightSpeechASRInstall(spec localASRModelSpec) error {
	checkVulkan := m.checkVulkanLoader
	if checkVulkan == nil {
		checkVulkan = detectVulkanLoader
	}
	if !checkVulkan() {
		return errors.New("the Windows Vulkan runtime (vulkan-1.dll) was not found; install or update your GPU driver before installing local speech.cpp models")
	}
	if m.executablePath != "" {
		worker := resolveWorkerBinary("", m.executablePath, m.dataDir, "voice-parakeet-worker")
		if !isRegularFile(worker) {
			return errors.New("the bundled speech input worker is missing; repair or reinstall MagicHandy")
		}
	}
	root := speechASRRoot(m.dataDir)
	if err := os.MkdirAll(filepath.Join(root, "models"), 0o750); err != nil {
		return fmt.Errorf("prepare local speech recognition directory: %w", err)
	}
	probe, err := os.CreateTemp(root, ".write-check-*")
	if err != nil {
		return fmt.Errorf("local speech recognition directory is not writable: %w", err)
	}
	probeName := probe.Name()
	if closeErr := probe.Close(); closeErr != nil {
		_ = os.Remove(probeName)
		return fmt.Errorf("verify local speech recognition directory: %w", closeErr)
	}
	if err := os.Remove(probeName); err != nil {
		return fmt.Errorf("clean up local speech recognition write check: %w", err)
	}
	required := speechModelRemainingBytes(m.dataDir, spec)
	if required == 0 {
		return nil
	}
	available, err := setupAvailableBytes(root)
	if err != nil {
		return fmt.Errorf("check free space for %s: %w", spec.Name, err)
	}
	if available < required {
		return fmt.Errorf(
			"not enough free space for %s: %d MiB available, about %d MiB still required",
			spec.Name, available/(1<<20), required/(1<<20),
		)
	}
	return nil
}

// extractVerifiedSpeechZipWithExpected unpacks and verifies all expected runner
// files into a staging directory first, and moves them into runnerDir only
// after every required archive entry passes SHA-256 verification.
func extractVerifiedSpeechZipWithExpected(
	ctx context.Context,
	zipPath, runnerDir string,
	expected map[string]speechArchiveExpectation,
) error {
	if allRunnerFilesMatch(ctx, runnerDir, expected) {
		return nil
	}
	stagedDir, err := stageVerifiedSpeechZip(ctx, zipPath, runnerDir, expected)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stagedDir) }()
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = activateStagedSpeechRunner(ctx, stagedDir, runnerDir, expected)
	return err
}

func allRunnerFilesMatch(ctx context.Context, runnerDir string, expected map[string]speechArchiveExpectation) bool {
	for name, want := range expected {
		if ok, err := fileMatchesSHA256Context(ctx, filepath.Join(runnerDir, name), want.sha); err != nil || !ok {
			return false
		}
	}
	return true
}

func stageVerifiedSpeechZip(
	ctx context.Context,
	zipPath, runnerDir string,
	expected map[string]speechArchiveExpectation,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(runnerDir, 0o750); err != nil {
		return "", fmt.Errorf("prepare speech.cpp runner directory: %w", err)
	}
	stagedDir, err := os.MkdirTemp(runnerDir, ".staging-*")
	if err != nil {
		return "", fmt.Errorf("create speech.cpp staging directory: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(stagedDir)
		}
	}()

	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open speech.cpp archive: %w", err)
	}
	defer func() { _ = reader.Close() }()

	extracted := make(map[string]bool, len(expected))
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		base := strings.ToLower(path.Base(strings.ReplaceAll(entry.Name, `\`, "/")))
		want, needed := expected[base]
		if !needed || extracted[base] {
			continue
		}
		dest := filepath.Join(stagedDir, base)
		if err := extractVerifiedZipEntry(ctx, entry, dest, want.sha, want.maxBytes); err != nil {
			return "", fmt.Errorf("extract %s: %w", base, err)
		}
		extracted[base] = true
	}
	for name := range expected {
		if !extracted[name] {
			return "", fmt.Errorf("speech.cpp archive is missing %s", name)
		}
	}
	cleanup = false
	return stagedDir, nil
}

func activateStagedSpeechRunner(ctx context.Context, stagedDir, runnerDir string, expected map[string]speechArchiveExpectation) (bool, error) {
	return activateStagedSpeechRunnerWithRename(ctx, stagedDir, runnerDir, expected, renameWithRetry)
}

func activateStagedSpeechRunnerWithRename(
	ctx context.Context,
	stagedDir, runnerDir string,
	expected map[string]speechArchiveExpectation,
	renameFn func(context.Context, string, string) (bool, error),
) (bool, error) {
	names := make([]string, 0, len(expected))
	for name := range expected {
		names = append(names, name)
	}
	slices.Sort(names)

	type swappedEntry struct {
		name   string
		dst    string
		backup string
		hadOld bool
	}
	swapped := make([]swappedEntry, 0, len(names))
	rollback := func() error {
		var rollbackErrs []error
		restoreCtx := context.WithoutCancel(ctx)
		for i := len(swapped) - 1; i >= 0; i-- {
			entry := swapped[i]
			if entry.hadOld {
				if _, err := renameFn(restoreCtx, entry.backup, entry.dst); err != nil {
					rollbackErrs = append(rollbackErrs, fmt.Errorf("restore %s backup: %w", entry.name, err))
				}
			} else if err := os.Remove(entry.dst); err != nil && !errors.Is(err, os.ErrNotExist) {
				rollbackErrs = append(rollbackErrs, fmt.Errorf("remove partial %s: %w", entry.name, err))
			}
		}
		return errors.Join(rollbackErrs...)
	}

	anyRetried := false
	for _, name := range names {
		src := filepath.Join(stagedDir, name)
		dst := filepath.Join(runnerDir, name)
		backup := dst + ".rollback.bak"
		hadOld := false
		_, statErr := os.Lstat(dst)
		switch {
		case statErr == nil:
			retried, err := renameFn(ctx, dst, backup)
			anyRetried = anyRetried || retried
			if err != nil {
				return anyRetried, errors.Join(fmt.Errorf("backup existing %s: %w", name, err), rollback())
			}
			hadOld = true
		case errors.Is(statErr, os.ErrNotExist):
			// Preserve an existing .rollback.bak from a prior interrupted swap so
			// rollback can restore it if activating the new binary fails.
			if _, bakErr := os.Lstat(backup); bakErr == nil {
				hadOld = true
			} else if !errors.Is(bakErr, os.ErrNotExist) {
				return anyRetried, errors.Join(fmt.Errorf("inspect %s backup: %w", name, bakErr), rollback())
			}
		default:
			return anyRetried, errors.Join(fmt.Errorf("inspect existing %s: %w", name, statErr), rollback())
		}
		retried, err := renameFn(ctx, src, dst)
		anyRetried = anyRetried || retried
		if err != nil {
			var restoreErr error
			if hadOld {
				if _, rErr := renameFn(context.WithoutCancel(ctx), backup, dst); rErr != nil {
					restoreErr = fmt.Errorf("restore %s backup: %w", name, rErr)
				}
			}
			return anyRetried, errors.Join(fmt.Errorf("activate %s: %w", name, err), restoreErr, rollback())
		}
		swapped = append(swapped, swappedEntry{name: name, dst: dst, backup: backup, hadOld: hadOld})
	}
	for _, entry := range swapped {
		if entry.hadOld {
			_ = os.Remove(entry.backup)
		}
	}
	return anyRetried, nil
}

func extractVerifiedZipEntry(ctx context.Context, entry *zip.File, destination, expectedSHA string, maxBytes int64) error {
	src, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	out, err := os.CreateTemp(filepath.Dir(destination), "."+filepath.Base(destination)+"-*")
	if err != nil {
		return err
	}
	tmp := out.Name()
	keepTmp := false
	defer func() {
		if !keepTmp {
			_ = os.Remove(tmp)
		}
	}()

	written, copyErr := copyWithContext(ctx, out, io.LimitReader(src, maxBytes+1))
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil {
		return errors.Join(copyErr, syncErr, closeErr)
	}
	if written > maxBytes {
		return fmt.Errorf("archive entry exceeded %d MiB limit", maxBytes>>20)
	}
	match, hashErr := fileMatchesSHA256Context(ctx, tmp, expectedSHA)
	if hashErr != nil {
		return hashErr
	}
	if !match {
		return errors.New("SHA-256 verification failed after extraction")
	}
	retried, err := renameWithRetry(ctx, tmp, destination)
	if err != nil {
		return err
	}
	keepTmp = true
	if retried {
		match, hashErr := fileMatchesSHA256Context(ctx, destination, expectedSHA)
		if hashErr != nil {
			return hashErr
		}
		if !match {
			_ = os.Remove(destination)
			return errors.New("SHA-256 verification failed after extraction rename retry")
		}
	}
	return nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 256<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			written, writeErr := dst.Write(buf[:n])
			total += int64(written)
			if writeErr != nil {
				return total, writeErr
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return total, nil
			}
			return total, readErr
		}
	}
}

func (s *Server) handleSetupASRInstall(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	var request setupASRInstallRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	job, err := s.setup.StartASRInstall(request)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installation": job})
}

func (s *Server) applyInstalledASR(ctx context.Context, result setupASRInstallResult) error {
	defer s.voiceASRUpgrades.invalidate()
	if !result.Activate {
		// Standalone Settings download: preserve saved settings and reconcile
		// the supervisor immediately in case the installed assets satisfy the
		// already-saved speech_local selection.
		s.reconcileVoiceRuntime()
		return nil
	}
	_, _, saveErr, runtimeErr := s.updateSettingsAndRuntime(ctx, func(current config.Settings) (config.Settings, error) {
		if prev := result.UpgradeFrom; prev != nil && !prev.matches(current.Voice) {
			return current, errASRSelectionChanged
		}
		if current.Voice.ASRProvider != config.VoiceASRProviderLocal {
			current.Voice.ASRWorkerPath = ""
			current.Voice.ASRWorkerArgs = nil
		}
		current.Voice.ASRProvider = config.VoiceASRProviderLocal
		current.Voice.ASRLocalModel = result.Model
		current.Voice.ASRDevice = result.Device
		if current.Voice.ParakeetServerPort <= 0 {
			current.Voice.ParakeetServerPort = config.DefaultParakeetServerPort
		}
		if result.Enable {
			current.Voice.Enabled = true
		}
		return current, nil
	})
	return errors.Join(saveErr, runtimeErr)
}

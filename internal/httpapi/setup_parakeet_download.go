package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	parakeetRunnerURL     = "https://github.com/mudler/parakeet.cpp/releases/download/v0.4.0/parakeet-v0.4.0-bin-win-cpu-x64.zip"
	parakeetRunnerSHA     = "2880150a1bad2944baed46f2e6bb9f1bc55263a9f2bb85573785a7ec4fa35f27"
	parakeetModelRevision = "bf0af9f425fa01809cadec671b3cb672709d13e9"
	parakeetModelURL      = "https://huggingface.co/mudler/parakeet-cpp-gguf/resolve/" + parakeetModelRevision + "/tdt-0.6b-v3-q4_k.gguf?download=true"
	parakeetModelSHA      = "993d73feb4206dadda865ab25bd64b50c48dc4d013c3bf6126a721f28b1d5ee8"

	parakeetInstallSpaceFloor = uint64(750 << 20)
	parakeetInstallSpaceSlack = uint64(64 << 20)
	parakeetRunnerMaxBytes    = int64(32 << 20)
	parakeetModelMaxBytes     = int64(1 << 30)
	parakeetDownloadAttempts  = 3
	parakeetReadIdleTimeout   = 90 * time.Second
)

type parakeetDownloadAsset struct {
	label         string
	url           string
	destination   string
	sha256        string
	expectedBytes int64
	maxBytes      int64
}

var errParakeetRangeComplete = errors.New("saved partial already contains the complete response")

func parakeetInstallPaths(dataDir string) setupParakeetInstallResult {
	return setupParakeetInstallResult{
		ServerPath: filepath.Join(dataDir, "voice", "parakeet", "runner", "parakeet-server.exe"),
		ModelPath:  filepath.Join(dataDir, "voice", "parakeet", "tdt-0.6b-v3-q4_k.gguf"),
	}
}

func parakeetDownloadAssets(dataDir string) []parakeetDownloadAsset {
	root := filepath.Join(dataDir, "voice", "parakeet")
	return []parakeetDownloadAsset{
		{
			label:       "Parakeet runner",
			url:         parakeetRunnerURL,
			destination: filepath.Join(root, "parakeet-v0.4.0-bin-win-cpu-x64.zip"),
			sha256:      parakeetRunnerSHA,
			maxBytes:    parakeetRunnerMaxBytes,
		},
		{
			label:       "Parakeet model",
			url:         parakeetModelURL,
			destination: filepath.Join(root, "tdt-0.6b-v3-q4_k.gguf"),
			sha256:      parakeetModelSHA,
			maxBytes:    parakeetModelMaxBytes,
		},
	}
}

func parakeetPartialPath(asset parakeetDownloadAsset) string {
	return asset.destination + "." + asset.sha256 + ".partial"
}

func inspectParakeetPartial(dataDir string) (int64, bool) {
	var bytes int64
	found := false
	for _, asset := range parakeetDownloadAssets(dataDir) {
		if info, err := os.Stat(parakeetPartialPath(asset)); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			bytes += info.Size()
			found = true
		}
	}
	return bytes, found
}

func preflightParakeetInstall(dataDir string) error {
	root := filepath.Join(dataDir, "voice", "parakeet")
	if err := os.MkdirAll(root, 0o750); err != nil {
		return fmt.Errorf("prepare Parakeet module directory: %w", err)
	}
	probe, err := os.CreateTemp(root, ".write-check-*")
	if err != nil {
		return fmt.Errorf("managed Parakeet module directory is not writable: %w", err)
	}
	probeName := probe.Name()
	if closeErr := probe.Close(); closeErr != nil {
		_ = os.Remove(probeName)
		return fmt.Errorf("verify Parakeet module directory: %w", closeErr)
	}
	if err := os.Remove(probeName); err != nil {
		return fmt.Errorf("clean up Parakeet write check: %w", err)
	}

	var reusable uint64
	for _, asset := range parakeetDownloadAssets(dataDir) {
		for _, candidate := range []string{asset.destination, parakeetPartialPath(asset)} {
			if info, statErr := os.Stat(candidate); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
				reusable += uint64(info.Size()) //nolint:gosec // The positive-size guard makes this conversion safe.
			}
		}
	}
	if reusable > parakeetInstallSpaceFloor-parakeetInstallSpaceSlack {
		reusable = parakeetInstallSpaceFloor - parakeetInstallSpaceSlack
	}
	required := parakeetInstallSpaceFloor - reusable
	available, err := setupAvailableBytes(root)
	if err != nil {
		return fmt.Errorf("check free space for Parakeet: %w", err)
	}
	if available < required {
		return fmt.Errorf(
			"not enough free space for Parakeet: %d MiB available, about %d MiB still required",
			available/(1<<20), required/(1<<20),
		)
	}
	return nil
}

func (m *setupManager) downloadParakeetAssets(ctx context.Context, id string) error {
	for _, asset := range parakeetDownloadAssets(m.dataDir) {
		if err := m.downloadVerifiedParakeetAsset(ctx, id, asset); err != nil {
			return err
		}
	}
	return nil
}

func (m *setupManager) downloadVerifiedParakeetAsset(ctx context.Context, id string, asset parakeetDownloadAsset) error {
	if match, err := fileMatchesSHA256Context(ctx, asset.destination, asset.sha256); err == nil && match {
		m.updateJob(id, setupJobRunning, asset.label+" already downloaded and verified.", "")
		return nil
	} else if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := os.MkdirAll(filepath.Dir(asset.destination), 0o750); err != nil {
		return fmt.Errorf("prepare %s download: %w", strings.ToLower(asset.label), err)
	}

	partial := parakeetPartialPath(asset)
	if activated, err := m.tryActivateCompletePartial(ctx, id, asset, partial); err != nil || activated {
		return err
	}

	var lastErr error
	for attempt := 1; attempt <= parakeetDownloadAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		lastErr = m.verifyDownloadAttempt(ctx, id, asset, partial)
		if lastErr == nil {
			retried, err := replaceVerifiedAsset(ctx, partial, asset.destination)
			if err != nil {
				speechAssets.invalidateFile(asset.destination)
				return fmt.Errorf("activate verified %s: %w", strings.ToLower(asset.label), err)
			}
			if retried {
				if err := revalidateActivatedAsset(ctx, asset); err != nil {
					speechAssets.invalidateFile(asset.destination)
					return fmt.Errorf("revalidate activated %s after retry: %w", strings.ToLower(asset.label), err)
				}
			}
			m.updateJob(id, setupJobRunning, asset.label+" downloaded and verified.", "")
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt < parakeetDownloadAttempts {
			if err := m.waitDownloadRetry(ctx, id, asset.label, attempt); err != nil {
				return err
			}
		}
	}
	if _, statErr := os.Stat(partial); statErr == nil {
		return fmt.Errorf("download %s after %d attempts: %w; partial data was kept for resume", strings.ToLower(asset.label), parakeetDownloadAttempts, lastErr)
	}
	return fmt.Errorf("download %s after %d attempts: %w", strings.ToLower(asset.label), parakeetDownloadAttempts, lastErr)
}

func (m *setupManager) tryActivateCompletePartial(ctx context.Context, id string, asset parakeetDownloadAsset, partial string) (bool, error) {
	info, err := os.Lstat(partial)
	if err != nil {
		return false, nil
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, fmt.Errorf("refusing to write %s partial through a link or non-regular file", strings.ToLower(asset.label))
	}
	if asset.expectedBytes <= 0 || info.Size() != asset.expectedBytes {
		return false, nil
	}
	match, hashErr := fileMatchesSHA256Context(ctx, partial, asset.sha256)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if hashErr != nil {
		return false, fmt.Errorf("verify saved %s download: %w", strings.ToLower(asset.label), hashErr)
	}
	if match {
		retried, err := replaceVerifiedAsset(ctx, partial, asset.destination)
		if err != nil {
			speechAssets.invalidateFile(asset.destination)
			return false, fmt.Errorf("activate verified %s: %w", strings.ToLower(asset.label), err)
		}
		if retried {
			if err := revalidateActivatedAsset(ctx, asset); err != nil {
				speechAssets.invalidateFile(asset.destination)
				return false, fmt.Errorf("revalidate activated %s after retry: %w", strings.ToLower(asset.label), err)
			}
		}
		m.updateJob(id, setupJobRunning, asset.label+" verified from saved download.", "")
		return true, nil
	}
	if rmErr := os.Remove(partial); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
		return false, fmt.Errorf("remove corrupt %s partial: %w", strings.ToLower(asset.label), rmErr)
	}
	if spaceErr := checkReplacementFreeSpace(asset); spaceErr != nil {
		return false, spaceErr
	}
	return false, nil
}

func revalidateActivatedAsset(ctx context.Context, asset parakeetDownloadAsset) error {
	match, err := fileMatchesSHA256Context(ctx, asset.destination, asset.sha256)
	if err != nil {
		return err
	}
	if !match {
		return errors.New("SHA-256 verification failed after rename retry")
	}
	return nil
}

var checkFreeDiskSpace = setupAvailableBytes

func checkReplacementFreeSpace(asset parakeetDownloadAsset) error {
	if asset.expectedBytes <= 0 {
		return nil
	}
	available, err := checkFreeDiskSpace(filepath.Dir(asset.destination))
	if err != nil {
		return fmt.Errorf("check free space before replacing corrupt %s: %w", strings.ToLower(asset.label), err)
	}
	required := uint64(asset.expectedBytes) + parakeetInstallSpaceSlack
	if available < required {
		return fmt.Errorf(
			"not enough free space to re-download %s after discarding corrupt partial: %d MiB available, about %d MiB required",
			strings.ToLower(asset.label), available/(1<<20), required/(1<<20),
		)
	}
	return nil
}

func (m *setupManager) verifyDownloadAttempt(ctx context.Context, id string, asset parakeetDownloadAsset, partial string) error {
	err := m.downloadParakeetAssetAttempt(ctx, id, asset, partial)
	if errors.Is(err, errParakeetRangeComplete) {
		err = nil
	}
	if err != nil {
		return err
	}
	match, hashErr := fileMatchesSHA256Context(ctx, partial, asset.sha256)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if hashErr != nil {
		return hashErr
	}
	if !match {
		_ = os.Remove(partial)
		return errors.New("SHA-256 verification failed")
	}
	return nil
}

func (m *setupManager) waitDownloadRetry(ctx context.Context, id, label string, attempt int) error {
	m.updateJob(id, setupJobRunning, fmt.Sprintf("%s download interrupted; retry %d of %d will resume.", label, attempt+1, parakeetDownloadAttempts), "")
	timer := time.NewTimer(time.Duration(attempt) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

var verifiedAssetRenameBackoff = []time.Duration{
	100 * time.Millisecond,
	250 * time.Millisecond,
	500 * time.Millisecond,
	time.Second,
	time.Second,
	time.Second,
}

func replaceVerifiedAsset(ctx context.Context, partial, destination string) (bool, error) {
	return renameWithRetry(ctx, partial, destination)
}

func renameWithRetry(ctx context.Context, src, dst string) (bool, error) {
	return renameFileWithRetry(ctx, src, dst, os.Rename, isRetryableRenameError, verifiedAssetRenameBackoff)
}

func renameFileWithRetry(
	ctx context.Context,
	src, dst string,
	renameFn func(string, string) error,
	retryable func(error) bool,
	backoff []time.Duration,
) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	err := renameFn(src, dst)
	retried := false
	for attempt := 0; err != nil && retryable != nil && retryable(err) && attempt < len(backoff); attempt++ {
		retried = true
		timer := time.NewTimer(backoff[attempt])
		select {
		case <-ctx.Done():
			timer.Stop()
			return retried, ctx.Err()
		case <-timer.C:
		}
		err = renameFn(src, dst)
	}
	return retried, err
}

func (m *setupManager) downloadParakeetAssetAttempt(
	ctx context.Context,
	id string,
	asset parakeetDownloadAsset,
	partial string,
) error {
	offset := int64(0)
	if info, err := os.Lstat(partial); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to resume %s through a link or non-regular file", strings.ToLower(asset.label))
		}
		offset = info.Size()
		if offset > asset.maxBytes {
			if err := os.Remove(partial); err != nil {
				return fmt.Errorf("discard oversized partial: %w", err)
			}
			offset = 0
		}
	}

	attemptCtx, cancelAttempt := context.WithCancel(ctx)
	defer cancelAttempt()
	var idleTimedOut atomic.Bool
	idleTimer := time.AfterFunc(parakeetReadIdleTimeout, func() {
		idleTimedOut.Store(true)
		cancelAttempt()
	})
	defer idleTimer.Stop()

	request, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, asset.url, nil)
	if err != nil {
		return fmt.Errorf("prepare %s download request", strings.ToLower(asset.label))
	}
	request.Header.Set("User-Agent", "MagicHandy/ASR-Installer")
	request.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		ResponseHeaderTimeout: 60 * time.Second,
		TLSHandshakeTimeout:   30 * time.Second,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if idleTimedOut.Load() {
			return fmt.Errorf("%s download stalled without receiving data", asset.label)
		}
		// Strip url.Error URLs so signed redirect query strings never reach live logs or UI.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return fmt.Errorf("%s download failed during %s: %w", asset.label, urlErr.Op, urlErr.Err)
		}
		return fmt.Errorf("%s download failed", asset.label)
	}
	defer func() { _ = response.Body.Close() }()

	offset, appendPartial, err := parakeetResponseLayout(response, offset, asset.expectedBytes)
	if err != nil {
		return err
	}
	err = m.writeParakeetResponse(id, asset, partial, response, offset, appendPartial, func() {
		idleTimer.Reset(parakeetReadIdleTimeout)
	})
	if err != nil && ctx.Err() == nil && idleTimedOut.Load() {
		return fmt.Errorf("%s download stalled without receiving data", asset.label)
	}
	return err
}

func parakeetResponseLayout(response *http.Response, offset, expectedBytes int64) (int64, bool, error) {
	switch response.StatusCode {
	case http.StatusOK:
		if expectedBytes > 0 && response.ContentLength > 0 && response.ContentLength != expectedBytes {
			return 0, false, fmt.Errorf("download server returned unexpected content length")
		}
		return 0, false, nil
	case http.StatusPartialContent:
		if offset <= 0 {
			return 0, false, nil
		}
		rangeStart, rangeEnd, rangeTotal, ok := parseContentRange(response.Header.Get("Content-Range"))
		if !ok || rangeStart != offset || rangeEnd < rangeStart {
			return 0, false, fmt.Errorf("download server returned unexpected range offset")
		}
		if rangeTotal > 0 && rangeEnd != rangeTotal-1 {
			return 0, false, fmt.Errorf("download server returned incomplete content range")
		}
		if expectedBytes > 0 && rangeTotal > 0 && rangeTotal != expectedBytes {
			return 0, false, fmt.Errorf("download server returned unexpected range total")
		}
		return offset, true, nil
	case http.StatusRequestedRangeNotSatisfiable:
		if offset > 0 {
			return 0, false, errParakeetRangeComplete
		}
		return 0, false, fmt.Errorf("download server rejected an empty range: HTTP %d", response.StatusCode)
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
		return 0, false, fmt.Errorf("download server returned HTTP %d", response.StatusCode)
	}
}

func (m *setupManager) writeParakeetResponse(
	id string,
	asset parakeetDownloadAsset,
	partial string,
	response *http.Response,
	offset int64,
	appendPartial bool,
	onActivity func(),
) error {
	completed := offset
	total := response.ContentLength
	if appendPartial && total >= 0 {
		total += offset
	}
	if contentTotal := contentRangeTotal(response.Header.Get("Content-Range")); contentTotal > 0 {
		total = contentTotal
	}
	if total > asset.maxBytes {
		return fmt.Errorf("%s exceeded the maximum accepted size", asset.label)
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendPartial {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	output, err := os.OpenFile(partial, flags, 0o600) // #nosec G304 -- fixed app-owned destination.
	if err != nil {
		return err
	}
	m.updateJobProgress(id, asset.label, completed, total)

	buffer := make([]byte, 1<<20)
	lastProgress := time.Now()
	for {
		count, readErr := response.Body.Read(buffer)
		if count > 0 {
			if onActivity != nil {
				onActivity()
			}
			if completed+int64(count) > asset.maxBytes {
				_ = output.Close()
				_ = os.Remove(partial)
				return fmt.Errorf("%s exceeded the maximum accepted size", asset.label)
			}
			written, writeErr := output.Write(buffer[:count])
			completed += int64(written)
			if writeErr != nil {
				_ = output.Close()
				return writeErr
			}
			if written != count {
				_ = output.Close()
				return io.ErrShortWrite
			}
			if time.Since(lastProgress) >= 500*time.Millisecond {
				m.updateJobProgress(id, asset.label, completed, total)
				lastProgress = time.Now()
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			_ = output.Close()
			return readErr
		}
	}
	if err := output.Sync(); err != nil {
		_ = output.Close()
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	m.updateJobProgress(id, asset.label, completed, total)
	return nil
}

func contentRangeTotal(value string) int64 {
	separator := strings.LastIndex(value, "/")
	if separator < 0 || separator == len(value)-1 || value[separator+1:] == "*" {
		return 0
	}
	total, err := strconv.ParseInt(value[separator+1:], 10, 64)
	if err != nil || total <= 0 {
		return 0
	}
	return total
}

func parseContentRange(value string) (start, end, total int64, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(value), "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	rangePart, totalPart, hasSlash := strings.Cut(rest, "/")
	if !hasSlash {
		return 0, 0, 0, false
	}
	startStr, endStr, hasDash := strings.Cut(rangePart, "-")
	if !hasDash || startStr == "" || endStr == "" {
		return 0, 0, 0, false
	}
	s, err := strconv.ParseInt(startStr, 10, 64)
	if err != nil || s < 0 {
		return 0, 0, 0, false
	}
	e, err := strconv.ParseInt(endStr, 10, 64)
	if err != nil || e < s {
		return 0, 0, 0, false
	}
	if totalPart != "*" {
		t, err := strconv.ParseInt(totalPart, 10, 64)
		if err != nil || t <= 0 {
			return 0, 0, 0, false
		}
		total = t
	}
	return s, e, total, true
}

func fileMatchesSHA256(path, expected string) (bool, error) {
	return fileMatchesSHA256Context(context.Background(), path, expected)
}

func fileMatchesSHA256Context(ctx context.Context, path, expected string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, errors.New("not a regular file")
	}
	file, err := os.Open(path) // #nosec G304 -- caller supplies an app-owned setup path.
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	buf := make([]byte, 256<<10)
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, readErr := file.Read(buf)
		if n > 0 {
			_, _ = hash.Write(buf[:n])
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return false, readErr
		}
	}
	return strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected), nil
}

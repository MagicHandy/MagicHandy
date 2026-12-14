package voice

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/voice/protocol"
)

// Audio retention bounds: completed speak audio is kept in memory for the
// lease-gated playback endpoint, capped per request and to the most recent
// few requests so retained audio cannot grow without bound.
const (
	maxRetainedAudioBytes = protocol.MaxAudioBytes
	// One active TTS request plus every request accepted by the bounded queue
	// may complete before ordered browser playback catches up.
	audioRetainCount      = queueCapacity + 1
	maxTranscriptionBytes = 32 << 20
)

// Request lifecycle states shown to the API and UI.
const (
	RequestStateQueued   = "queued"
	RequestStateActive   = "active"
	RequestStateDone     = "done"
	RequestStateCanceled = "canceled"
	RequestStateFailed   = "failed"
)

// PendingRequest tracks one queued or completed work request. Snapshots and
// logs carry only metadata (chunk counts, byte counts, transcript text);
// retained audio is served exclusively through the lease-gated audio
// endpoint and is bounded by the retention constants above.
type PendingRequest struct {
	mu sync.Mutex

	ID        string
	Role      Role
	Type      string
	state     string
	createdAt time.Time

	request     Request
	canceled    bool
	cleanup     func()
	wire        *conn
	cancelSent  bool
	writeCancel context.CancelFunc

	chunks         int
	audio          []byte
	audioFormat    string
	audioTruncated bool
	transcript     []TranscriptCandidate
	rejected       string
	failure        *WorkerError
	firstAudioAt   time.Time
	completedAt    time.Time
	finished       chan struct{}
}

// RequestSnapshot is the JSON view of one request's progress.
type RequestSnapshot struct {
	ID               string                `json:"id"`
	Role             Role                  `json:"role"`
	Type             string                `json:"type"`
	State            string                `json:"state"`
	CreatedAt        string                `json:"created_at"`
	AudioChunks      int                   `json:"audio_chunks,omitempty"`
	AudioBytes       int                   `json:"audio_bytes,omitempty"`
	AudioFormat      string                `json:"audio_format,omitempty"`
	FirstAudioMillis int64                 `json:"first_audio_ms,omitempty"`
	CompletionMillis int64                 `json:"completion_ms,omitempty"`
	AudioTruncated   bool                  `json:"audio_truncated,omitempty"`
	Transcript       []TranscriptCandidate `json:"transcript,omitempty"`
	Rejected         string                `json:"rejected,omitempty"`
	Error            *WorkerError          `json:"error,omitempty"`
}

// Snapshot returns a copy safe to serialize.
func (p *PendingRequest) Snapshot() RequestSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	transcript := append([]TranscriptCandidate(nil), p.transcript...)
	var failure *WorkerError
	if p.failure != nil {
		failureCopy := *p.failure
		failure = &failureCopy
	}
	return RequestSnapshot{
		ID:               p.ID,
		Role:             p.Role,
		Type:             p.Type,
		State:            p.state,
		CreatedAt:        p.createdAt.Format(time.RFC3339),
		AudioChunks:      p.chunks,
		AudioBytes:       len(p.audio),
		AudioFormat:      p.audioFormat,
		FirstAudioMillis: elapsedMillis(p.createdAt, p.firstAudioAt),
		CompletionMillis: elapsedMillis(p.createdAt, p.completedAt),
		AudioTruncated:   p.audioTruncated,
		Transcript:       transcript,
		Rejected:         p.rejected,
		Error:            failure,
	}
}

// Text returns the submitted speak text (empty for other request types).
// The speak text is the same reply already visible in the chat log, so
// exposing it to in-process callers reveals nothing new; it still never
// enters status snapshots or logs.
func (p *PendingRequest) Text() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.request.Text
}

// Audio returns a copy of the retained audio and its format ("" when none
// is retained). Raw audio never appears in snapshots, traces, or logs.
func (p *PendingRequest) Audio() ([]byte, string) {
	p.mu.Lock()
	if len(p.audio) == 0 || p.canceled || p.state == RequestStateFailed {
		p.mu.Unlock()
		return nil, ""
	}
	audio := make([]byte, len(p.audio))
	copy(audio, p.audio)
	format := p.audioFormat
	p.mu.Unlock()
	if format == "pcm_s16le_24000" {
		return pcmS16LEToWAV(audio, 24000), "wav"
	}
	if format == "wav" {
		return protocol.RepairWAVLengths(audio), format
	}
	return audio, format
}

func pcmS16LEToWAV(pcm []byte, sampleRate uint32) []byte {
	wav := make([]byte, 44+len(pcm))
	copy(wav[0:4], "RIFF")
	// #nosec G115 -- retained request audio is capped at 2 MiB.
	binary.LittleEndian.PutUint32(wav[4:8], uint32(36+len(pcm)))
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], sampleRate)
	binary.LittleEndian.PutUint32(wav[28:32], sampleRate*2)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
	// #nosec G115 -- retained request audio is capped at 2 MiB.
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(pcm)))
	copy(wav[44:], pcm)
	return wav
}

func (p *PendingRequest) dropAudio() {
	p.mu.Lock()
	p.audio = nil
	p.mu.Unlock()
}

func (p *PendingRequest) dropInlineAudio() {
	p.mu.Lock()
	p.request.AudioB64 = ""
	p.mu.Unlock()
}

func (p *PendingRequest) releaseInput() {
	p.mu.Lock()
	p.request.AudioB64 = ""
	p.request.AudioRef = ""
	cleanup := p.cleanup
	p.cleanup = nil
	p.mu.Unlock()
	if cleanup != nil {
		cleanup()
	}
}

// Wait returns when the request ends or the caller stops waiting. A
// disconnected observer does not own the job. Cancellation is explicit.
func (p *PendingRequest) Wait(ctx context.Context) {
	p.mu.Lock()
	if p.terminalLocked() {
		p.mu.Unlock()
		return
	}
	if p.finished == nil {
		p.finished = make(chan struct{})
	}
	done := p.finished
	p.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// Called with p.mu held. Stop can invalidate an already completed request.
func (p *PendingRequest) finishLocked(state string) {
	p.state = state
	if p.completedAt.IsZero() {
		p.completedAt = time.Now()
	}
	if p.finished != nil {
		close(p.finished)
		p.finished = nil
	}
}

func (p *PendingRequest) markCanceled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state != RequestStateQueued && p.state != RequestStateActive {
		return false
	}
	p.canceled = true
	p.finishLocked(RequestStateCanceled)
	p.audio = nil
	if p.writeCancel != nil {
		p.writeCancel()
	}
	return true
}

func (p *PendingRequest) invalidate() {
	p.mu.Lock()
	p.canceled = true
	p.finishLocked(RequestStateCanceled)
	p.transcript = nil
	if p.writeCancel != nil {
		p.writeCancel()
	}
	p.audio = nil
	p.mu.Unlock()
}

func (p *PendingRequest) claimCancelWire() *conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.wire == nil || p.cancelSent {
		return nil
	}
	p.cancelSent = true
	return p.wire
}

func (p *PendingRequest) isCanceled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.canceled
}

func (p *PendingRequest) fail(err *WorkerError) {
	p.mu.Lock()
	if p.terminalLocked() {
		p.mu.Unlock()
		return
	}
	p.finishLocked(RequestStateFailed)
	p.failure = err
	p.mu.Unlock()
}

func (p *PendingRequest) failAndCancel(err *WorkerError) *conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.terminalLocked() {
		return nil
	}
	p.finishLocked(RequestStateFailed)
	p.failure = err
	if p.wire != nil && !p.cancelSent {
		p.cancelSent = true
		return p.wire
	}
	return nil
}

// terminalLocked keeps worker responses monotonic even when cancellation wins
// while a response is being decoded. The caller holds p.mu.
func (p *PendingRequest) terminalLocked() bool {
	return p.canceled || p.state == RequestStateDone || p.state == RequestStateFailed || p.state == RequestStateCanceled
}

// markSent binds cancellation to the exact worker session that received the
// request. It returns that session when cancellation won the send race.
func (p *PendingRequest) markSent(workerConn *conn) *conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.wire = workerConn
	if p.canceled {
		if !p.cancelSent {
			p.cancelSent = true
			return workerConn
		}
		return nil
	}
	p.state = RequestStateActive
	return nil
}

func (p *PendingRequest) clearWire() {
	p.mu.Lock()
	p.wire = nil
	p.mu.Unlock()
}

func (p *PendingRequest) timeOut(err *WorkerError) *conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.terminalLocked() {
		return nil
	}
	p.canceled = true
	p.finishLocked(RequestStateFailed)
	p.failure = err
	if p.wire != nil && !p.cancelSent {
		p.cancelSent = true
		return p.wire
	}
	return nil
}

// Submit queues one speak/transcribe request. The queue is bounded and
// rejects new work when full (catch-up flooding protection; a configurable
// drop-oldest policy arrives with real audio playback).
func (s *Supervisor) Submit(request Request) (*PendingRequest, error) {
	return s.submit(request, nil)
}

func (s *Supervisor) submit(request Request, cleanup func()) (*PendingRequest, error) {
	expected := RequestSpeak
	if s.role == RoleASR {
		expected = RequestTranscribe
	}
	if request.Type != expected {
		if cleanup != nil {
			cleanup()
		}
		return nil, fmt.Errorf("%s worker cannot handle %q requests", s.role, request.Type)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queue == nil || s.state != StateRunning {
		if cleanup != nil {
			cleanup()
		}
		return nil, fmt.Errorf("%s worker is not running", s.role)
	}
	if s.lastHealth.ModelState != ModelStateReady {
		if cleanup != nil {
			cleanup()
		}
		return nil, fmt.Errorf("%s worker model is not ready", s.role)
	}

	s.nextID++
	pending := &PendingRequest{
		ID:        fmt.Sprintf("%s-%d", s.role, s.nextID),
		Role:      s.role,
		Type:      request.Type,
		state:     RequestStateQueued,
		createdAt: time.Now().UTC(),
		request:   request,
		cleanup:   cleanup,
	}
	pending.request.ID = pending.ID

	select {
	case s.queue <- pending:
		s.queued++
		return pending, nil
	default:
		pending.releaseInput()
		return nil, fmt.Errorf("%s worker queue is full", s.role)
	}
}

// Cancel cancels a queued or active request by ID and tells the worker.
func (s *Supervisor) Cancel(pending *PendingRequest) {
	if !pending.markCanceled() {
		return
	}
	s.cancelPending(pending)
}

func (s *Supervisor) cancelPending(pending *PendingRequest) {
	if workerConn := pending.claimCancelWire(); workerConn != nil {
		s.sendCancel(workerConn, pending.ID)
	}
}

func (s *Supervisor) sendCancel(workerConn *conn, targetID string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := workerConn.sendContext(ctx, Request{
		Type:     RequestCancel,
		ID:       s.newRequestID(),
		TargetID: targetID,
	})
	if err != nil {
		workerConn.closeWithError(err)
	}
}

// dispatchLoop serializes work requests to the worker. It exits when the
// queue closes (process exit or stop), failing whatever was still queued.
func (s *Supervisor) dispatchLoop(workerConn *conn, queue chan *PendingRequest) {
	for pending := range queue {
		s.mu.Lock()
		if s.conn == workerConn && s.queued > 0 {
			s.queued--
		}
		if s.conn == workerConn && !pending.isCanceled() {
			s.activeID = pending.ID
		}
		s.mu.Unlock()

		if !pending.isCanceled() {
			s.execute(workerConn, pending)
		} else {
			pending.releaseInput()
		}

		s.mu.Lock()
		if s.conn == workerConn {
			s.activeID = ""
		}
		s.mu.Unlock()
	}
}

// execute runs one request to its terminal frame, applying the job timeout.
// Model errors stay in the request record — they never propagate into chat
// history, TTS playback, or motion (ADR 0003).
func (s *Supervisor) execute(workerConn *conn, pending *PendingRequest) {
	defer pending.releaseInput()
	defer pending.clearWire()
	if pending.isCanceled() {
		return
	}
	responses, release, err := workerConn.register(pending.ID)
	if err != nil {
		pending.fail(&WorkerError{Code: ErrorCodeInternal, Message: err.Error()})
		return
	}
	defer release()
	s.mu.Lock()
	jobTimeout := s.config.JobTimeout
	s.mu.Unlock()
	if jobTimeout <= 0 {
		jobTimeout = defaultJobTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
	defer cancel()

	pending.mu.Lock()
	request := pending.request
	writeCtx, cancelWrite := context.WithCancel(ctx)
	pending.writeCancel = cancelWrite
	if pending.canceled {
		cancelWrite()
	}
	pending.mu.Unlock()
	err = workerConn.sendContext(writeCtx, request)
	pending.mu.Lock()
	pending.writeCancel = nil
	pending.mu.Unlock()
	cancelWrite()
	// send serializes synchronously, so inline test audio no longer needs to be
	// retained in the core once the worker frame has been written.
	pending.dropInlineAudio()
	if err != nil {
		pending.fail(&WorkerError{Code: ErrorCodeInternal, Message: err.Error()})
		return
	}
	if cancelConn := pending.markSent(workerConn); cancelConn != nil {
		s.sendCancel(cancelConn, pending.ID)
	}

	for {
		select {
		case response := <-responses:
			terminal, cancelWorker := s.applyResponse(pending, response)
			if cancelWorker {
				s.sendCancel(workerConn, pending.ID)
			}
			if terminal {
				return
			}
		case <-workerConn.closedChan():
			pending.fail(&WorkerError{Code: ErrorCodeInternal, Message: workerConn.failure().Error()})
			return
		case <-ctx.Done():
			workerConn := pending.timeOut(&WorkerError{
				Code:    ErrorCodeTimeout,
				Message: fmt.Sprintf("%s request timed out after %s", pending.Type, jobTimeout),
			})
			if workerConn != nil {
				s.sendCancel(workerConn, pending.ID)
			}
			return
		}
	}
}

// Manager owns the per-role supervisors and a bounded log of recent
// requests. It is the single voice entry point for the HTTP edge.
type Manager struct {
	mu         sync.Mutex
	workers    map[Role]*Supervisor
	requests   []*PendingRequest
	stagingDir string
	stagingOps sync.WaitGroup
	closed     bool
}

// requestLogLimit bounds the recent-request log used by the status API.
const requestLogLimit = 32

// NewManager creates supervisors for every role, all idle.
func NewManager() *Manager {
	workers := make(map[Role]*Supervisor, len(Roles()))
	for _, role := range Roles() {
		workers[role] = NewSupervisor(role)
	}
	return &Manager{workers: workers}
}

// PrepareTranscriptionStaging creates this manager's process-session directory
// and reaps only sessions old enough that no bounded ASR request can own them.
func (m *Manager) PrepareTranscriptionStaging(dataDir string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prepareTranscriptionStagingLocked(dataDir)
}

func (m *Manager) prepareTranscriptionStagingLocked(dataDir string) error {
	if m.closed {
		return errors.New("voice manager is shut down")
	}
	if m.stagingDir != "" {
		return nil
	}
	parent := filepath.Join(dataDir, "voice", "inputs")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("create voice input staging: %w", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return fmt.Errorf("inspect voice input staging: %w", err)
	}
	staleBefore := time.Now().Add(-5 * time.Minute)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "session-") {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.ModTime().Before(staleBefore) {
			_ = os.RemoveAll(filepath.Join(parent, entry.Name()))
		}
	}
	dir, err := os.MkdirTemp(parent, fmt.Sprintf("session-%d-*", os.Getpid()))
	if err != nil {
		return fmt.Errorf("create voice input session: %w", err)
	}
	// #nosec G302 -- this is a directory; owner execute permission is required
	// to reach the private 0600 capture files inside it.
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("protect voice input session: %w", err)
	}
	m.stagingDir = dir
	return nil
}

// SubmitTranscription stages raw browser audio as a private short-lived file
// and sends only its reference over the worker protocol. This keeps real audio
// below the protocol's NDJSON frame bound and avoids a second base64 copy.
func (m *Manager) SubmitTranscription(audio []byte, format, dataDir string) (*PendingRequest, error) {
	if len(audio) == 0 {
		return nil, errors.New("recorded audio is required")
	}
	if len(audio) > maxTranscriptionBytes {
		return nil, fmt.Errorf("recorded audio exceeds %d MiB", maxTranscriptionBytes>>20)
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format != "wav" && format != "webm" && format != "ogg" {
		return nil, errors.New("recorded audio format must be wav, webm, or ogg")
	}
	m.mu.Lock()
	if err := m.prepareTranscriptionStagingLocked(dataDir); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	stagingDir := m.stagingDir
	m.stagingOps.Add(1)
	m.mu.Unlock()
	defer m.stagingOps.Done()
	// Another process can reap an old empty session; recreate ours before use.
	if err := os.MkdirAll(stagingDir, 0o700); err != nil {
		return nil, fmt.Errorf("create voice input session: %w", err)
	}
	file, err := os.CreateTemp(stagingDir, "capture-*."+format)
	if err != nil {
		return nil, fmt.Errorf("stage voice input: %w", err)
	}
	path := file.Name()
	cleanup := func() { _ = os.Remove(path) }
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		cleanup()
		return nil, fmt.Errorf("protect voice input: %w", err)
	}
	if _, err := file.Write(audio); err != nil {
		_ = file.Close()
		cleanup()
		return nil, fmt.Errorf("stage voice input: %w", err)
	}
	if err := file.Close(); err != nil {
		cleanup()
		return nil, fmt.Errorf("stage voice input: %w", err)
	}
	return m.submitAndTrack(RoleASR, Request{
		Type: RequestTranscribe, AudioRef: path, AudioFormat: format,
	}, cleanup)

}

// Submit queues and tracks non-staged work atomically with respect to Stop
// invalidation.
func (m *Manager) Submit(role Role, request Request) (*PendingRequest, error) {
	return m.submitAndTrack(role, request, nil)
}

// submitAndTrack hands the request to its supervisor and then records it.
// The supervisor call runs outside m.mu on purpose: it takes the supervisor
// lock, which a concurrent worker start holds across a process spawn. Holding
// the manager lock across that would make InvalidateAll — and therefore
// Emergency Stop — wait for a worker process to launch.
func (m *Manager) submitAndTrack(role Role, request Request, cleanup func()) (*PendingRequest, error) {
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		if cleanup != nil {
			cleanup()
		}
		return nil, errors.New("voice manager is shut down")
	}
	// workers is built once in NewManager and never mutated, so it is safe to
	// read without the lock (Worker does the same).
	worker, ok := m.workers[role]
	if !ok || worker == nil {
		if cleanup != nil {
			cleanup()
		}
		return nil, fmt.Errorf("unknown voice worker role %q", role)
	}
	pending, err := worker.submit(request, cleanup)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		// Shutdown ran during submission; do not leave an untracked request
		// queued against a worker that is going away.
		worker.Cancel(pending)
		return nil, errors.New("voice manager is shut down")
	}
	m.trackLocked(pending)
	m.mu.Unlock()
	return pending, nil
}

// Config is the manager-level configuration derived from settings.
type Config struct {
	TTS WorkerConfig
	ASR WorkerConfig
}

// Equal reports whether applying other would leave both worker processes on
// the same launch configuration. Runtime speech controls are carried on each
// request and therefore do not belong here.
func (c Config) Equal(other Config) bool {
	return c.TTS.equal(other.TTS) && c.ASR.equal(other.ASR)
}

// Configure applies settings to both supervisors.
func (m *Manager) Configure(config Config) {
	m.workers[RoleTTS].SetConfig(config.TTS)
	m.workers[RoleASR].SetConfig(config.ASR)
}

// Worker returns the supervisor for a role.
func (m *Manager) Worker(role Role) *Supervisor {
	return m.workers[role]
}

// Status returns both workers' snapshots keyed by role.
func (m *Manager) Status() map[Role]WorkerStatus {
	status := make(map[Role]WorkerStatus, len(m.workers))
	for role, worker := range m.workers {
		status[role] = worker.Status()
	}
	return status
}

// Track adds a request to the recent-request log, evicting the oldest and
// dropping retained audio beyond the newest accepted TTS workload. ASR history
// never evicts speech that may still be waiting for ordered playback.
func (m *Manager) Track(pending *PendingRequest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trackLocked(pending)
}

func (m *Manager) trackLocked(pending *PendingRequest) {
	m.requests = append(m.requests, pending)
	for len(m.requests) > requestLogLimit {
		evict := -1
		for i, request := range m.requests {
			state := request.Snapshot().State
			if state != RequestStateQueued && state != RequestStateActive {
				evict = i
				break
			}
		}
		if evict < 0 {
			break
		}
		m.requests[evict].dropAudio()
		m.requests = append(m.requests[:evict], m.requests[evict+1:]...)
	}
	retainedTTS := 0
	for i := len(m.requests) - 1; i >= 0; i-- {
		request := m.requests[i]
		if request.Role != RoleTTS && request.Type != RequestSpeak {
			continue
		}
		retainedTTS++
		if retainedTTS > audioRetainCount {
			request.dropAudio()
		}
	}
}

// Request finds a tracked request by ID.
func (m *Manager) Request(id string) (*PendingRequest, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, pending := range m.requests {
		if pending.ID == id {
			return pending, true
		}
	}
	return nil, false
}

// InvalidateAll marks every visible request for a role canceled immediately
// and returns work that still needs a worker-side cancel frame. Emergency Stop
// uses this local phase before touching the transport so stale ASR results can
// no longer be consumed even if the worker is slow to accept cancellation.
func (m *Manager) InvalidateAll(role Role) []*PendingRequest {
	m.mu.Lock()
	defer m.mu.Unlock()

	active := make([]*PendingRequest, 0, len(m.requests))
	for _, pending := range m.requests {
		if pending.Role != role {
			continue
		}
		snapshot := pending.Snapshot()
		if snapshot.State == RequestStateQueued || snapshot.State == RequestStateActive {
			active = append(active, pending)
		}
		if snapshot.State != RequestStateFailed && snapshot.State != RequestStateCanceled {
			pending.invalidate()
			pending.dropAudio()
		}
	}
	return active
}

// CancelPending cancels only queued or active work for one role. Unlike the
// Emergency Stop invalidation path, it preserves completed audio and history;
// interactive chat uses it as an optional speech barge-in policy.
func (m *Manager) CancelPending(role Role) []*PendingRequest {
	m.mu.Lock()
	worker := m.workers[role]
	active := make([]*PendingRequest, 0, len(m.requests))
	for _, pending := range m.requests {
		if pending.Role == role && pending.markCanceled() {
			active = append(active, pending)
		}
	}
	m.mu.Unlock()

	if worker != nil {
		for _, pending := range active {
			worker.cancelPending(pending)
		}
	}
	return active
}

// CancelInvalidated sends worker-side cancellation after the caller has
// completed its higher-priority safety work.
func (m *Manager) CancelInvalidated(role Role, requests []*PendingRequest) {
	worker := m.workers[role]
	for _, pending := range requests {
		worker.cancelPending(pending)
	}
}

// Requests lists tracked request snapshots, newest first.
func (m *Manager) Requests() []RequestSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	snapshots := make([]RequestSnapshot, 0, len(m.requests))
	for i := len(m.requests) - 1; i >= 0; i-- {
		snapshots = append(snapshots, m.requests[i].Snapshot())
	}
	return snapshots
}

// Shutdown stops every worker; called at app close.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	stagingDir := m.stagingDir
	m.stagingDir = ""
	m.mu.Unlock()
	for _, worker := range m.workers {
		worker.Shutdown()
	}
	m.stagingOps.Wait()
	if stagingDir != "" {
		_ = os.RemoveAll(stagingDir)
	}
}

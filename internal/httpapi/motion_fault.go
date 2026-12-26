package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/motion"
)

// Motion faults (ADR 0077). When the engine ends a run on its own, the UI must
// be able to say why, even after the next start replaces that engine. The
// latest fault is therefore kept beside the motion state, and the faulted
// run's trace is archived under its own key so a later run cannot overwrite it.
// The on-screen record is persisted too, so a fault that nothing had settled
// when the app closed is explained again after it restarts.

const (
	lastMotionFaultKey    = "diagnostics.last_motion_fault.v1"
	lastMotionFaultSchema = "motion_fault_archive.v1"
	motionFaultViewKey    = "diagnostics.motion_fault_view.v1"
	motionFaultViewSchema = "motion_fault_view.v1"
	// The record holds a short kind, a timestamp and two scalars.
	motionFaultViewMaximumBytes = 1024
)

// motionFaultView is the UI record of the latest run the engine ended itself.
// Kind is a stable identifier; it never carries device or transport text.
type motionFaultView struct {
	ID        uint64 `json:"id"`
	Kind      string `json:"kind"`
	At        string `json:"at"`
	RunMillis int64  `json:"run_ms"`
	// Active stays true until a later run is observed or a Stop supersedes it.
	Active bool `json:"active"`
}

type motionFaultState struct {
	mu     sync.Mutex
	latest *motionFaultView
	nextID uint64
	// revision orders the persisted copies of latest; the writer keeps the
	// newest and never blocks the caller on storage.
	revision uint64
	persist  *traceArchiveWriter
	// stopped is the engine's own fault as an Emergency Stop left it. A
	// recovery that ended the same run can archive that fault only after the
	// Stop settled the latest one, and then records it already settled.
	stopped *motion.Fault
}

// persistedMotionFault is the stored copy of the on-screen record.
type persistedMotionFault struct {
	SchemaVersion string          `json:"schema_version"`
	Fault         motionFaultView `json:"fault"`
}

// motionFaultArchive pairs the fault with its run's bounded, sanitized trace.
type motionFaultArchive struct {
	SchemaVersion string             `json:"schema_version"`
	Fault         motion.Fault       `json:"fault"`
	Run           motionTraceArchive `json:"run"`
}

// persistMotionFault is the engine's ArchiveFault callback. The engine calls it
// after releasing its locks, possibly from its own dispatch goroutine.
func (s *Server) persistMotionFault(fault motion.Fault, firstSequence uint64) {
	if firstSequence > 0 && s.store != nil && s.traces != nil && s.faultArchive != nil {
		run, _, ok, err := boundedMotionTraceArchive(s.currentTraceExport(), firstSequence, s.controller.epoch)
		if err != nil {
			s.logger.Warn("motion fault trace could not be bounded", "error", err)
		} else if ok {
			document, marshalErr := json.Marshal(motionFaultArchive{SchemaVersion: lastMotionFaultSchema, Fault: fault, Run: run})
			if marshalErr != nil {
				s.logger.Warn("motion fault trace could not be encoded", "error", marshalErr)
			} else {
				s.faultArchive.record(run.LastSequence, document)
			}
		}
	}
	s.faults.mu.Lock()
	s.faults.nextID++
	settledByStop := s.faults.stopped != nil && *s.faults.stopped == fault
	s.faults.latest = &motionFaultView{ID: s.faults.nextID, Kind: fault.Kind, At: fault.At, RunMillis: fault.RunMillis, Active: !settledByStop}
	s.recordMotionFaultLocked()
	s.faults.mu.Unlock()
	s.observations.notifyMotionChange()
}

// Why MagicHandy ended a run nobody controlled any more (ADR 0080).
const (
	// motionFaultControlLost: the page in control closed, went to sleep or
	// lost its connection.
	motionFaultControlLost = "control_lost"
	// motionFaultControlEnded: its sign-in or control permission ended.
	motionFaultControlEnded = "control_ended"
)

// controlLossExplanation notes what a lost controller's Stop is about to end.
// The returned function records it once that Stop has finished. The person who
// lost control did not ask for the Stop and is not looking at the page, so on
// return the app must say why motion ended instead of leaving a device in the
// list to take the blame. A fault that had already ended the run stays the
// explanation: this Stop did not supersede it.
func (s *Server) controlLossExplanation(reason string) func() {
	kind := motionFaultControlEnded
	if reason == "controller_heartbeat_expired" {
		kind = motionFaultControlLost
	}
	if engine := s.currentMotionEngine(); engine != nil {
		if state := engine.Snapshot(); state.Running || state.Starting || state.Completing || state.Paused {
			view := motionFaultView{Kind: kind, At: time.Now().UTC().Format(time.RFC3339Nano), RunMillis: state.RunningMillis}
			return func() { s.showMotionFault(view) }
		}
	}
	if previous := s.motionFaultValue(); previous != nil && previous.Active {
		return func() { s.showMotionFault(*previous) }
	}
	return func() {}
}

// showMotionFault makes view the current explanation, unless a run or another
// fault has followed since.
func (s *Server) showMotionFault(view motionFaultView) {
	if engine := s.currentMotionEngine(); engine != nil && engine.Snapshot().Running {
		return
	}
	s.faults.mu.Lock()
	if latest := s.faults.latest; view.ID == 0 || latest == nil || latest.ID == view.ID {
		if view.ID == 0 {
			s.faults.nextID++
			view.ID = s.faults.nextID
		}
		view.Active = true
		s.faults.latest = &view
		s.recordMotionFaultLocked()
	}
	s.faults.mu.Unlock()
	s.observations.notifyMotionChange()
}

// settleMotionFault marks the latest fault superseded by a later run or Stop.
// The motion stream calls it on every live observation, so only the change
// from active to settled is persisted.
func (s *Server) settleMotionFault() {
	s.faults.mu.Lock()
	defer s.faults.mu.Unlock()
	s.settleMotionFaultLocked()
}

// settleMotionFaultAfterStop settles the latest fault once an Emergency Stop
// has drained the engine. stopped is the engine's fault in the state that Stop
// returned. A recovery reached from a request can still be archiving that
// fault, so persistMotionFault records it settled when it arrives.
func (s *Server) settleMotionFaultAfterStop(stopped *motion.Fault) {
	s.faults.mu.Lock()
	defer s.faults.mu.Unlock()
	if stopped != nil {
		fault := *stopped
		s.faults.stopped = &fault
	}
	s.settleMotionFaultLocked()
}

func (s *Server) settleMotionFaultLocked() {
	if s.faults.latest != nil && s.faults.latest.Active {
		s.faults.latest.Active = false
		s.recordMotionFaultLocked()
	}
}

// recordMotionFaultLocked hands the current record to the background writer.
// It only queues the document, so Stop and the motion stream may call it.
func (s *Server) recordMotionFaultLocked() {
	if s.faults.persist == nil || s.faults.latest == nil {
		return
	}
	document, err := json.Marshal(persistedMotionFault{SchemaVersion: motionFaultViewSchema, Fault: *s.faults.latest})
	if err != nil {
		s.logger.Warn("motion fault record could not be encoded", "error", err)
		return
	}
	s.faults.revision++
	s.faults.persist.record(s.faults.revision, document)
}

// openMotionFaults restores a fault that was still active when the app last
// closed, then starts persisting the record. A fault that a later run or Stop
// had settled is not restored: no surface shows a settled fault once no run
// is live, and restoring it would only repeat an old notification.
func (s *Server) openMotionFaults() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if fault, ok := s.loadMotionFaultView(ctx); ok && fault.Active {
		s.faults.mu.Lock()
		s.faults.nextID++
		fault.ID = s.faults.nextID
		s.faults.latest = &fault
		s.faults.mu.Unlock()
	}
	s.faults.persist = newTraceArchiveWriter(s.writeMotionFaultView)
}

func (s *Server) closeMotionFaults() {
	if s.faults.persist != nil {
		s.faults.persist.close()
	}
}

func (s *Server) writeMotionFaultView(ctx context.Context, document []byte) {
	s.writeDiagnosticDocument(ctx, motionFaultViewKey, document)
}

// loadMotionFaultView reads the persisted record. A missing or unreadable
// record restores nothing; motion is stopped at startup either way.
func (s *Server) loadMotionFaultView(ctx context.Context) (motionFaultView, bool) {
	var document string
	err := s.store.Datastore().SQL().QueryRowContext(ctx, `SELECT value FROM app_kv WHERE key = ?`, motionFaultViewKey).Scan(&document)
	if errors.Is(err, sql.ErrNoRows) {
		return motionFaultView{}, false
	}
	if err != nil {
		s.logger.Warn("motion fault record could not be read", "error", err)
		return motionFaultView{}, false
	}
	var persisted persistedMotionFault
	if len(document) > motionFaultViewMaximumBytes || json.Unmarshal([]byte(document), &persisted) != nil ||
		persisted.SchemaVersion != motionFaultViewSchema || persisted.Fault.Kind == "" {
		s.logger.Warn("motion fault record is invalid and was ignored")
		return motionFaultView{}, false
	}
	return persisted.Fault, true
}

func (s *Server) motionFaultValue() *motionFaultView {
	s.faults.mu.Lock()
	defer s.faults.mu.Unlock()
	if s.faults.latest == nil {
		return nil
	}
	fault := *s.faults.latest
	return &fault
}

func (s *Server) writeLastMotionFault(ctx context.Context, document []byte) {
	s.writeDiagnosticDocument(ctx, lastMotionFaultKey, document)
}

// writeDiagnosticDocument upserts one diagnostic app_kv document. Motion has
// already stopped by the time it runs, so persistence failures are only logged.
func (s *Server) writeDiagnosticDocument(ctx context.Context, key string, document []byte) {
	err := s.store.Datastore().WithTx(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `
			INSERT INTO app_kv(key, value, updated_at) VALUES(?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at
		`, key, string(document), time.Now().UTC().Format(time.RFC3339Nano))
		return execErr
	})
	if err != nil {
		s.logger.Warn("diagnostic document could not be persisted", "key", key, "error", err)
	}
}

func (s *Server) loadLastMotionFault(ctx context.Context) (motionFaultArchive, bool, error) {
	var document string
	if s.faultArchive != nil {
		document = string(s.faultArchive.snapshot())
	}
	if document == "" {
		err := s.store.Datastore().SQL().QueryRowContext(ctx, `SELECT value FROM app_kv WHERE key = ?`, lastMotionFaultKey).Scan(&document)
		if errors.Is(err, sql.ErrNoRows) {
			return motionFaultArchive{}, false, nil
		}
		if err != nil {
			return motionFaultArchive{}, false, err
		}
	}
	// The run envelope is bounded to lastMotionTraceMaximumBytes; the fault
	// wrapper adds only a few short fields.
	if len(document) > lastMotionTraceMaximumBytes+4096 {
		return motionFaultArchive{}, false, errors.New("persisted motion fault exceeds its size limit")
	}
	var archive motionFaultArchive
	if err := json.Unmarshal([]byte(document), &archive); err != nil {
		return motionFaultArchive{}, false, errors.New("persisted motion fault is invalid")
	}
	if archive.SchemaVersion != lastMotionFaultSchema || len(archive.Run.Trace.Rows) == 0 {
		return motionFaultArchive{}, false, errors.New("persisted motion fault has an unsupported schema")
	}
	return archive, true, nil
}

func (s *Server) handleLastMotionFault(w http.ResponseWriter, r *http.Request) {
	archive, ok, err := s.loadLastMotionFault(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, errors.New("last motion fault trace is unavailable"))
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("no motion fault has been retained yet"))
		return
	}
	writeJSON(w, http.StatusOK, archive)
}

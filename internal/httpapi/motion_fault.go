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

const (
	lastMotionFaultKey    = "diagnostics.last_motion_fault.v1"
	lastMotionFaultSchema = "motion_fault_archive.v1"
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
	s.faults.latest = &motionFaultView{ID: s.faults.nextID, Kind: fault.Kind, At: fault.At, RunMillis: fault.RunMillis, Active: true}
	s.faults.mu.Unlock()
	s.observations.notifyMotionChange()
}

// settleMotionFault marks the latest fault superseded by a later run or Stop.
func (s *Server) settleMotionFault() {
	s.faults.mu.Lock()
	defer s.faults.mu.Unlock()
	if s.faults.latest != nil {
		s.faults.latest.Active = false
	}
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

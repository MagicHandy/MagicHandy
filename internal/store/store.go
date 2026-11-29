// Package store owns MagicHandy's embedded SQLite datastore, schema migrations,
// transaction helpers, and legacy JSON import bookkeeping.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// DatabaseFileName is the single app datastore under the resolved data dir.
	DatabaseFileName = "magichandy.db"

	// CurrentSchemaVersion is mirrored into PRAGMA user_version.
	CurrentSchemaVersion = 34

	// LegacyStatusAbsent records that a legacy JSON file was not present.
	LegacyStatusAbsent = "absent"
	// LegacyStatusImported records that a legacy JSON file imported successfully.
	LegacyStatusImported = "imported"
	// LegacyStatusRecovered records that a legacy JSON file was unreadable or corrupt.
	LegacyStatusRecovered = "recovered"
	// LegacyStatusSkipped records that import was intentionally skipped.
	LegacyStatusSkipped = "skipped"
)

// ErrNewerSchema reports a DB created by a newer MagicHandy binary.
var ErrNewerSchema = errors.New("sqlite schema is newer than this binary")

// ErrInvalidSchema reports a logically invalid schema that must not be
// replaced automatically because its rows may still be recoverable.
var ErrInvalidSchema = errors.New("sqlite schema is invalid")

const (
	maxOpenConnections = 4
	maxIdleConnections = 1
)

// DB wraps the process-owned SQLite connection and schema helpers.
type DB struct {
	sql      *sql.DB
	revision atomic.Uint64

	writer   chan struct{}
	recovery RecoveryStatus

	dataDir string
	path    string
}

// LegacyImportStatus records one legacy JSON import attempt.
type LegacyImportStatus struct {
	Domain       string
	SourcePath   string
	ArchivedPath string
	Status       string
	Message      string
	ImportedAt   string
}

// Open opens the MagicHandy SQLite datastore and applies migrations.
func Open(dataDir string) (*DB, error) {
	absDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve data directory: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	if err := secureDataDirectory(absDir); err != nil {
		return nil, err
	}

	path := filepath.Join(absDir, DatabaseFileName)
	return openDatastore(absDir, path)
}

func sqliteDSN(path string) string {
	values := url.Values{}
	values.Add("_pragma", "busy_timeout(5000)")
	values.Add("_pragma", "foreign_keys(ON)")
	values.Add("_pragma", "synchronous(NORMAL)")
	values.Add("_pragma", "cache_size(-2000)")
	return path + "?" + values.Encode()
}

// Revision changes after each successful process-owned write transaction.
func (db *DB) Revision() uint64 { return db.revision.Load() }

// SQL exposes the underlying handle for package-owned reads. Production writes
// must use WithTx so every logical domain shares the serialized writer.
func (db *DB) SQL() *sql.DB {
	return db.sql
}

// DataDir returns the resolved app data directory.
func (db *DB) DataDir() string {
	return db.dataDir
}

// Path returns the SQLite database file path.
func (db *DB) Path() string {
	return db.path
}

// Close releases the database handle.
func (db *DB) Close() error {
	return db.sql.Close()
}

// Recovery reports whether Open quarantined a physically corrupt datastore
// and created a new one for this process.
func (db *DB) Recovery() RecoveryStatus {
	return db.recovery
}

// WithTx runs fn in one serialized SQL transaction. Waiting for the writer is
// cancellable, and a canceled waiter never invokes fn. Callers choose the
// lifetime: request contexts for cancelable work, process/durable contexts for
// accepted commits that must survive an HTTP disconnect.
func (db *DB) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	if fn == nil {
		return errors.New("SQLite transaction callback is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case db.writer <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-db.writer }()
	// Cancellation and an available writer can become ready together.
	if err := ctx.Err(); err != nil {
		return err
	}

	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	db.revision.Add(1)
	return nil
}

// LegacyImportStatus returns the recorded import state for a legacy JSON file.
func (db *DB) LegacyImportStatus(ctx context.Context, domain string) (LegacyImportStatus, bool, error) {
	var status LegacyImportStatus
	err := db.sql.QueryRowContext(ctx, `
		SELECT domain, source_path, archived_path, status, message, imported_at
		FROM legacy_imports
		WHERE domain = ?
	`, domain).Scan(
		&status.Domain,
		&status.SourcePath,
		&status.ArchivedPath,
		&status.Status,
		&status.Message,
		&status.ImportedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return LegacyImportStatus{}, false, nil
	}
	if err != nil {
		return LegacyImportStatus{}, false, err
	}
	return status, true, nil
}

// RecordLegacyImport records a one-time import status.
func (db *DB) RecordLegacyImport(ctx context.Context, status LegacyImportStatus) error {
	return db.WithTx(ctx, func(tx *sql.Tx) error {
		return RecordLegacyImportTx(ctx, tx, status)
	})
}

// RecordLegacyImportTx records a one-time import status inside an existing tx.
func RecordLegacyImportTx(ctx context.Context, tx *sql.Tx, status LegacyImportStatus) error {
	if status.ImportedAt == "" {
		status.ImportedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO legacy_imports(domain, source_path, archived_path, status, message, imported_at)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(domain) DO UPDATE SET
			source_path = excluded.source_path,
			archived_path = excluded.archived_path,
			status = excluded.status,
			message = excluded.message,
			imported_at = excluded.imported_at
	`, status.Domain, status.SourcePath, status.ArchivedPath, status.Status, status.Message, status.ImportedAt)
	return err
}

// ArchiveLegacyJSON renames a successfully imported JSON file without deleting
// its contents. If the archive name already exists, the original is left alone.
func ArchiveLegacyJSON(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}

	archivePath := path + ".migrated"
	if _, err := os.Stat(archivePath); err == nil {
		return "", nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(path, archivePath); err != nil {
		return "", err
	}
	return archivePath, nil
}

func (db *DB) configure(ctx context.Context) error {
	pragmas := []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA foreign_keys = ON",
		"PRAGMA synchronous = NORMAL",
		"PRAGMA cache_size = -2000",
	}
	for _, pragma := range pragmas {
		if _, err := db.sql.ExecContext(ctx, pragma); err != nil {
			return fmt.Errorf("configure SQLite %q: %w", pragma, err)
		}
	}
	var journalMode string
	if err := db.sql.QueryRowContext(ctx, "PRAGMA journal_mode = WAL").Scan(&journalMode); err != nil {
		return fmt.Errorf("configure SQLite WAL: %w", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		return fmt.Errorf("configure SQLite WAL: journal mode is %q", journalMode)
	}
	return nil
}

// migrations are forward-only steps; index i migrates user_version i to i+1.
// Never edit a shipped step — append a new one.
var migrations = [][]string{
	// v0 -> v1: the Phase 11B foundation tables.
	{
		`CREATE TABLE IF NOT EXISTS settings (
			id TEXT PRIMARY KEY CHECK (id = 'current'),
			document TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS app_kv (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS memories (
			id TEXT PRIMARY KEY,
			text TEXT NOT NULL,
			enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS prompt_sets (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			system TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS legacy_imports (
			domain TEXT PRIMARY KEY,
			source_path TEXT NOT NULL,
			archived_path TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			message TEXT NOT NULL DEFAULT '',
			imported_at TEXT NOT NULL
		)`,
	},
	// v1 -> v2: the shared chat message log with per-client cursors
	// (ADR 0003 delivery ordering; ADR 0008 planned these tables).
	{
		`CREATE TABLE IF NOT EXISTS messages (
			seq INTEGER PRIMARY KEY AUTOINCREMENT,
			role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
			content TEXT NOT NULL,
			client_id TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS client_cursors (
			client_id TEXT PRIMARY KEY,
			last_seq INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		)`,
	},
	// v2 -> v3: Phase 14 motion content, programs, and reversible feedback.
	{
		`CREATE TABLE IF NOT EXISTS patterns (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			origin TEXT NOT NULL CHECK (origin IN ('builtin', 'user', 'generated')),
			kind TEXT NOT NULL CHECK (kind IN ('routine', 'burst')),
			enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
			weight REAL NOT NULL CHECK (weight >= 0.1 AND weight <= 3.0),
			cycle_ms INTEGER NOT NULL CHECK (cycle_ms > 0),
			points_json TEXT NOT NULL,
			tags_json TEXT NOT NULL DEFAULT '[]',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS patterns_enabled_weight
			ON patterns(enabled, weight DESC, name)`,
		`CREATE TABLE IF NOT EXISTS programs (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			origin TEXT NOT NULL CHECK (origin IN ('user', 'imported')),
			duration_ms INTEGER NOT NULL CHECK (duration_ms > 0),
			points_json TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS pattern_feedback (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			pattern_id TEXT NOT NULL REFERENCES patterns(id) ON DELETE CASCADE,
			rating INTEGER NOT NULL CHECK (rating IN (-1, 1)),
			weight_before REAL NOT NULL,
			weight_after REAL NOT NULL,
			enabled_before INTEGER NOT NULL CHECK (enabled_before IN (0, 1)),
			enabled_after INTEGER NOT NULL CHECK (enabled_after IN (0, 1)),
			reverted INTEGER NOT NULL DEFAULT 0 CHECK (reverted IN (0, 1)),
			created_at TEXT NOT NULL,
			reverted_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS pattern_feedback_pattern_created
			ON pattern_feedback(pattern_id, id DESC)`,
	},
	// v3 -> v7 are reserved for the divergent Rockfire schema lineage. Those
	// builds reached user_version 7 before returning to the main architecture.
	// Keeping the version numbers prevents a Rockfire database from being
	// rejected as newer while the v8 reconciliation below repairs its core
	// tables without deleting the still-unimported LSO content.
	{`SELECT 1`},
	{`SELECT 1`},
	{`SELECT 1`},
	{`SELECT 1`},
	// v7 -> v8: reconcile both the main and Rockfire lineages. Every statement
	// is idempotent because a database may have reached version 7 through either
	// branch with a different subset of tables.
	{
		`CREATE TABLE IF NOT EXISTS settings (
			id TEXT PRIMARY KEY CHECK (id = 'current'),
			document TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS app_kv (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS memories (
			id TEXT PRIMARY KEY,
			text TEXT NOT NULL,
			enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS prompt_sets (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			system TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS legacy_imports (
			domain TEXT PRIMARY KEY,
			source_path TEXT NOT NULL,
			archived_path TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			message TEXT NOT NULL DEFAULT '',
			imported_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			seq INTEGER PRIMARY KEY AUTOINCREMENT,
			role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
			content TEXT NOT NULL,
			client_id TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS client_cursors (
			client_id TEXT PRIMARY KEY,
			last_seq INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS patterns (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			origin TEXT NOT NULL CHECK (origin IN ('builtin', 'user', 'generated')),
			kind TEXT NOT NULL CHECK (kind IN ('routine', 'burst')),
			enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
			weight REAL NOT NULL CHECK (weight >= 0.1 AND weight <= 3.0),
			cycle_ms INTEGER NOT NULL CHECK (cycle_ms > 0),
			points_json TEXT NOT NULL,
			tags_json TEXT NOT NULL DEFAULT '[]',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS patterns_enabled_weight
			ON patterns(enabled, weight DESC, name)`,
		`CREATE TABLE IF NOT EXISTS programs (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			origin TEXT NOT NULL CHECK (origin IN ('user', 'imported')),
			duration_ms INTEGER NOT NULL CHECK (duration_ms > 0),
			points_json TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS pattern_feedback (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			pattern_id TEXT NOT NULL REFERENCES patterns(id) ON DELETE CASCADE,
			rating INTEGER NOT NULL CHECK (rating IN (-1, 1)),
			weight_before REAL NOT NULL,
			weight_after REAL NOT NULL,
			enabled_before INTEGER NOT NULL CHECK (enabled_before IN (0, 1)),
			enabled_after INTEGER NOT NULL CHECK (enabled_after IN (0, 1)),
			reverted INTEGER NOT NULL DEFAULT 0 CHECK (reverted IN (0, 1)),
			created_at TEXT NOT NULL,
			reverted_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS pattern_feedback_pattern_created
			ON pattern_feedback(pattern_id, id DESC)`,
	},
	// v8 -> v9: managed local LLM model inventory. Model files remain in the
	// app data model store; SQLite owns searchable metadata and import lineage.
	{
		`CREATE TABLE IF NOT EXISTS llm_models (
			id TEXT PRIMARY KEY,
			display_name TEXT NOT NULL,
			provider TEXT NOT NULL CHECK (provider = 'llama_cpp'),
			source TEXT NOT NULL CHECK (source IN ('gguf', 'ollama')),
			source_name TEXT NOT NULL DEFAULT '',
			format TEXT NOT NULL DEFAULT 'gguf',
			family TEXT NOT NULL DEFAULT '',
			parameter_size TEXT NOT NULL DEFAULT '',
			quantization TEXT NOT NULL DEFAULT '',
			size_bytes INTEGER NOT NULL CHECK (size_bytes >= 0),
			sha256 TEXT NOT NULL,
			model_path TEXT NOT NULL,
			license TEXT NOT NULL DEFAULT '',
			imported_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS llm_models_sha256 ON llm_models(sha256)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS llm_models_path ON llm_models(model_path)`,
	},
	// v9 -> v10: preserve malformed or oversized settings documents before
	// the app activates defaults. These rows can contain credentials and stay
	// inside the same private datastore rather than a diagnostics export.
	{
		`CREATE TABLE IF NOT EXISTS settings_recoveries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			document TEXT NOT NULL,
			reason TEXT NOT NULL,
			recovered_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS settings_recoveries_recovered_at
			ON settings_recoveries(recovered_at DESC, id DESC)`,
	},
	// v10 -> v11: explicit-scan video catalog. Media files stay outside the
	// datastore; rows contain only bounded discovery metadata and jailed paths.
	{
		`CREATE TABLE IF NOT EXISTS media_videos (
			id TEXT PRIMARY KEY,
			location_path TEXT NOT NULL,
			relative_path TEXT NOT NULL,
			display_name TEXT NOT NULL,
			size_bytes INTEGER NOT NULL CHECK (size_bytes >= 0),
			modified_at TEXT NOT NULL,
			duration_ms INTEGER CHECK (duration_ms IS NULL OR duration_ms >= 0),
			funscript_relative_path TEXT,
			missing INTEGER NOT NULL DEFAULT 0 CHECK (missing IN (0, 1)),
			scanned_at TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS media_videos_location_relative
			ON media_videos(location_path, relative_path)`,
		`CREATE INDEX IF NOT EXISTS media_videos_missing_name
			ON media_videos(missing, display_name, id)`,
	},
	// v11 -> v12: durable chat sessions. Existing global history is retained
	// as one saved conversation; per-session cursors prevent one tab from
	// consuming another conversation's tail. Run diagnostics are bounded JSON
	// attached to the visible assistant row, never a prompt or credential dump.
	{`SELECT 1`},
	// v12 -> v13: generated assistant rows stay hidden until their Stop barrier
	// commits. Existing rows are committed by definition.
	{`SELECT 1`},
	// v13 -> v14: per-video paired-script calibration. The offset a script needs
	// is a property of that pairing, not of the app: display latency and device
	// lag are the same for every video, but an author's sense of the beat is
	// not. Bounded metadata on a row that already holds bounded metadata.
	// SQLite has no conditional ADD COLUMN, and every other step here is safe to
	// re-run, so the column is added by a guarded Go step instead.
	{`SELECT 1`},
	// v14 -> v15: media tooling state. Three facts the catalog could not hold
	// before: whether a cover has been generated, whether the browser can
	// actually play the file, and whether a converted copy supersedes this row.
	// All three are guarded Go steps for the same reason as v14.
	{`SELECT 1`},
	// v15 -> v16: canonical personas. This runs in a guarded Go hook because
	// the preserved Rockfire/LSO schema already has an incompatible table named
	// personas. CREATE TABLE IF NOT EXISTS would silently retain that shape and
	// the following index would fail on its missing last_used_at column.
	{`SELECT 1`},
	// v16 -> v17: bounded, per-persona lore entries. The guarded hook owns the
	// table as well as the mode column so it can first repair any manually
	// versioned database that still carries the Rockfire table name.
	{`SELECT 1`},
	// v17 -> v18: authenticated users and opaque server-side browser sessions.
	// Password hashes and session-token digests are credentials and therefore
	// remain in the private datastore; neither belongs in settings, diagnostics,
	// logs, or browser-readable state.
	{
		`CREATE TABLE IF NOT EXISTS user_accounts (
			id TEXT PRIMARY KEY,
			username TEXT NOT NULL,
			username_key TEXT NOT NULL,
			role TEXT NOT NULL CHECK (role IN ('admin', 'operator')),
			password_hash TEXT NOT NULL,
			disabled INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
			last_login_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS user_accounts_username_key
			ON user_accounts(username_key)`,
		`CREATE TABLE IF NOT EXISTS user_sessions (
			token_hash TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES user_accounts(id) ON DELETE CASCADE,
			created_at TEXT NOT NULL,
			last_seen_at TEXT NOT NULL,
			expires_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS user_sessions_user_expiry
			ON user_sessions(user_id, expires_at)`,
	},
	// v18 -> v19: account profile images and per-session control identity.
	// Active account links are directional authorization records for a future
	// pairing flow; this migration does not grant or infer any links.
	{`SELECT 1`},
	// v19 -> v20: explicit, expiring permission to control shared hardware.
	// Existing operators become observers until an administrator grants control.
	{
		`CREATE TABLE IF NOT EXISTS user_control_grants (
			user_id TEXT PRIMARY KEY REFERENCES user_accounts(id) ON DELETE CASCADE,
			grant_id TEXT NOT NULL,
			issued_by TEXT NOT NULL REFERENCES user_accounts(id) ON DELETE CASCADE,
			created_at TEXT NOT NULL,
			expires_at TEXT NOT NULL
		)`,
	},
	// v20 -> v21: committed conversation revisions and bounded read cursors.
	{`SELECT 1`},
	// v21 -> v22: public management IDs and non-sensitive session descriptions.
	{`SELECT 1`},
	// v22 -> v23: bounded access/control audit records, never credentials/content.
	{`SELECT 1`},
	// v23 -> v24: user-owned offline recovery codes; only digests are stored.
	accountRecoverySchema,
	// v24 -> v25: centralized account/browser explanatory-notice preferences.
	noticePreferencesSchema,
	// v25 -> v26: an explicitly issued permanent control permission has no expiry.
	permanentControlSchema,
	// v26 -> v27: user titles, ratings, notes and tags for catalog videos. The
	// guarded hook adds the columns and the cascading tag table.
	{`SELECT 1`},
	// v27 -> v28: Unicode keys make tag lookup match tag normalization.
	{`SELECT 1`},
	// v28 -> v29: scoped account access and interface-bound sessions.
	{`SELECT 1`},
	// v29 -> v30: an optional per-persona reply length; empty follows Settings.
	{`SELECT 1`},
	// v30 -> v31: bounded failed requests, separate from model conversation.
	chatFailuresSchema,
	// v31 -> v32: two bounded mechanical Edge observations per conversation.
	chatEdgeSchema,
	// v32 -> v33: a still pause preserves observations used by the next moving hold.
	chatEdgeRetentionByKind,
	// v33 -> v34: the last four applied button adjustments per chat and output.
	edgePaceFeedbackSchema,
}

func migrateAccountProfiles(ctx context.Context, tx *sql.Tx) error {
	profileColumn, err := columnExists(ctx, tx, "user_accounts", "profile_updated_at")
	if err != nil {
		return err
	}
	if !profileColumn {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE user_accounts
			ADD COLUMN profile_updated_at TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add account profile timestamp: %w", err)
		}
	}
	controlColumn, err := columnExists(ctx, tx, "user_sessions", "control_account_id")
	if err != nil {
		return err
	}
	if !controlColumn {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE user_sessions
			ADD COLUMN control_account_id TEXT REFERENCES user_accounts(id) ON DELETE SET NULL`); err != nil {
			return fmt.Errorf("add session control account: %w", err)
		}
	}
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS user_account_links (
			owner_user_id TEXT NOT NULL REFERENCES user_accounts(id) ON DELETE CASCADE,
			linked_user_id TEXT NOT NULL REFERENCES user_accounts(id) ON DELETE CASCADE,
			label TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL CHECK (status IN ('pending', 'active', 'revoked')),
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(owner_user_id, linked_user_id),
			CHECK(owner_user_id <> linked_user_id)
		)`,
		`CREATE INDEX IF NOT EXISTS user_account_links_owner_status
			ON user_account_links(owner_user_id, status, linked_user_id)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("create account control identity schema: %w", err)
		}
	}
	return nil
}

func (db *DB) migrate(ctx context.Context) error {
	if len(migrations) != CurrentSchemaVersion {
		return fmt.Errorf("%w: binary defines %d migrations for schema v%d", ErrInvalidSchema, len(migrations), CurrentSchemaVersion)
	}
	version, err := db.schemaVersion(ctx)
	if err != nil {
		return err
	}
	if version < 0 {
		return fmt.Errorf("%w: database version %d is negative", ErrInvalidSchema, version)
	}
	if version > CurrentSchemaVersion {
		return fmt.Errorf("%w: database version %d, binary version %d", ErrNewerSchema, version, CurrentSchemaVersion)
	}
	if version >= 8 {
		if err := db.WithTx(ctx, func(tx *sql.Tx) error {
			return reconcileRockfireSchema(ctx, tx)
		}); err != nil {
			return fmt.Errorf("%w: reconcile schema v%d: %w", ErrInvalidSchema, version, err)
		}
	}
	if version == CurrentSchemaVersion {
		return nil
	}

	for next := version; next < CurrentSchemaVersion; next++ {
		step := migrations[next]
		err := db.WithTx(ctx, func(tx *sql.Tx) error {
			for _, statement := range step {
				if _, err := tx.ExecContext(ctx, statement); err != nil {
					return fmt.Errorf("apply SQLite migration to v%d: %w", next+1, err)
				}
			}
			if err := runMigrationHook(ctx, tx, next+1); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", next+1)); err != nil {
				return fmt.Errorf("record SQLite schema version %d: %w", next+1, err)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// migrateChatSessions is deliberately introspective. Migration tests and the
// Rockfire reconciliation can present a database whose user_version was
// rewound while some newer tables remain; treating that as an ordinary v11
// file must not duplicate or destroy those rows.
func migrateChatSessions(ctx context.Context, tx *sql.Tx) error {
	activeID, err := ensureChatWorkspace(ctx, tx)
	if err != nil {
		return err
	}
	return migrateChatSessionRows(ctx, tx, activeID)
}

func migrateCommittedMessages(ctx context.Context, tx *sql.Tx) error {
	hasCommitted, err := columnExists(ctx, tx, "messages", "committed")
	if err != nil || hasCommitted {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		ALTER TABLE messages
		ADD COLUMN committed INTEGER NOT NULL DEFAULT 1 CHECK (committed IN (0, 1))
	`)
	return err
}

func ensureChatWorkspace(ctx context.Context, tx *sql.Tx) (string, error) {
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS chat_sessions (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			saved INTEGER NOT NULL DEFAULT 0 CHECK (saved IN (0, 1)),
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS chat_workspace (
			id TEXT PRIMARY KEY CHECK (id = 'current'),
			active_session_id TEXT NOT NULL REFERENCES chat_sessions(id) ON DELETE RESTRICT,
			updated_at TEXT NOT NULL
		)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return "", err
		}
	}

	var activeID string
	err := tx.QueryRowContext(ctx, `
		SELECT s.id
		FROM chat_workspace w JOIN chat_sessions s ON s.id = w.active_session_id
		WHERE w.id = 'current'
	`).Scan(&activeID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if activeID == "" {
		err = tx.QueryRowContext(ctx, `SELECT id FROM chat_sessions ORDER BY updated_at DESC, id DESC LIMIT 1`).Scan(&activeID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	if activeID == "" {
		activeID = "legacy"
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chat_sessions(id, title, saved, created_at, updated_at)
			SELECT ?,
				CASE WHEN EXISTS(SELECT 1 FROM messages) THEN 'Previous conversation' ELSE 'New chat' END,
				CASE WHEN EXISTS(SELECT 1 FROM messages) THEN 1 ELSE 0 END,
				COALESCE((SELECT MIN(created_at) FROM messages), ?),
				COALESCE((SELECT MAX(created_at) FROM messages), ?)
		`, activeID, time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO chat_workspace(id, active_session_id, updated_at)
		VALUES('current', ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			active_session_id = excluded.active_session_id,
			updated_at = excluded.updated_at
	`, activeID, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return "", err
	}
	return activeID, nil
}

func migrateChatSessionRows(ctx context.Context, tx *sql.Tx, activeID string) error {
	hasSessionID, err := columnExists(ctx, tx, "messages", "session_id")
	if err != nil {
		return err
	}
	if !hasSessionID {
		for _, statement := range []string{
			`ALTER TABLE messages RENAME TO messages_v11`,
			`CREATE TABLE messages (
				seq INTEGER PRIMARY KEY AUTOINCREMENT,
				session_id TEXT NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
				role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
				content TEXT NOT NULL,
				client_id TEXT NOT NULL DEFAULT '',
				diagnostics_json TEXT NOT NULL DEFAULT '{}',
				created_at TEXT NOT NULL
			)`,
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO messages(seq, session_id, role, content, client_id, diagnostics_json, created_at)
			SELECT seq, ?, role, content, client_id, '{}', created_at FROM messages_v11
		`, activeID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DROP TABLE messages_v11`); err != nil {
			return err
		}
	}

	for _, statement := range []string{
		`CREATE INDEX IF NOT EXISTS messages_session_seq ON messages(session_id, seq)`,
		`CREATE INDEX IF NOT EXISTS chat_sessions_saved_updated ON chat_sessions(saved DESC, updated_at DESC, id)`,
		`CREATE TABLE IF NOT EXISTS chat_session_cursors (
			client_id TEXT NOT NULL,
			session_id TEXT NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
			last_seq INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(client_id, session_id)
		)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO chat_session_cursors(client_id, session_id, last_seq, updated_at)
		SELECT client_id, ?, last_seq, updated_at FROM client_cursors
	`, activeID); err != nil {
		return err
	}
	return nil
}

// reconcileRockfireSchema repairs the two table-shape differences created by
// the unmerged Rockfire branch. Its motion_blocks, funscript_files, queues,
// personas, and UI tables are preserved for the explicit LSO data-import
// phase; later migrations rename the incompatible personas table before
// creating the canonical one rather than guessing how to reinterpret it.
func reconcileRockfireSchema(ctx context.Context, tx *sql.Tx) error {
	integerSettingsID, err := columnHasType(ctx, tx, "settings", "id", "INTEGER")
	if err != nil {
		return err
	}
	if integerSettingsID {
		var document, updatedAt string
		err := tx.QueryRowContext(ctx, `SELECT document, updated_at FROM settings WHERE id = 1`).Scan(
			&document,
			&updatedAt,
		)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read Rockfire settings row: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `ALTER TABLE settings RENAME TO settings_rockfire_legacy`); err != nil {
			return fmt.Errorf("rename Rockfire settings table: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE settings (
				id TEXT PRIMARY KEY CHECK (id = 'current'),
				document TEXT NOT NULL,
				updated_at TEXT NOT NULL
			)
		`); err != nil {
			return fmt.Errorf("create canonical settings table: %w", err)
		}
		if document != "" {
			if updatedAt == "" {
				updatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO settings(id, document, updated_at) VALUES('current', ?, ?)
			`, document, updatedAt); err != nil {
				return fmt.Errorf("copy Rockfire settings row: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DROP TABLE settings_rockfire_legacy`); err != nil {
			return fmt.Errorf("drop migrated Rockfire settings table: %w", err)
		}
	}

	hasPromptTimestamp, err := columnExists(ctx, tx, "prompt_sets", "created_at")
	if err != nil {
		return err
	}
	if !hasPromptTimestamp {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE prompt_sets ADD COLUMN created_at TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add prompt set timestamp: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE prompt_sets SET created_at = ? WHERE created_at = ''
		`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return fmt.Errorf("backfill prompt set timestamp: %w", err)
		}
	}
	return nil
}

// runMigrationHook applies the Go half of a migration step. Some versions need
// data reshaping or a guarded probe that plain SQL statements cannot express.
func runMigrationHook(ctx context.Context, tx *sql.Tx, version int) error {
	var err error
	switch version {
	case 8:
		err = reconcileRockfireSchema(ctx, tx)
	case 12:
		err = migrateChatSessions(ctx, tx)
	case 13:
		err = migrateCommittedMessages(ctx, tx)
	case 14:
		err = migrateVideoScriptOffset(ctx, tx)
	case 15:
		err = migrateVideoMediaTooling(ctx, tx)
	case 16:
		err = migratePersonas(ctx, tx)
	case 17:
		err = migratePersonaLore(ctx, tx)
	case 19:
		err = migrateAccountProfiles(ctx, tx)
	case 21:
		err = migrateChatRecovery(ctx, tx)
	case 22:
		err = migrateSessionManagement(ctx, tx)
	case 23:
		err = migrateAccessAudit(ctx, tx)
	case 27:
		err = migrateVideoMetadata(ctx, tx)
	case 28:
		err = migrateMediaTagKeys(ctx, tx)
	case 29:
		err = migrateInterfaceAccess(ctx, tx)
	case 30:
		err = migratePersonaReplyLength(ctx, tx)
	default:
		return nil
	}
	if err != nil {
		return fmt.Errorf("apply SQLite migration hook at v%d: %w", version, err)
	}
	return nil
}

// migrateVideoScriptOffset adds the per-video calibration column when it is
// absent. Re-running a migration over an already-current database is a normal
// recovery path here, so the step has to be idempotent.
func migrateVideoScriptOffset(ctx context.Context, tx *sql.Tx) error {
	exists, err := columnExists(ctx, tx, "media_videos", "script_offset_ms")
	if err != nil || exists {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`ALTER TABLE media_videos ADD COLUMN script_offset_ms INTEGER NOT NULL DEFAULT 0`)
	return err
}

// migrateVideoMediaTooling adds the thumbnail, compatibility, and superseded
// columns. Compatibility defaults to "unknown" rather than "playable": the app
// has never observed these files play, and claiming otherwise would suppress
// the conversion offer on exactly the rows that need it.
func migrateVideoMediaTooling(ctx context.Context, tx *sql.Tx) error {
	additions := []struct {
		column     string
		definition string
	}{
		{"thumbnail_generated_at", `TEXT`},
		{"compatibility", `TEXT NOT NULL DEFAULT 'unknown'`},
		{"video_codec", `TEXT`},
		{"audio_codec", `TEXT`},
		{"superseded", `INTEGER NOT NULL DEFAULT 0 CHECK (superseded IN (0, 1))`},
	}
	for _, addition := range additions {
		exists, err := columnExists(ctx, tx, "media_videos", addition.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		statement := fmt.Sprintf( // #nosec G201 -- internal constants only.
			`ALTER TABLE media_videos ADD COLUMN %s %s`, addition.column, addition.definition)
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// migrateSessionPersona records which persona a conversation was held with.
// The column is a plain string rather than a foreign key, and persona deletion
// deliberately does not cascade: an old session should keep reading as it was
// written even after the persona is gone. Callers resolve a dangling id to the
// global axis values and say so.
func migrateSessionPersona(ctx context.Context, tx *sql.Tx) error {
	exists, err := columnExists(ctx, tx, "chat_sessions", "persona_id")
	if err != nil || exists {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`ALTER TABLE chat_sessions ADD COLUMN persona_id TEXT NOT NULL DEFAULT ''`)
	return err
}

// migratePersonas creates the canonical persona table without overwriting the
// incompatible Rockfire/LSO table preserved for explicit import. A direct
// CREATE TABLE IF NOT EXISTS is unsafe here: both lineages use the same name.
func migratePersonas(ctx context.Context, tx *sql.Tx) error {
	canonical, err := columnExists(ctx, tx, "personas", "chat_voice")
	if err != nil {
		return err
	}
	existing, err := tableExists(ctx, tx, "personas")
	if err != nil {
		return err
	}
	if existing && !canonical {
		legacyExists, legacyErr := tableExists(ctx, tx, "personas_rockfire_legacy")
		if legacyErr != nil {
			return legacyErr
		}
		if legacyExists {
			return errors.New("both personas and personas_rockfire_legacy exist with non-canonical schemas")
		}
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE personas RENAME TO personas_rockfire_legacy`); err != nil {
			return fmt.Errorf("preserve Rockfire personas table: %w", err)
		}
	}
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS personas (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			chat_voice TEXT NOT NULL DEFAULT 'warm',
			reaction_style TEXT NOT NULL DEFAULT 'neutral',
			prompt_set_id TEXT NOT NULL DEFAULT '',
			default_focus_area TEXT NOT NULL DEFAULT 'full',
			portrait_updated_at TEXT NOT NULL DEFAULT '',
			last_used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS personas_used
			ON personas(last_used_at DESC, name, id)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return migrateSessionPersona(ctx, tx)
}

func migratePersonaLore(ctx context.Context, tx *sql.Tx) error {
	if err := migratePersonas(ctx, tx); err != nil {
		return err
	}
	exists, err := columnExists(ctx, tx, "personas", "lore_mode")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := tx.ExecContext(ctx,
			`ALTER TABLE personas ADD COLUMN lore_mode TEXT NOT NULL DEFAULT 'off'`); err != nil {
			return err
		}
	}
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS persona_lore (
			id TEXT PRIMARY KEY,
			persona_id TEXT NOT NULL,
			text TEXT NOT NULL,
			keywords_json TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			FOREIGN KEY(persona_id) REFERENCES personas(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS persona_lore_persona_created
			ON persona_lore(persona_id, created_at, id)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func tableExists(ctx context.Context, tx *sql.Tx, table string) (bool, error) {
	var count int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`,
		table,
	).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func columnHasType(ctx context.Context, tx *sql.Tx, table, column, columnType string) (bool, error) {
	typeName, exists, err := tableColumnType(ctx, tx, table, column)
	return exists && strings.EqualFold(typeName, columnType), err
}

func columnExists(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	_, exists, err := tableColumnType(ctx, tx, table, column)
	return exists, err
}

func tableColumnType(ctx context.Context, tx *sql.Tx, table, column string) (string, bool, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table)) // #nosec G201 -- internal constants only.
	if err != nil {
		return "", false, fmt.Errorf("inspect %s table: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, typeName string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &typeName, &notNull, &defaultValue, &primaryKey); err != nil {
			return "", false, fmt.Errorf("scan %s table metadata: %w", table, err)
		}
		if strings.EqualFold(name, column) {
			return typeName, true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", false, fmt.Errorf("read %s table metadata: %w", table, err)
	}
	return "", false, nil
}

func (db *DB) schemaVersion(ctx context.Context) (int, error) {
	var version int
	if err := db.sql.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("read SQLite schema version: %w", err)
	}
	return version, nil
}

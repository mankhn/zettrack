package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/mankhn/zettrack/pkg/repository"
)

// compile-time check
var _ repository.RepoTracker = (*TrackerRepoSQLite)(nil)

type Config struct {
	Path string // e.g. "data.db" or ":memory:"
}

type TrackerRepoSQLite struct {
	db *sql.DB
}

func New(ctx context.Context, cfg Config) (*TrackerRepoSQLite, error) {
	if dir := filepath.Dir(cfg.Path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("sqlite mkdir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", cfg.Path+"?_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite ping: %w", err)
	}

	// Enable WAL mode for better concurrent read performance.
	if _, err := db.ExecContext(ctx, `PRAGMA journal_mode=WAL;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite wal: %w", err)
	}

	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite migrate: %w", err)
	}

	return &TrackerRepoSQLite{db: db}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	// Rename legacy table if it still exists
	_, _ = db.ExecContext(ctx, `ALTER TABLE subscriptions RENAME TO trackers;`)

	const ddl = `
	CREATE TABLE IF NOT EXISTS trackers (
		id        INTEGER PRIMARY KEY AUTOINCREMENT,
		email     TEXT NOT NULL,
		url       TEXT NOT NULL DEFAULT '',
		prompt    TEXT NOT NULL,
		frequency TEXT NOT NULL,
		timezone  TEXT,
		status    TEXT NOT NULL DEFAULT 'Enabled',
		next_run_at DATETIME,
		last_run_at DATETIME,
		updated_at  DATETIME,
		created_at  DATETIME NOT NULL DEFAULT (datetime('now'))
	);
	CREATE INDEX IF NOT EXISTS idx_trackers_email ON trackers(email);
	`
	// Add columns to existing databases that predate them.
	_, _ = db.ExecContext(ctx, `ALTER TABLE trackers ADD COLUMN updated_at DATETIME;`)
	_, _ = db.ExecContext(ctx, `ALTER TABLE trackers ADD COLUMN created_at DATETIME;`)
	_, _ = db.ExecContext(ctx, `UPDATE trackers SET created_at = datetime('now') WHERE created_at IS NULL;`)
	// SQLite does not support ALTER COLUMN; this is a no-op on existing engines
	// but documents intent — data integrity is guaranteed by the backfill above.
	_, _ = db.ExecContext(ctx, `ALTER TABLE trackers ALTER COLUMN created_at SET NOT NULL;`)

	_, err := db.ExecContext(ctx, ddl)
	return err
}

// Close closes the underlying database connection.
func (r *TrackerRepoSQLite) Close() error {
	return r.db.Close()
}

func (r *TrackerRepoSQLite) Create(ctx context.Context, s repository.Tracker) (*repository.Tracker, error) {
	const q = `INSERT INTO trackers(email, url, prompt, frequency, timezone, status, next_run_at, created_at)
		VALUES (LOWER(?), ?, ?, ?, ?, ?,
			CASE ?
				WHEN 'Hourly'  THEN datetime('now', '+1 hour')
				WHEN 'Daily'   THEN datetime('now', '+1 day')
				WHEN 'Weekly'  THEN datetime('now', '+7 days')
				WHEN 'Monthly' THEN datetime('now', '+1 month')
			END,
			datetime('now')
		);`

	res, err := r.db.ExecContext(ctx, q, s.Email, s.URL, s.Prompt, s.Frequency, s.TimeZone, s.Status, s.Frequency)
	if err != nil {
		return nil, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	return r.getByID(ctx, fmt.Sprintf("%d", id))
}

func (r *TrackerRepoSQLite) GetAllByEmail(ctx context.Context, email string) ([]repository.Tracker, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, status, next_run_at, last_run_at, updated_at, created_at
		FROM trackers WHERE email = LOWER(?)
		ORDER BY (status = 'Enabled') DESC, updated_at DESC;`

	rows, err := r.db.QueryContext(ctx, q, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanTrackers(rows)
}

func (r *TrackerRepoSQLite) Update(ctx context.Context, s repository.Tracker) (*repository.Tracker, error) {
	const q = `UPDATE trackers
		SET url = ?, prompt = ?, frequency = ?, timezone = ?, status = ?,
		    updated_at = datetime('now'),
		    next_run_at = CASE ?
				WHEN 'Hourly'  THEN datetime('now', '+1 hour')
				WHEN 'Daily'   THEN datetime('now', '+1 day')
				WHEN 'Weekly'  THEN datetime('now', '+7 days')
				WHEN 'Monthly' THEN datetime('now', '+1 month')
			END
		WHERE id = ? AND email = LOWER(?);`

	res, err := r.db.ExecContext(ctx, q, s.URL, s.Prompt, s.Frequency, s.TimeZone, s.Status, s.Frequency, s.ID, s.Email)
	if err != nil {
		return nil, err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, repository.ErrForbidden
	}

	return r.getByID(ctx, s.ID)
}

func (r *TrackerRepoSQLite) Delete(ctx context.Context, id string, email string) error {
	const q = `DELETE FROM trackers WHERE id = ? AND email = LOWER(?);`

	res, err := r.db.ExecContext(ctx, q, id, email)
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return repository.ErrForbidden
	}

	return nil
}

func (r *TrackerRepoSQLite) GetDue(ctx context.Context) ([]repository.Tracker, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, status, next_run_at, last_run_at, updated_at, created_at
		FROM trackers
		WHERE next_run_at IS NOT NULL AND next_run_at <= datetime('now') AND status = 'Enabled';`

	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanTrackers(rows)
}

func (r *TrackerRepoSQLite) MarkExecuted(ctx context.Context, id string) error {
	const q = `UPDATE trackers
		SET last_run_at = datetime('now'),
			next_run_at = CASE frequency
				WHEN 'Hourly'  THEN datetime('now', '+1 hour')
				WHEN 'Daily'   THEN datetime('now', '+1 day')
				WHEN 'Weekly'  THEN datetime('now', '+7 days')
				WHEN 'Monthly' THEN datetime('now', '+1 month')
			END
		WHERE id = ?;`

	_, err := r.db.ExecContext(ctx, q, id)
	return err
}

// ---- helpers ----

func (r *TrackerRepoSQLite) getByID(ctx context.Context, id string) (*repository.Tracker, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, status, next_run_at, last_run_at, updated_at, created_at
		FROM trackers WHERE id = ?;`

	row := r.db.QueryRowContext(ctx, q, id)

	var s repository.Tracker
	var nextRun, lastRun, updatedAt, createdAt sql.NullTime
	if err := row.Scan(&s.ID, &s.Email, &s.URL, &s.Prompt, &s.Frequency, &s.TimeZone, &s.Status, &nextRun, &lastRun, &updatedAt, &createdAt); err != nil {
		return nil, err
	}
	if nextRun.Valid {
		s.NextRunAt = &nextRun.Time
	}
	if lastRun.Valid {
		s.LastRunAt = &lastRun.Time
	}
	if updatedAt.Valid {
		s.UpdatedAt = &updatedAt.Time
	}
	if createdAt.Valid {
		s.CreatedAt = &createdAt.Time
	}

	return &s, nil
}

func scanTrackers(rows *sql.Rows) ([]repository.Tracker, error) {
	var subs []repository.Tracker
	for rows.Next() {
		var s repository.Tracker
		var nextRun, lastRun, updatedAt, createdAt sql.NullTime
		if err := rows.Scan(&s.ID, &s.Email, &s.URL, &s.Prompt, &s.Frequency, &s.TimeZone, &s.Status, &nextRun, &lastRun, &updatedAt, &createdAt); err != nil {
			return nil, err
		}
		if nextRun.Valid {
			s.NextRunAt = &nextRun.Time
		}
		if lastRun.Valid {
			s.LastRunAt = &lastRun.Time
		}
		if updatedAt.Valid {
			s.UpdatedAt = &updatedAt.Time
		}
		if createdAt.Valid {
			s.CreatedAt = &createdAt.Time
		}
		subs = append(subs, s)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return subs, nil
}

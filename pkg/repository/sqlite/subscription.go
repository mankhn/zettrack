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
var _ repository.RepoSubscription = (*SubscriptionRepoSQLite)(nil)

type Config struct {
	Path string // e.g. "data.db" or ":memory:"
}

type SubscriptionRepoSQLite struct {
	db *sql.DB
}

func New(ctx context.Context, cfg Config) (*SubscriptionRepoSQLite, error) {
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

	return &SubscriptionRepoSQLite{db: db}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	const ddl = `
	CREATE TABLE IF NOT EXISTS subscriptions (
		id        INTEGER PRIMARY KEY AUTOINCREMENT,
		email     TEXT NOT NULL,
		url       TEXT NOT NULL DEFAULT '',
		prompt    TEXT NOT NULL,
		frequency TEXT NOT NULL,
		timezone  TEXT,
		status    TEXT NOT NULL DEFAULT 'Enabled',
		next_run_at DATETIME,
		last_run_at DATETIME
	);
	CREATE INDEX IF NOT EXISTS idx_subscriptions_email ON subscriptions(email);
	`
	_, err := db.ExecContext(ctx, ddl)
	return err
}

// Close closes the underlying database connection.
func (r *SubscriptionRepoSQLite) Close() error {
	return r.db.Close()
}

func (r *SubscriptionRepoSQLite) Create(ctx context.Context, s repository.Subscription) (*repository.Subscription, error) {
	const q = `INSERT INTO subscriptions(email, url, prompt, frequency, timezone, status, next_run_at)
		VALUES (LOWER(?), ?, ?, ?, ?, ?,
			CASE ?
				WHEN 'Hourly'  THEN datetime('now', '+1 hour')
				WHEN 'Daily'   THEN datetime('now', '+1 day')
				WHEN 'Weekly'  THEN datetime('now', '+7 days')
				WHEN 'Monthly' THEN datetime('now', '+1 month')
			END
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

func (r *SubscriptionRepoSQLite) GetAllByEmail(ctx context.Context, email string) ([]repository.Subscription, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, status, next_run_at, last_run_at
		FROM subscriptions WHERE email = LOWER(?);`

	rows, err := r.db.QueryContext(ctx, q, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanSubscriptions(rows)
}

func (r *SubscriptionRepoSQLite) Update(ctx context.Context, s repository.Subscription) (*repository.Subscription, error) {
	const q = `UPDATE subscriptions
		SET url = ?, prompt = ?, frequency = ?, timezone = ?, status = ?,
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

func (r *SubscriptionRepoSQLite) Delete(ctx context.Context, id string, email string) error {
	const q = `DELETE FROM subscriptions WHERE id = ? AND email = LOWER(?);`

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

func (r *SubscriptionRepoSQLite) GetDue(ctx context.Context) ([]repository.Subscription, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, status, next_run_at, last_run_at
		FROM subscriptions
		WHERE next_run_at IS NOT NULL AND next_run_at <= datetime('now') AND status = 'Enabled';`

	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanSubscriptions(rows)
}

func (r *SubscriptionRepoSQLite) MarkExecuted(ctx context.Context, id string) error {
	const q = `UPDATE subscriptions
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

func (r *SubscriptionRepoSQLite) getByID(ctx context.Context, id string) (*repository.Subscription, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, status, next_run_at, last_run_at
		FROM subscriptions WHERE id = ?;`

	row := r.db.QueryRowContext(ctx, q, id)

	var s repository.Subscription
	var nextRun, lastRun sql.NullTime
	if err := row.Scan(&s.ID, &s.Email, &s.URL, &s.Prompt, &s.Frequency, &s.TimeZone, &s.Status, &nextRun, &lastRun); err != nil {
		return nil, err
	}
	if nextRun.Valid {
		s.NextRunAt = &nextRun.Time
	}
	if lastRun.Valid {
		s.LastRunAt = &lastRun.Time
	}

	return &s, nil
}

func scanSubscriptions(rows *sql.Rows) ([]repository.Subscription, error) {
	var subs []repository.Subscription
	for rows.Next() {
		var s repository.Subscription
		var nextRun, lastRun sql.NullTime
		if err := rows.Scan(&s.ID, &s.Email, &s.URL, &s.Prompt, &s.Frequency, &s.TimeZone, &s.Status, &nextRun, &lastRun); err != nil {
			return nil, err
		}
		if nextRun.Valid {
			s.NextRunAt = &nextRun.Time
		}
		if lastRun.Valid {
			s.LastRunAt = &lastRun.Time
		}
		subs = append(subs, s)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return subs, nil
}

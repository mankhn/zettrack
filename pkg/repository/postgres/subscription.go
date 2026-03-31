package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mankhn/zettrack/pkg/repository"
)

type Config struct {
	Url string
}

type SubscriptionRepoPostgres struct {
	db *pgxpool.Pool
}

func New(ctx context.Context, cfg Config) (*SubscriptionRepoPostgres, error) {
	pool, err := pgxpool.New(ctx, cfg.Url)
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return &SubscriptionRepoPostgres{db: pool}, nil
}

func (r *SubscriptionRepoPostgres) Create(ctx context.Context, s repository.Subscription) (*repository.Subscription, error) {
	const q = `INSERT INTO subscriptions(email, url, prompt, frequency, timezone)
		VALUES (LOWER($1), $2, $3, $4, $5)
		RETURNING id, email, url, prompt, frequency, timezone, next_run_at, last_run_at;`

	var out repository.Subscription
	err := r.db.QueryRow(ctx, q, s.Email, s.URL, s.Prompt, s.Frequency, s.TimeZone).Scan(&out.ID, &out.Email, &out.URL, &out.Prompt, &out.Frequency, &out.TimeZone, &out.NextRunAt, &out.LastRunAt)
	if err != nil {
		return nil, err
	}

	return &out, nil
}

func (r *SubscriptionRepoPostgres) GetAllByEmail(ctx context.Context, email string) ([]repository.Subscription, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, next_run_at, last_run_at FROM subscriptions WHERE email = LOWER($1);`

	rows, err := r.db.Query(ctx, q, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subscriptions []repository.Subscription
	for rows.Next() {
		var s repository.Subscription
		if err := rows.Scan(&s.ID, &s.Email, &s.URL, &s.Prompt, &s.Frequency, &s.TimeZone, &s.NextRunAt, &s.LastRunAt); err != nil {
			return nil, err
		}
		subscriptions = append(subscriptions, s)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return subscriptions, nil
}

func (r *SubscriptionRepoPostgres) Update(ctx context.Context, s repository.Subscription) (*repository.Subscription, error) {
	const q = `UPDATE subscriptions 
		SET url = $3, prompt = $4, frequency = $5, timezone = $6 
		WHERE id = $1 AND email = LOWER($2)
		RETURNING id, email, url, prompt, frequency, timezone, next_run_at, last_run_at;`

	var out repository.Subscription
	err := r.db.QueryRow(ctx, q, s.ID, s.Email, s.URL, s.Prompt, s.Frequency, s.TimeZone).Scan(&out.ID, &out.Email, &out.URL, &out.Prompt, &out.Frequency, &out.TimeZone, &out.NextRunAt, &out.LastRunAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, repository.ErrForbidden
		}
		return nil, err
	}

	return &out, nil
}

func (r *SubscriptionRepoPostgres) Delete(ctx context.Context, id string, email string) error {
	const q = `DELETE FROM subscriptions WHERE id = $1 AND email = LOWER($2);`

	result, err := r.db.Exec(ctx, q, id, email)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return repository.ErrForbidden
	}

	return nil
}

func (r *SubscriptionRepoPostgres) GetDue(ctx context.Context) ([]repository.Subscription, error) {
	const q = `SELECT id, email, url, prompt, frequency, timezone, next_run_at, last_run_at
		FROM subscriptions
		WHERE next_run_at IS NOT NULL AND next_run_at <= NOW();`

	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []repository.Subscription
	for rows.Next() {
		var s repository.Subscription
		if err := rows.Scan(&s.ID, &s.Email, &s.URL, &s.Prompt, &s.Frequency, &s.TimeZone, &s.NextRunAt, &s.LastRunAt); err != nil {
			return nil, err
		}
		subs = append(subs, s)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return subs, nil
}

func (r *SubscriptionRepoPostgres) MarkExecuted(ctx context.Context, id string) error {
	const q = `UPDATE subscriptions
		SET last_run_at = NOW(),
			next_run_at = CASE frequency
				WHEN 'Hourly' THEN NOW() + INTERVAL '1 hour'
				WHEN 'Daily' THEN NOW() + INTERVAL '1 day'
				WHEN 'Weekly' THEN NOW() + INTERVAL '7 days'
				WHEN 'Monthly' THEN NOW() + INTERVAL '1 month'
			END
		WHERE id = $1;`

	_, err := r.db.Exec(ctx, q, id)
	return err
}

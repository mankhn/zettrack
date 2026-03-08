package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mankhn/zettrack/modules/service/internal/repository"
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
	const q = `INSERT INTO subscriptions(email, prompt, frequency, timezone)
		VALUES (LOWER($1), $2, $3, $4)
		RETURNING id, email, prompt, frequency, timezone, next_run_at, last_run_at;`

	var out repository.Subscription
	err := r.db.QueryRow(ctx, q, s.Email, s.Prompt, s.Frequency, s.TimeZone).Scan(&out.ID, &out.Email, &out.Prompt, &out.Frequency, &out.TimeZone, &out.NextRunAt, &out.LastRunAt)
	if err != nil {
		return nil, err
	}

	return &out, nil
}

func (r *SubscriptionRepoPostgres) GetAllByEmail(ctx context.Context, email string) ([]repository.Subscription, error) {
	const q = `SELECT id, email, prompt, frequency, timezone, next_run_at, last_run_at FROM subscriptions WHERE email = LOWER($1);`

	rows, err := r.db.Query(ctx, q, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subscriptions []repository.Subscription
	for rows.Next() {
		var s repository.Subscription
		if err := rows.Scan(&s.ID, &s.Email, &s.Prompt, &s.Frequency, &s.TimeZone, &s.NextRunAt, &s.LastRunAt); err != nil {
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
		SET prompt = $3, frequency = $4, timezone = $5 
		WHERE id = $1 AND email = LOWER($2)
		RETURNING id, email, prompt, frequency, timezone, next_run_at, last_run_at;`

	var out repository.Subscription
	err := r.db.QueryRow(ctx, q, s.ID, s.Email, s.Prompt, s.Frequency, s.TimeZone).Scan(&out.ID, &out.Email, &out.Prompt, &out.Frequency, &out.TimeZone, &out.NextRunAt, &out.LastRunAt)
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

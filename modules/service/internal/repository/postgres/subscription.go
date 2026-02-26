package postgres

import (
	"context"

	"github.com/mankhn/subx/modules/service/internal/repository"

	"github.com/jackc/pgx/v5/pgxpool"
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
	const q = `INSERT INTO subscriptions(email, prompt, frequency)
		VALUES ($1, $2, $3)
		RETURNING id, email, prompt, frequency;`

	var out repository.Subscription
	err := r.db.QueryRow(ctx, q, s.Email, s.Prompt, s.Frequency).Scan(&out.ID, &out.Email, &out.Prompt, &out.Frequency)
	if err != nil {
		return nil, err
	}

	return &out, nil
}

func (r *SubscriptionRepoPostgres) GetAll(ctx context.Context) ([]repository.Subscription, error) {
	const q = `SELECT id, email, prompt, frequency FROM subscriptions;`

	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subscriptions []repository.Subscription
	for rows.Next() {
		var s repository.Subscription
		if err := rows.Scan(&s.ID, &s.Email, &s.Prompt, &s.Frequency); err != nil {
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
		SET email = $2, prompt = $3, frequency = $4
		WHERE id = $1
		RETURNING id, email, prompt, frequency;`

	var out repository.Subscription
	err := r.db.QueryRow(ctx, q, s.ID, s.Email, s.Prompt, s.Frequency).Scan(&out.ID, &out.Email, &out.Prompt, &out.Frequency)
	if err != nil {
		return nil, err
	}

	return &out, nil
}

func (r *SubscriptionRepoPostgres) Delete(ctx context.Context, id string) error {
	const q = `DELETE FROM subscriptions WHERE id = $1;`

	result, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return err
	}

	return nil
}

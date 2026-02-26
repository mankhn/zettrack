package repository

import (
	"context"
	"time"
)

type Frequency string

const (
	Hourly  Frequency = "Hourly"
	Daily   Frequency = "Daily"
	Weekly  Frequency = "Weekly"
	Monthly Frequency = "Monthly"
)

type Subscription struct {
	ID        string
	Email     string
	Prompt    string
	TimeZone  string
	Frequency Frequency
	NextRunAt time.Time
	LastRunAt time.Time
}

type RepoSubscription interface {
	Create(ctx context.Context, s Subscription) (*Subscription, error)
	GetAll(ctx context.Context) ([]Subscription, error)
	Update(ctx context.Context, s Subscription) (*Subscription, error)
	Delete(ctx context.Context, id string) error
}

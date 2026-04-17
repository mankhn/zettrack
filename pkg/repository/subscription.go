package repository

import (
	"context"
	"errors"
	"time"
)

var ErrForbidden = errors.New("forbidden: not the owner of this subscription")

type Frequency string

const (
	Hourly  Frequency = "Hourly"
	Daily   Frequency = "Daily"
	Weekly  Frequency = "Weekly"
	Monthly Frequency = "Monthly"
)

type Status string

const (
	Enabled  Status = "Enabled"
	Disabled Status = "Disabled"
)

type Subscription struct {
	ID        string
	URL       string
	Email     string
	Prompt    string
	TimeZone  string
	Frequency Frequency
	Status    Status
	NextRunAt *time.Time
	LastRunAt *time.Time
}

type RepoSubscription interface {
	Create(ctx context.Context, s Subscription) (*Subscription, error)
	GetAllByEmail(ctx context.Context, email string) ([]Subscription, error)
	Update(ctx context.Context, s Subscription) (*Subscription, error)
	Delete(ctx context.Context, id string, email string) error
	GetDue(ctx context.Context) ([]Subscription, error)
	MarkExecuted(ctx context.Context, id string) error
}

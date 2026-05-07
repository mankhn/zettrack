package repository

import (
	"context"
	"errors"
	"time"
)

var ErrForbidden = errors.New("forbidden: not the owner of this tracker")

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

type Tracker struct {
	ID        string
	URL       string
	Email     string
	Prompt    string
	TimeZone  string
	Frequency Frequency
	Status    Status
	NextRunAt *time.Time
	LastRunAt *time.Time
	UpdatedAt *time.Time
	CreatedAt *time.Time
}

type RepoTracker interface {
	Create(ctx context.Context, s Tracker) (*Tracker, error)
	GetAllByEmail(ctx context.Context, email string) ([]Tracker, error)
	Update(ctx context.Context, s Tracker) (*Tracker, error)
	Delete(ctx context.Context, id string, email string) error
	GetDue(ctx context.Context) ([]Tracker, error)
	MarkExecuted(ctx context.Context, id string) error
}

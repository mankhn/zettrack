package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/mankhn/subx/modules/service/internal/middleware"
	"github.com/mankhn/subx/modules/service/internal/repository"
)

func validatePayload(payload repository.Subscription) error {
	if payload.TimeZone == "" {
		return errors.New("timezone is required")
	}

	if _, err := time.LoadLocation(payload.TimeZone); err != nil {
		return errors.New("invalid timezone")
	}

	if len(strings.TrimSpace(payload.Prompt)) < 5 {
		return errors.New("prompt is required")
	}

	switch payload.Frequency {
	case repository.Hourly, repository.Daily, repository.Weekly, repository.Monthly:
	default:
		return errors.New("invalid frequency")
	}

	return nil
}

func CreateAddSubscriptionHandler(ctx context.Context, repo repository.RepoSubscription) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req repository.Subscription
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		if err := validatePayload(req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		email := middleware.UserEmailFromContext(ctx)

		sub, err := repo.Create(ctx, repository.Subscription{
			Email:     email,
			Prompt:    req.Prompt,
			TimeZone:  req.TimeZone,
			Frequency: req.Frequency,
		})
		if err != nil {
			http.Error(w, "failed to create subscription", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(sub)
	}
}

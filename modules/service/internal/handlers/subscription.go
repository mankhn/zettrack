package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mankhn/zettrack/modules/service/config"
	"github.com/mankhn/zettrack/modules/service/internal/middleware"
	"github.com/mankhn/zettrack/pkg/repository"
)

func checkFrequencyPermission(premiumEmails []string, email string, frequency repository.Frequency) error {
	if frequency == repository.Hourly {
		if !slices.Contains(premiumEmails, email) {
			return errors.New("timezone is required")
		}
	}

	return nil
}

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

func CreateAddSubscriptionHandler(cfg *config.Config, repo repository.RepoSubscription) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req repository.Subscription
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			log.Println(err)
			return
		}

		if err := validatePayload(req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			log.Println(err)
			return
		}

		email := middleware.UserEmailFromContext(r.Context())

		if err := checkFrequencyPermission(cfg.PremiumEmails, email, req.Frequency); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			log.Println(err)
			return
		}

		sub, err := repo.Create(r.Context(), repository.Subscription{
			Email:     email,
			Prompt:    req.Prompt,
			TimeZone:  req.TimeZone,
			Frequency: req.Frequency,
		})
		if err != nil {
			http.Error(w, "failed to create subscription", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(sub)
	}
}

func CreateGetAllSubscriptionHandler(cfg *config.Config, repo repository.RepoSubscription) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := middleware.UserEmailFromContext(r.Context())

		subs, err := repo.GetAllByEmail(r.Context(), email)
		if err != nil {
			http.Error(w, "failed to get subscriptions", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(subs)
	}
}

func CreateUpdateSubscriptionHandler(cfg *config.Config, repo repository.RepoSubscription) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if id == "" {
			http.Error(w, "missing subscription id", http.StatusBadRequest)
			return
		}

		var req repository.Subscription
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			log.Println(err)
			return
		}

		if err := validatePayload(req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			log.Println(err)
			return
		}

		email := middleware.UserEmailFromContext(r.Context())

		if err := checkFrequencyPermission(cfg.PremiumEmails, email, req.Frequency); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			log.Println(err)
			return
		}

		sub, err := repo.Update(r.Context(), repository.Subscription{
			ID:        id,
			Email:     email,
			Prompt:    req.Prompt,
			TimeZone:  req.TimeZone,
			Frequency: req.Frequency,
		})
		if err != nil {
			if errors.Is(err, repository.ErrForbidden) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			http.Error(w, "failed to update subscription", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(sub)
	}
}

func CreateDeleteSubscriptionHandler(cfg *config.Config, repo repository.RepoSubscription) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if id == "" {
			http.Error(w, "missing subscription id", http.StatusBadRequest)
			return
		}

		email := middleware.UserEmailFromContext(r.Context())

		if err := repo.Delete(r.Context(), id, email); err != nil {
			if errors.Is(err, repository.ErrForbidden) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			http.Error(w, "failed to delete subscription", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.WriteHeader(http.StatusOK)
	}
}

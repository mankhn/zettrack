package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mankhn/zettrack/modules/service/config"
	"github.com/mankhn/zettrack/modules/service/internal/middleware"
	"github.com/mankhn/zettrack/pkg/repository"
)

type errorResponse struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSONError(w http.ResponseWriter, message string, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	resp := errorResponse{}
	resp.Error.Message = message
	json.NewEncoder(w).Encode(resp)
}

func checkFrequencyPermission(premiumEmails []string, email string, frequency repository.Frequency) error {
	if frequency == repository.Hourly {
		if !slices.Contains(premiumEmails, email) {
			return errors.New("hourly frequency is only available for premium users")
		}
	}

	return nil
}

func validatePayload(payload repository.Subscription) error {
	if strings.TrimSpace(payload.URL) == "" {
		return errors.New("url is required")
	}

	parsedURL, err := url.ParseRequestURI(payload.URL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return errors.New("invalid url: must be a valid http or https URL")
	}

	// TimeZone is optional, but if provided must be valid
	if payload.TimeZone != "" {
		if _, err := time.LoadLocation(payload.TimeZone); err != nil {
			return errors.New("invalid timezone")
		}
	}

	if len(strings.TrimSpace(payload.Prompt)) < 5 {
		return errors.New("prompt is required")
	}

	switch payload.Frequency {
	case repository.Hourly, repository.Daily, repository.Weekly, repository.Monthly:
	default:
		return errors.New("invalid frequency")
	}

	switch payload.Status {
	case repository.Enabled, repository.Disabled:
	default:
		return errors.New("invalid status")
	}

	return nil
}

func CreateAddSubscriptionHandler(cfg *config.Config, repo repository.RepoSubscription) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req repository.Subscription
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, "Invalid JSON", http.StatusBadRequest)
			log.Println(err)
			return
		}

		if err := validatePayload(req); err != nil {
			writeJSONError(w, err.Error(), http.StatusBadRequest)
			log.Println(err)
			return
		}

		email := middleware.UserEmailFromContext(r.Context())

		if err := checkFrequencyPermission(cfg.PremiumEmails, email, req.Frequency); err != nil {
			writeJSONError(w, err.Error(), http.StatusForbidden)
			log.Println(err)
			return
		}

		existing, err := repo.GetAllByEmail(r.Context(), email)
		if err != nil {
			writeJSONError(w, "failed to check subscription limit", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		isPremium := slices.Contains(cfg.PremiumEmails, email)
		if !isPremium && len(existing) >= 1 {
			writeJSONError(w, "free plan is limited to 1 subscription", http.StatusForbidden)
			return
		}
		if isPremium && len(existing) >= 10 {
			writeJSONError(w, "premium plan is limited to 10 subscriptions", http.StatusForbidden)
			return
		}

		sub, err := repo.Create(r.Context(), repository.Subscription{
			Email:     email,
			URL:       req.URL,
			Prompt:    req.Prompt,
			TimeZone:  req.TimeZone,
			Frequency: req.Frequency,
			Status:    req.Status,
		})
		if err != nil {
			writeJSONError(w, "failed to create subscription", http.StatusInternalServerError)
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
			writeJSONError(w, "failed to get subscriptions", http.StatusInternalServerError)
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
			writeJSONError(w, "missing subscription id", http.StatusBadRequest)
			return
		}

		var req repository.Subscription
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, "Invalid JSON", http.StatusBadRequest)
			log.Println(err)
			return
		}

		if err := validatePayload(req); err != nil {
			writeJSONError(w, err.Error(), http.StatusBadRequest)
			log.Println(err)
			return
		}

		email := middleware.UserEmailFromContext(r.Context())

		if err := checkFrequencyPermission(cfg.PremiumEmails, email, req.Frequency); err != nil {
			writeJSONError(w, err.Error(), http.StatusForbidden)
			log.Println(err)
			return
		}

		sub, err := repo.Update(r.Context(), repository.Subscription{
			ID:        id,
			Email:     email,
			URL:       req.URL,
			Prompt:    req.Prompt,
			TimeZone:  req.TimeZone,
			Frequency: req.Frequency,
			Status:    req.Status,
		})
		if err != nil {
			if errors.Is(err, repository.ErrForbidden) {
				writeJSONError(w, "forbidden", http.StatusForbidden)
				return
			}
			writeJSONError(w, "failed to update subscription", http.StatusInternalServerError)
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
			writeJSONError(w, "missing subscription id", http.StatusBadRequest)
			return
		}

		email := middleware.UserEmailFromContext(r.Context())

		if err := repo.Delete(r.Context(), id, email); err != nil {
			if errors.Is(err, repository.ErrForbidden) {
				writeJSONError(w, "forbidden", http.StatusForbidden)
				return
			}
			writeJSONError(w, "failed to delete subscription", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.WriteHeader(http.StatusOK)
	}
}

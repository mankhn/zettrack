package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	extractorv1 "github.com/mankhn/zettrack/modules/extractor/proto/gen"
	promptv1 "github.com/mankhn/zettrack/modules/prompt/proto/gen"
	"github.com/mankhn/zettrack/modules/service/config"
	"github.com/mankhn/zettrack/modules/service/internal/middleware"
	ratelimiter "github.com/mankhn/zettrack/pkg/ratelimiter"
)

type ExecuteRequest struct {
	URL    string `json:"url"`
	Prompt string `json:"prompt"`
}

type ExecuteResponse struct {
	Status string `json:"status"`
	Body   string `json:"body"`
}

type ExecuteDeps struct {
	Config    *config.Config
	Prompt    promptv1.PromptServiceClient
	Extractor extractorv1.ExtractorServiceClient
}

func CreateExecuteHandler(deps ExecuteDeps) http.HandlerFunc {

	rl := ratelimiter.NewFWBRateLimiter(&ratelimiter.Config{
		Interval:  time.Hour,
		MaxTokens: 4,
	})
	rl.Setup(context.Background())

	return func(w http.ResponseWriter, r *http.Request) {
		var req ExecuteRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			log.Println(err)
			return
		}

		if strings.TrimSpace(req.URL) == "" {
			http.Error(w, "url is required", http.StatusBadRequest)
			return
		}
		if len(strings.TrimSpace(req.Prompt)) < 5 {
			http.Error(w, "prompt is required", http.StatusBadRequest)
			return
		}

		email := middleware.UserEmailFromContext(r.Context())

		// Apply rate limit only for non-premium users
		if !slices.Contains(deps.Config.PremiumEmails, email) {
			if !rl.Accept(email) {
				http.Error(w, "rate limit exceeded: max 4 requests per hour", http.StatusTooManyRequests)
				return
			}
		}

		// 1. Extract HTML from the URL
		extractResp, err := deps.Extractor.Extract(r.Context(), &extractorv1.ExtractRequest{
			Url: req.URL,
		})
		if err != nil {
			http.Error(w, "failed to extract content", http.StatusBadGateway)
			log.Println(err)
			return
		}

		// 2. Process extracted HTML with the prompt
		promptResp, err := deps.Prompt.Process(r.Context(), &promptv1.ProcessRequest{
			Text:       extractResp.GetHtml(),
			PromptText: req.Prompt,
		})
		if err != nil {
			http.Error(w, "failed to process prompt", http.StatusBadGateway)
			log.Println(err)
			return
		}

		w.Header().Set("Content-Type", "application/json")

		status := "Success"
		if strings.TrimSpace(promptResp.GetResult()) == "" {
			status = "Failed"
		}

		json.NewEncoder(w).Encode(ExecuteResponse{
			Status: status,
			Body:   promptResp.GetResult(),
		})
	}
}

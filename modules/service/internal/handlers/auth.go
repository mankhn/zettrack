package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"time"

	"github.com/golang-jwt/jwt/v5"
	mailer "github.com/mankhn/zettrack/modules/mailer/proto/gen"
	"github.com/mankhn/zettrack/modules/service/config"
	"github.com/mankhn/zettrack/modules/service/internal/middleware"
)

type SendAuthRequest struct {
	Email string `json:"email"`
}

func generateBearer(cfg *config.Config, email string) (string, error) {
	expireSeconds, err := strconv.Atoi(cfg.AppJwtExpireSeconds)
	if err != nil {
		return "", err
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": email,
		"exp": time.Now().UTC().Add(time.Duration(expireSeconds) * time.Second).Unix(),
	})

	bearer, err := token.SignedString([]byte(cfg.AppJwtSecret))
	if err != nil {
		return "", err
	}

	return bearer, nil
}

func CreateSendAuthHandler(cfg *config.Config, mailclient *mailer.MailerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req SendAuthRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			log.Println(err)
			return
		}

		email := strings.ToLower(req.Email)

		if _, err := mail.ParseAddress(email); err != nil {
			http.Error(w, "Invalid Email", http.StatusBadRequest)
			log.Println(err)
			return
		}

		bearer, bearerErr := generateBearer(cfg, email)
		if bearerErr != nil {
			http.Error(w, "Oops... Something went wrong (AE003)", http.StatusInternalServerError)
			log.Println(bearerErr)
			return
		}

		sendEmailReq := &mailer.SendEmailRequest{
			Template: "Authentication",
			Data:     map[string]string{"bearer": bearer},
			Emails:   []*mailer.EmailAddress{{Email: email}},
		}
		if _, err := (*mailclient).SendEmail(r.Context(), sendEmailReq); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "Sent",
		})
	}
}

func CreateRefreshAuthHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := middleware.UserEmailFromContext(r.Context())

		bearer, err := generateBearer(cfg, email)
		if err != nil {
			http.Error(w, "Oops... Something went wrong (AE003)", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		plan := "Regular"
		for _, premiumEmail := range cfg.PremiumEmails {
			if premiumEmail == email {
				plan = "Premium"
				break
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"bearer": bearer,
			"email":  email,
			"plan":   plan,
		})
	}
}

func CreateVerifyAuthHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := middleware.UserEmailFromContext(r.Context())

		plan := "Regular"
		for _, premiumEmail := range cfg.PremiumEmails {
			if premiumEmail == email {
				plan = "Premium"
				break
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"email": email,
			"plan":  plan,
		})
	}
}

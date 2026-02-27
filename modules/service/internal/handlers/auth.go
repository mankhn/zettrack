package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/mail"
	"strings"

	"time"

	"github.com/golang-jwt/jwt/v5"
	mailer "github.com/mankhn/subx/modules/mailer/client"
	"github.com/mankhn/subx/modules/service/config"
)

type SendAuthRequest struct {
	Email string `json:"email"`
}

func CreateSendAuthHandler(ctx context.Context, config *config.Config, mailclient *mailer.Client) http.HandlerFunc {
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

		// Generate Token
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub": email,
			"exp": time.Now().Add(24 * time.Hour).Unix(),
		})

		var bearer string
		var err error
		if bearer, err = token.SignedString([]byte(config.AppJwtSecret)); err != nil {
			http.Error(w, "Oops... Something went wrong (AE003)", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		_, err = mailclient.SendEmail(ctx, "Authentication", map[string]string{
			"bearer": bearer,
		}, mailer.EmailAddress{
			Email: email,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("No Problem"))
	}
}

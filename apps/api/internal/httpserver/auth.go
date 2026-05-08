package httpserver

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"paas-indonesia/apps/api/internal/store"
)

type authResponse struct {
	User         store.User `json:"user"`
	AccessToken  string     `json:"access_token"`
	TokenType    string     `json:"token_type"`
	ExpiresInSec int        `json:"expires_in"`
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
	Timezone string `json:"timezone"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type accessClaims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	req.Timezone = strings.TrimSpace(req.Timezone)

	if err := validateRegister(req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PASSWORD_HASH_FAILED", "Could not secure password", nil)
		return
	}

	user, err := s.store.CreateUser(r.Context(), req.Email, string(hash), req.FullName, req.Timezone)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "EMAIL_ALREADY_REGISTERED", "Email is already registered", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "USER_CREATE_FAILED", "Could not create user", nil)
		return
	}

	token, err := s.issueAccessToken(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_CREATE_FAILED", "Could not create access token", nil)
		return
	}

	writeData(w, http.StatusCreated, authResponse{
		User:         user,
		AccessToken:  token,
		TokenType:    "Bearer",
		ExpiresInSec: 900,
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password", nil)
		return
	}

	user, err := s.store.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password", nil)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password", nil)
		return
	}

	token, err := s.issueAccessToken(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TOKEN_CREATE_FAILED", "Could not create access token", nil)
		return
	}

	writeData(w, http.StatusOK, authResponse{
		User:         user,
		AccessToken:  token,
		TokenType:    "Bearer",
		ExpiresInSec: 900,
	})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	writeData(w, http.StatusOK, user)
}

func (s *Server) issueAccessToken(user store.User) (string, error) {
	now := time.Now()
	claims := accessClaims{
		UserID: user.ID,
		Email:  user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			Issuer:    "paas-indonesia-api",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(15 * time.Minute)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTSecret))
}

func validateRegister(req registerRequest) error {
	if !strings.Contains(req.Email, "@") || len(req.Email) > 255 {
		return errors.New("email must be valid")
	}
	if len(req.Password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len(req.FullName) < 2 || len(req.FullName) > 100 {
		return errors.New("full_name must be between 2 and 100 characters")
	}
	return nil
}

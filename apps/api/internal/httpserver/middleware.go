package httpserver

import (
	"context"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"paas-indonesia/apps/api/internal/store"
)

type contextKey string

const userContextKey contextKey = "user"

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if header == "" {
			writeError(w, http.StatusUnauthorized, "MISSING_TOKEN", "Authorization bearer token is required", nil)
			return
		}

		tokenValue, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || tokenValue == "" {
			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Authorization header must use Bearer token", nil)
			return
		}

		claims := &accessClaims{}
		token, err := jwt.ParseWithClaims(tokenValue, claims, func(token *jwt.Token) (any, error) {
			return []byte(s.cfg.JWTSecret), nil
		})
		if err != nil || !token.Valid || claims.UserID == "" {
			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Access token is invalid or expired", nil)
			return
		}

		user, err := s.store.GetUserByID(r.Context(), claims.UserID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "Access token user no longer exists", nil)
			return
		}

		ctx := context.WithValue(r.Context(), userContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func userFromRequest(r *http.Request) store.User {
	user, _ := r.Context().Value(userContextKey).(store.User)
	return user
}

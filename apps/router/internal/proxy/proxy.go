package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db *pgxpool.Pool
}

type instanceTarget struct {
	URL           string
	ContainerName string
}

func New(db *pgxpool.Pool) *Handler {
	return &Handler{db: db}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("/apps/{application_id}/", h.proxyApplication)
	mux.HandleFunc("/apps/{application_id}", h.proxyApplication)
	return withHeaders(mux)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.db.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": map[string]any{
				"code":    "DATABASE_UNAVAILABLE",
				"message": "Database is not ready",
			},
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"status": "ok",
			"time":   time.Now().UTC().Format(time.RFC3339),
		},
	})
}

func (h *Handler) proxyApplication(w http.ResponseWriter, r *http.Request) {
	applicationID := r.PathValue("application_id")
	if applicationID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{
				"code":    "APPLICATION_ID_REQUIRED",
				"message": "application_id is required",
			},
		})
		return
	}

	target, err := h.latestTarget(r.Context(), applicationID)
	if err != nil {
		status := http.StatusInternalServerError
		code := "ROUTE_LOOKUP_FAILED"
		message := "Could not route application"
		if errors.Is(err, pgx.ErrNoRows) {
			status = http.StatusNotFound
			code = "APPLICATION_ROUTE_NOT_FOUND"
			message = "No running instance found for application"
		}
		writeJSON(w, status, map[string]any{
			"error": map[string]any{
				"code":    code,
				"message": message,
			},
		})
		return
	}

	targetURL, err := url.Parse(target.URL)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": map[string]any{
				"code":    "INVALID_TARGET_URL",
				"message": "Application target URL is invalid",
			},
		})
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Path = stripAppPrefix(r.URL.Path, applicationID)
		req.URL.RawPath = ""
		req.Host = targetURL.Host
		req.Header.Set("X-PaaS-Application-ID", applicationID)
		req.Header.Set("X-PaaS-Container", target.ContainerName)
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": map[string]any{
				"code":    "UPSTREAM_UNAVAILABLE",
				"message": err.Error(),
			},
		})
	}
	proxy.ServeHTTP(w, r)
}

func (h *Handler) latestTarget(ctx context.Context, applicationID string) (instanceTarget, error) {
	row := h.db.QueryRow(ctx, `
		SELECT metadata->>'url', metadata->>'container_name'
		FROM application_instances
		WHERE application_id = $1 AND status = 'running'
		ORDER BY started_at DESC
		LIMIT 1
	`, applicationID)

	var target instanceTarget
	if err := row.Scan(&target.URL, &target.ContainerName); err != nil {
		return instanceTarget{}, err
	}
	if target.URL == "" {
		return instanceTarget{}, fmt.Errorf("running instance has no URL metadata")
	}
	return target, nil
}

func stripAppPrefix(path string, applicationID string) string {
	prefix := "/apps/" + applicationID
	stripped := strings.TrimPrefix(path, prefix)
	if stripped == "" {
		return "/"
	}
	if !strings.HasPrefix(stripped, "/") {
		return "/" + stripped
	}
	return stripped
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

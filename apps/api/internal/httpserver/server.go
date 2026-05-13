package httpserver

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"paas-indonesia/apps/api/internal/config"
	"paas-indonesia/apps/api/internal/store"
)

type Server struct {
	cfg   config.Config
	store *store.Store
	mux   *http.ServeMux
}

type envelope map[string]any

func New(cfg config.Config, st *store.Store) http.Handler {
	s := &Server{
		cfg:   cfg,
		store: st,
		mux:   http.NewServeMux(),
	}

	s.routes()
	return s.withCommonHeaders(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /readyz", s.ready)

	s.mux.HandleFunc("GET /v1", s.index)
	s.mux.HandleFunc("POST /v1/auth/register", s.register)
	s.mux.HandleFunc("POST /v1/auth/login", s.login)
	s.mux.HandleFunc("POST /v1/auth/refresh", s.notImplemented("auth.refresh"))
	s.mux.HandleFunc("POST /v1/auth/logout", s.notImplemented("auth.logout"))

	s.mux.Handle("GET /v1/users/me", s.requireAuth(http.HandlerFunc(s.me)))
	s.mux.Handle("GET /v1/projects", s.requireAuth(http.HandlerFunc(s.listProjects)))
	s.mux.Handle("POST /v1/projects", s.requireAuth(http.HandlerFunc(s.createProject)))
	s.mux.Handle("GET /v1/projects/{project_id}", s.requireAuth(http.HandlerFunc(s.getProject)))
	s.mux.Handle("PATCH /v1/projects/{project_id}", s.requireAuth(http.HandlerFunc(s.updateProject)))
	s.mux.Handle("DELETE /v1/projects/{project_id}", s.requireAuth(http.HandlerFunc(s.deleteProject)))

	s.mux.Handle("GET /v1/projects/{project_id}/applications", s.requireAuth(http.HandlerFunc(s.listApplications)))
	s.mux.Handle("POST /v1/projects/{project_id}/applications", s.requireAuth(http.HandlerFunc(s.createApplication)))
	s.mux.Handle("GET /v1/projects/{project_id}/applications/{application_id}", s.requireAuth(http.HandlerFunc(s.getApplication)))
	s.mux.Handle("PATCH /v1/projects/{project_id}/applications/{application_id}", s.requireAuth(http.HandlerFunc(s.updateApplication)))
	s.mux.Handle("DELETE /v1/projects/{project_id}/applications/{application_id}", s.requireAuth(http.HandlerFunc(s.deleteApplication)))

	s.mux.Handle("GET /v1/projects/{project_id}/deployments", s.requireAuth(http.HandlerFunc(s.listDeployments)))
	s.mux.Handle("POST /v1/projects/{project_id}/deployments", s.requireAuth(http.HandlerFunc(s.createDeployment)))
	s.mux.Handle("GET /v1/projects/{project_id}/deployments/{deployment_id}", s.requireAuth(http.HandlerFunc(s.getDeployment)))
	s.mux.Handle("GET /v1/projects/{project_id}/deployments/{deployment_id}/logs", s.requireAuth(http.HandlerFunc(s.listDeploymentLogs)))
	s.mux.Handle("GET /v1/projects/{project_id}/deployments/{deployment_id}/events", s.requireAuth(http.HandlerFunc(s.streamDeploymentEvents)))

	s.mux.Handle("POST /v1/projects/{project_id}/source-detections", s.requireAuth(http.HandlerFunc(s.createSourceDetection)))

	s.mux.Handle("GET /v1/projects/{project_id}/domains", s.requireAuth(http.HandlerFunc(s.listDomains)))
	s.mux.Handle("POST /v1/projects/{project_id}/domains", s.requireAuth(http.HandlerFunc(s.createDomain)))
	s.mux.Handle("POST /v1/projects/{project_id}/domains/{domain_id}/verify", s.requireAuth(http.HandlerFunc(s.verifyDomain)))
	s.mux.Handle("DELETE /v1/projects/{project_id}/domains/{domain_id}", s.requireAuth(http.HandlerFunc(s.deleteDomain)))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{
		"data": envelope{
			"status": "ok",
			"time":   time.Now().UTC().Format(time.RFC3339),
		},
	})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Database is not ready", nil)
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": envelope{
			"status": "ready",
		},
	})
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{
		"data": envelope{
			"name":    "PaaS Indonesia API",
			"version": "v1",
			"modules": []string{
				"auth",
				"users",
				"projects",
				"applications",
				"deployments",
				"domains",
				"billing",
				"ai",
			},
		},
	})
}

func (s *Server) notImplemented(operation string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotImplemented, envelope{
			"error": envelope{
				"code":    "NOT_IMPLEMENTED",
				"message": "Endpoint is registered but not implemented yet",
				"details": []envelope{
					{"operation": operation},
				},
			},
		})
	}
}

func (s *Server) withCommonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/v1") {
			w.Header().Set("Cache-Control", "no-store")
		}

		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

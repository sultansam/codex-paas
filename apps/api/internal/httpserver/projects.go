package httpserver

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"paas-indonesia/apps/api/internal/store"
)

type createProjectRequest struct {
	Name               string  `json:"name"`
	Description        *string `json:"description"`
	GitURL             *string `json:"git_url"`
	DefaultBranch      string  `json:"default_branch"`
	DeploymentStrategy string  `json:"deployment_strategy"`
	IsPublic           bool    `json:"is_public"`
}

type updateProjectRequest struct {
	Name               *string `json:"name"`
	Description        *string `json:"description"`
	GitURL             *string `json:"git_url"`
	DefaultBranch      *string `json:"default_branch"`
	DeploymentStrategy *string `json:"deployment_strategy"`
	IsPublic           *bool   `json:"is_public"`
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	limit := parseLimit(r, 20, 100)

	projects, err := s.store.ListProjects(r.Context(), user.ID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "PROJECTS_LIST_FAILED", "Could not list projects", nil)
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": projects,
		"pagination": envelope{
			"limit":       limit,
			"has_more":    false,
			"next_cursor": nil,
		},
	})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)

	var req createProjectRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.normalize()

	if err := validateProject(req.Name, req.DefaultBranch, req.DeploymentStrategy); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	project, err := s.store.CreateProject(r.Context(), store.CreateProjectParams{
		OwnerID:            user.ID,
		Name:               req.Name,
		Description:        req.Description,
		GitURL:             req.GitURL,
		DefaultBranch:      req.DefaultBranch,
		DeploymentStrategy: req.DeploymentStrategy,
		IsPublic:           req.IsPublic,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "PROJECT_ALREADY_EXISTS", "Project name already exists", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "PROJECT_CREATE_FAILED", "Could not create project", nil)
		return
	}

	writeData(w, http.StatusCreated, project)
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")

	project, err := s.store.GetProject(r.Context(), user.ID, projectID)
	if err != nil {
		writeProjectError(w, err)
		return
	}

	writeData(w, http.StatusOK, project)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")

	var req updateProjectRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.normalize()

	if req.Name != nil || req.DefaultBranch != nil || req.DeploymentStrategy != nil {
		name := ""
		branch := ""
		strategy := ""
		if req.Name != nil {
			name = *req.Name
		}
		if req.DefaultBranch != nil {
			branch = *req.DefaultBranch
		}
		if req.DeploymentStrategy != nil {
			strategy = *req.DeploymentStrategy
		}
		if err := validateOptionalProject(name, branch, strategy); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
	}

	project, err := s.store.UpdateProject(r.Context(), store.UpdateProjectParams{
		ID:                 projectID,
		OwnerID:            user.ID,
		Name:               req.Name,
		Description:        req.Description,
		GitURL:             req.GitURL,
		DefaultBranch:      req.DefaultBranch,
		DeploymentStrategy: req.DeploymentStrategy,
		IsPublic:           req.IsPublic,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusConflict, "PROJECT_ALREADY_EXISTS", "Project name already exists", nil)
			return
		}
		writeProjectError(w, err)
		return
	}

	writeData(w, http.StatusOK, project)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")

	if err := s.store.DeleteProject(r.Context(), user.ID, projectID); err != nil {
		writeProjectError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (req *createProjectRequest) normalize() {
	req.Name = strings.TrimSpace(req.Name)
	req.DefaultBranch = strings.TrimSpace(req.DefaultBranch)
	req.DeploymentStrategy = strings.TrimSpace(req.DeploymentStrategy)
	if req.DefaultBranch == "" {
		req.DefaultBranch = "main"
	}
	if req.DeploymentStrategy == "" {
		req.DeploymentStrategy = "rolling"
	}
	req.Description = trimStringPtr(req.Description)
	req.GitURL = trimStringPtr(req.GitURL)
}

func (req *updateProjectRequest) normalize() {
	req.Name = trimStringPtr(req.Name)
	req.Description = trimStringPtr(req.Description)
	req.GitURL = trimStringPtr(req.GitURL)
	req.DefaultBranch = trimStringPtr(req.DefaultBranch)
	req.DeploymentStrategy = trimStringPtr(req.DeploymentStrategy)
}

func validateProject(name, defaultBranch, strategy string) error {
	if len(name) < 1 || len(name) > 100 {
		return errors.New("name must be between 1 and 100 characters")
	}
	if len(defaultBranch) < 1 || len(defaultBranch) > 100 {
		return errors.New("default_branch must be between 1 and 100 characters")
	}
	if !validDeploymentStrategy(strategy) {
		return errors.New("deployment_strategy must be rolling, blue_green, or canary")
	}
	return nil
}

func validateOptionalProject(name, defaultBranch, strategy string) error {
	if name != "" && (len(name) < 1 || len(name) > 100) {
		return errors.New("name must be between 1 and 100 characters")
	}
	if defaultBranch != "" && len(defaultBranch) > 100 {
		return errors.New("default_branch must be between 1 and 100 characters")
	}
	if strategy != "" && !validDeploymentStrategy(strategy) {
		return errors.New("deployment_strategy must be rolling, blue_green, or canary")
	}
	return nil
}

func validDeploymentStrategy(strategy string) bool {
	switch strategy {
	case "rolling", "blue_green", "canary":
		return true
	default:
		return false
	}
}

func trimStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

func parseLimit(r *http.Request, fallback, max int) int {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return fallback
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 {
		return fallback
	}
	if limit > max {
		return max
	}
	return limit
}

func writeProjectError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", "Project was not found", nil)
		return
	}
	writeError(w, http.StatusInternalServerError, "PROJECT_OPERATION_FAILED", "Project operation failed", nil)
}

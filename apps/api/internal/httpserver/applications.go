package httpserver

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"paas-indonesia/apps/api/internal/store"
)

type createApplicationRequest struct {
	Name                string           `json:"name"`
	Runtime             string           `json:"runtime"`
	BuildCommand        *string          `json:"build_command"`
	StartCommand        *string          `json:"start_command"`
	HealthCheckPath     string           `json:"health_check_path"`
	HealthCheckInterval int              `json:"health_check_interval"`
	HealthCheckTimeout  int              `json:"health_check_timeout"`
	ScalingConfig       map[string]any   `json:"scaling_config"`
	Environment         map[string]any   `json:"environment"`
	Ports               []map[string]any `json:"ports"`
}

type updateApplicationRequest struct {
	Name                *string          `json:"name"`
	Runtime             *string          `json:"runtime"`
	BuildCommand        *string          `json:"build_command"`
	StartCommand        *string          `json:"start_command"`
	HealthCheckPath     *string          `json:"health_check_path"`
	HealthCheckInterval *int             `json:"health_check_interval"`
	HealthCheckTimeout  *int             `json:"health_check_timeout"`
	ScalingConfig       map[string]any   `json:"scaling_config"`
	Environment         map[string]any   `json:"environment"`
	Ports               []map[string]any `json:"ports"`
}

func (s *Server) listApplications(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	limit := parseLimit(r, 20, 100)

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	applications, err := s.store.ListApplications(r.Context(), projectID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "APPLICATIONS_LIST_FAILED", "Could not list applications", nil)
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": applications,
		"pagination": envelope{
			"limit":       limit,
			"has_more":    false,
			"next_cursor": nil,
		},
	})
}

func (s *Server) createApplication(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	var req createApplicationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.normalize()

	if err := validateCreateApplication(req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	application, err := s.store.CreateApplication(r.Context(), store.CreateApplicationParams{
		ProjectID:           projectID,
		Name:                req.Name,
		Runtime:             req.Runtime,
		BuildCommand:        req.BuildCommand,
		StartCommand:        req.StartCommand,
		HealthCheckPath:     req.HealthCheckPath,
		HealthCheckInterval: req.HealthCheckInterval,
		HealthCheckTimeout:  req.HealthCheckTimeout,
		ScalingConfig:       req.ScalingConfig,
		Environment:         req.Environment,
		Ports:               req.Ports,
	})
	if err != nil {
		writeApplicationCreateError(w, err)
		return
	}

	writeData(w, http.StatusCreated, application)
}

func (s *Server) getApplication(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	applicationID := r.PathValue("application_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	application, err := s.store.GetApplication(r.Context(), projectID, applicationID)
	if err != nil {
		writeApplicationError(w, err)
		return
	}

	writeData(w, http.StatusOK, application)
}

func (s *Server) updateApplication(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	applicationID := r.PathValue("application_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	var req updateApplicationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.normalize()

	if err := validateUpdateApplication(req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	application, err := s.store.UpdateApplication(r.Context(), store.UpdateApplicationParams{
		ID:                  applicationID,
		ProjectID:           projectID,
		Name:                req.Name,
		Runtime:             req.Runtime,
		BuildCommand:        req.BuildCommand,
		StartCommand:        req.StartCommand,
		HealthCheckPath:     req.HealthCheckPath,
		HealthCheckInterval: req.HealthCheckInterval,
		HealthCheckTimeout:  req.HealthCheckTimeout,
		ScalingConfig:       req.ScalingConfig,
		Environment:         req.Environment,
		Ports:               req.Ports,
	})
	if err != nil {
		writeApplicationUpdateError(w, err)
		return
	}

	writeData(w, http.StatusOK, application)
}

func (s *Server) deleteApplication(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	applicationID := r.PathValue("application_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	if err := s.store.DeleteApplication(r.Context(), projectID, applicationID); err != nil {
		writeApplicationError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ensureProjectAccess(w http.ResponseWriter, r *http.Request, ownerID, projectID string) bool {
	if _, err := s.store.GetProject(r.Context(), ownerID, projectID); err != nil {
		writeProjectError(w, err)
		return false
	}
	return true
}

func (req *createApplicationRequest) normalize() {
	req.Name = strings.TrimSpace(req.Name)
	req.Runtime = strings.TrimSpace(strings.ToLower(req.Runtime))
	req.HealthCheckPath = strings.TrimSpace(req.HealthCheckPath)
	req.BuildCommand = trimStringPtr(req.BuildCommand)
	req.StartCommand = trimStringPtr(req.StartCommand)
}

func (req *updateApplicationRequest) normalize() {
	req.Name = trimStringPtr(req.Name)
	if req.Runtime != nil {
		runtime := strings.TrimSpace(strings.ToLower(*req.Runtime))
		req.Runtime = &runtime
	}
	req.BuildCommand = trimStringPtr(req.BuildCommand)
	req.StartCommand = trimStringPtr(req.StartCommand)
	req.HealthCheckPath = trimStringPtr(req.HealthCheckPath)
}

func validateCreateApplication(req createApplicationRequest) error {
	if err := validateApplicationName(req.Name); err != nil {
		return err
	}
	if !validRuntime(req.Runtime) {
		return errors.New("runtime must be node, python, go, rust, static, docker, java, ruby, or php")
	}
	if err := validateHealthCheck(req.HealthCheckPath, req.HealthCheckInterval, req.HealthCheckTimeout); err != nil {
		return err
	}
	return validatePorts(req.Ports)
}

func validateUpdateApplication(req updateApplicationRequest) error {
	if req.Name != nil {
		if err := validateApplicationName(*req.Name); err != nil {
			return err
		}
	}
	if req.Runtime != nil && !validRuntime(*req.Runtime) {
		return errors.New("runtime must be node, python, go, rust, static, docker, java, ruby, or php")
	}

	path := ""
	interval := 0
	timeout := 0
	if req.HealthCheckPath != nil {
		path = *req.HealthCheckPath
	}
	if req.HealthCheckInterval != nil {
		interval = *req.HealthCheckInterval
	}
	if req.HealthCheckTimeout != nil {
		timeout = *req.HealthCheckTimeout
	}
	if err := validateOptionalHealthCheck(path, interval, timeout); err != nil {
		return err
	}

	return validatePorts(req.Ports)
}

func validateApplicationName(name string) error {
	if len(name) < 1 || len(name) > 50 {
		return errors.New("name must be between 1 and 50 characters")
	}
	return nil
}

func validRuntime(runtime string) bool {
	switch runtime {
	case "node", "python", "go", "rust", "static", "docker", "java", "ruby", "php":
		return true
	default:
		return false
	}
}

func validateHealthCheck(path string, interval, timeout int) error {
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		return errors.New("health_check_path must start with /")
	}
	if interval != 0 && (interval < 5 || interval > 300) {
		return errors.New("health_check_interval must be between 5 and 300 seconds")
	}
	if timeout != 0 && (timeout < 1 || timeout > 60) {
		return errors.New("health_check_timeout must be between 1 and 60 seconds")
	}
	return nil
}

func validateOptionalHealthCheck(path string, interval, timeout int) error {
	if path != "" && !strings.HasPrefix(path, "/") {
		return errors.New("health_check_path must start with /")
	}
	if interval != 0 && (interval < 5 || interval > 300) {
		return errors.New("health_check_interval must be between 5 and 300 seconds")
	}
	if timeout != 0 && (timeout < 1 || timeout > 60) {
		return errors.New("health_check_timeout must be between 1 and 60 seconds")
	}
	return nil
}

func validatePorts(ports []map[string]any) error {
	if ports == nil {
		return nil
	}
	if len(ports) == 0 {
		return errors.New("ports must contain at least one port mapping")
	}
	if len(ports) > 8 {
		return errors.New("ports can contain at most 8 port mappings")
	}
	return nil
}

func writeApplicationCreateError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		writeError(w, http.StatusConflict, "APPLICATION_ALREADY_EXISTS", "Application name already exists in this project", nil)
		return
	}
	writeApplicationError(w, err)
}

func writeApplicationUpdateError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		writeError(w, http.StatusConflict, "APPLICATION_ALREADY_EXISTS", "Application name already exists in this project", nil)
		return
	}
	writeApplicationError(w, err)
}

func writeApplicationError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "APPLICATION_NOT_FOUND", "Application was not found", nil)
		return
	}
	writeError(w, http.StatusInternalServerError, "APPLICATION_OPERATION_FAILED", "Application operation failed", nil)
}

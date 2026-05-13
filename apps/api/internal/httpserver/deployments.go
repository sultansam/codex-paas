package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"paas-indonesia/apps/api/internal/store"
)

type createDeploymentRequest struct {
	ApplicationID    string         `json:"application_id"`
	Branch           *string        `json:"branch"`
	CommitSHA        *string        `json:"commit_sha"`
	CommitMessage    *string        `json:"commit_message"`
	SourcePath       *string        `json:"source_path"`
	GitURL           *string        `json:"git_url"`
	Environment      map[string]any `json:"environment_overrides"`
	BuildOverrides   map[string]any `json:"build_overrides"`
	DeploymentReason *string        `json:"deployment_reason"`
}

func (s *Server) listDeployments(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	limit := parseLimit(r, 20, 100)

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	deployments, err := s.store.ListDeployments(r.Context(), projectID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DEPLOYMENTS_LIST_FAILED", "Could not list deployments", nil)
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": deployments,
		"pagination": envelope{
			"limit":       limit,
			"has_more":    false,
			"next_cursor": nil,
		},
	})
}

func (s *Server) createDeployment(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")

	project, err := s.store.GetProject(r.Context(), user.ID, projectID)
	if err != nil {
		writeProjectError(w, err)
		return
	}

	var req createDeploymentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.normalize()

	if err := validateCreateDeployment(req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	application, err := s.store.GetApplication(r.Context(), projectID, req.ApplicationID)
	if err != nil {
		writeApplicationError(w, err)
		return
	}

	metadata := map[string]any{
		"application_name": application.Name,
	}
	if req.Environment != nil {
		metadata["environment_overrides"] = req.Environment
	}
	if req.BuildOverrides != nil {
		metadata["build_overrides"] = req.BuildOverrides
	}
	if req.DeploymentReason != nil {
		metadata["deployment_reason"] = *req.DeploymentReason
	}
	if req.SourcePath != nil {
		metadata["source_path"] = *req.SourcePath
		metadata["execution_mode"] = "docker_local"
	}
	if req.GitURL != nil {
		metadata["git_url"] = *req.GitURL
		metadata["execution_mode"] = "git"
	} else if req.SourcePath == nil && project.GitURL != nil && *project.GitURL != "" {
		metadata["git_url"] = *project.GitURL
		metadata["execution_mode"] = "git"
	}

	details, err := s.store.CreateDeployment(r.Context(), store.CreateDeploymentParams{
		ProjectID:        projectID,
		ApplicationID:    req.ApplicationID,
		Branch:           req.Branch,
		GitCommitSHA:     req.CommitSHA,
		GitCommitMessage: req.CommitMessage,
		TriggeredBy:      user.ID,
		TriggerType:      "manual",
		Metadata:         metadata,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DEPLOYMENT_CREATE_FAILED", "Could not create deployment", nil)
		return
	}

	writeData(w, http.StatusAccepted, details)
}

func (s *Server) getDeployment(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	deploymentID := r.PathValue("deployment_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	details, err := s.store.GetDeploymentDetails(r.Context(), projectID, deploymentID)
	if err != nil {
		writeDeploymentError(w, err)
		return
	}

	writeData(w, http.StatusOK, details)
}

func (s *Server) listDeploymentLogs(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	deploymentID := r.PathValue("deployment_id")
	limit := parseLimit(r, 100, 1000)
	afterID := parseInt64Query(r, "after_id", 0)

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	details, err := s.store.GetDeploymentDetails(r.Context(), projectID, deploymentID)
	if err != nil {
		writeDeploymentError(w, err)
		return
	}

	logs, err := s.store.ListDeploymentLogs(r.Context(), deploymentID, afterID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "DEPLOYMENT_LOGS_LIST_FAILED", "Could not list deployment logs", nil)
		return
	}

	var lastID int64
	if len(logs) > 0 {
		lastID = logs[len(logs)-1].ID
	} else {
		lastID = afterID
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": envelope{
			"deployment": details.Deployment,
			"steps":      details.Steps,
			"logs":       logs,
			"last_id":    lastID,
			"terminal":   isTerminalDeploymentStatus(details.Deployment.Status),
		},
		"pagination": envelope{
			"limit":       limit,
			"has_more":    false,
			"next_cursor": nil,
		},
	})
}

func (s *Server) streamDeploymentEvents(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")
	deploymentID := r.PathValue("deployment_id")
	afterID := parseInt64Query(r, "after_id", 0)

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "STREAM_UNSUPPORTED", "Streaming is not supported", nil)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			details, err := s.store.GetDeploymentDetails(r.Context(), projectID, deploymentID)
			if err != nil {
				writeSSE(w, "error", envelope{"message": err.Error()})
				flusher.Flush()
				return
			}

			logs, err := s.store.ListDeploymentLogs(r.Context(), deploymentID, afterID, 100)
			if err != nil {
				writeSSE(w, "error", envelope{"message": err.Error()})
				flusher.Flush()
				return
			}

			writeSSE(w, "status", envelope{
				"deployment": details.Deployment,
				"steps":      details.Steps,
				"terminal":   isTerminalDeploymentStatus(details.Deployment.Status),
			})

			for _, logEntry := range logs {
				afterID = logEntry.ID
				writeSSE(w, "log", logEntry)
			}

			flusher.Flush()

			if isTerminalDeploymentStatus(details.Deployment.Status) {
				writeSSE(w, "done", envelope{"last_id": afterID})
				flusher.Flush()
				return
			}
		}
	}
}

func (req *createDeploymentRequest) normalize() {
	req.ApplicationID = strings.TrimSpace(req.ApplicationID)
	req.Branch = trimStringPtr(req.Branch)
	req.CommitSHA = trimStringPtr(req.CommitSHA)
	req.CommitMessage = trimStringPtr(req.CommitMessage)
	req.SourcePath = trimStringPtr(req.SourcePath)
	req.GitURL = trimStringPtr(req.GitURL)
	req.DeploymentReason = trimStringPtr(req.DeploymentReason)
}

func validateCreateDeployment(req createDeploymentRequest) error {
	if req.ApplicationID == "" {
		return errors.New("application_id is required")
	}
	if req.Branch != nil && len(*req.Branch) > 100 {
		return errors.New("branch must be at most 100 characters")
	}
	if req.CommitSHA != nil && len(*req.CommitSHA) > 64 {
		return errors.New("commit_sha must be at most 64 characters")
	}
	if req.CommitMessage != nil && len(*req.CommitMessage) > 500 {
		return errors.New("commit_message must be at most 500 characters")
	}
	if req.SourcePath != nil && len(*req.SourcePath) > 500 {
		return errors.New("source_path must be at most 500 characters")
	}
	if req.SourcePath != nil && req.GitURL != nil {
		return errors.New("only one of source_path or git_url can be provided")
	}
	if req.GitURL != nil {
		if len(*req.GitURL) > 500 {
			return errors.New("git_url must be at most 500 characters")
		}
		if !isPublicGitURL(*req.GitURL) {
			return errors.New("git_url must be a public http(s) URL")
		}
	}
	return nil
}

func writeDeploymentError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "DEPLOYMENT_NOT_FOUND", "Deployment was not found", nil)
		return
	}
	writeError(w, http.StatusInternalServerError, "DEPLOYMENT_OPERATION_FAILED", "Deployment operation failed", nil)
}

func parseInt64Query(r *http.Request, key string, fallback int64) int64 {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

func isTerminalDeploymentStatus(status string) bool {
	switch status {
	case "success", "failed", "rolled_back", "cancelled":
		return true
	default:
		return false
	}
}

func writeSSE(w http.ResponseWriter, event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\n", event)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
}

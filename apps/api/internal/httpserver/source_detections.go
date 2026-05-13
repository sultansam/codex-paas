package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"paas-indonesia/apps/api/internal/store"
	"paas-indonesia/packages/detection"
)

type createSourceDetectionRequest struct {
	ApplicationID *string `json:"application_id"`
	SourcePath    *string `json:"source_path"`
	GitURL        *string `json:"git_url"`
	Branch        *string `json:"branch"`
}

func (s *Server) createSourceDetection(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	projectID := r.PathValue("project_id")

	if !s.ensureProjectAccess(w, r, user.ID, projectID) {
		return
	}

	var req createSourceDetectionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.normalize()

	if err := validateCreateSourceDetection(req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	if req.ApplicationID != nil {
		if _, err := s.store.GetApplication(r.Context(), projectID, *req.ApplicationID); err != nil {
			writeApplicationError(w, err)
			return
		}
	}

	sourceDir, sourceType, sourceRef, cleanup, err := s.prepareDetectionSource(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "SOURCE_PREPARE_FAILED", err.Error(), nil)
		return
	}
	defer cleanup()

	result, err := detection.Detect(sourceDir)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "SOURCE_DETECTION_FAILED", err.Error(), nil)
		return
	}

	record, err := s.store.CreateSourceDetection(r.Context(), sourceDetectionParams(projectID, req.ApplicationID, nil, sourceType, sourceRef, req.Branch, result))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SOURCE_DETECTION_STORE_FAILED", "Could not store source detection", nil)
		return
	}

	writeData(w, http.StatusCreated, record)
}

func (req *createSourceDetectionRequest) normalize() {
	req.ApplicationID = trimStringPtr(req.ApplicationID)
	req.SourcePath = trimStringPtr(req.SourcePath)
	req.GitURL = trimStringPtr(req.GitURL)
	req.Branch = trimStringPtr(req.Branch)
}

func validateCreateSourceDetection(req createSourceDetectionRequest) error {
	hasSourcePath := req.SourcePath != nil && *req.SourcePath != ""
	hasGitURL := req.GitURL != nil && *req.GitURL != ""
	if hasSourcePath == hasGitURL {
		return errors.New("exactly one of source_path or git_url is required")
	}
	if req.SourcePath != nil && len(*req.SourcePath) > 500 {
		return errors.New("source_path must be at most 500 characters")
	}
	if req.GitURL != nil {
		if len(*req.GitURL) > 500 {
			return errors.New("git_url must be at most 500 characters")
		}
		if !isPublicGitURL(*req.GitURL) {
			return errors.New("git_url must be a public http(s) URL")
		}
	}
	if req.Branch != nil && len(*req.Branch) > 100 {
		return errors.New("branch must be at most 100 characters")
	}
	return nil
}

func (s *Server) prepareDetectionSource(ctx context.Context, req createSourceDetectionRequest) (string, string, string, func(), error) {
	if req.SourcePath != nil {
		sourceDir, err := s.resolveWorkspaceSourcePath(*req.SourcePath)
		if err != nil {
			return "", "", "", noopCleanup, err
		}
		return sourceDir, "local_path", *req.SourcePath, noopCleanup, nil
	}

	tempDir, err := os.MkdirTemp("", "paas-source-detection-*")
	if err != nil {
		return "", "", "", noopCleanup, err
	}
	cleanup := func() { _ = os.RemoveAll(tempDir) }

	args := []string{"clone", "--depth", "1", "--single-branch"}
	if req.Branch != nil && *req.Branch != "" {
		args = append(args, "--branch", *req.Branch)
	}
	args = append(args, *req.GitURL, tempDir)
	cmd := exec.CommandContext(ctx, "git", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		cleanup()
		return "", "", "", noopCleanup, fmt.Errorf("git clone failed: %s", strings.TrimSpace(string(output)))
	}
	return tempDir, "git", *req.GitURL, cleanup, nil
}

func (s *Server) resolveWorkspaceSourcePath(sourcePath string) (string, error) {
	root, err := filepath.Abs(s.cfg.WorkspaceRoot)
	if err != nil {
		return "", err
	}
	candidate := sourcePath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, sourcePath)
	}
	candidate, err = filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("source_path must be inside workspace root")
	}
	info, err := os.Stat(candidate)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("source_path must point to a directory")
	}
	return candidate, nil
}

func sourceDetectionParams(projectID string, applicationID, deploymentID *string, sourceType, sourceRef string, branch *string, result detection.Result) store.CreateSourceDetectionParams {
	return store.CreateSourceDetectionParams{
		ProjectID:       projectID,
		ApplicationID:   applicationID,
		DeploymentID:    deploymentID,
		SourceType:      sourceType,
		SourceRef:       sourceRef,
		Branch:          branch,
		Runtime:         result.Runtime,
		Framework:       result.Framework,
		PackageManager:  optionalString(result.PackageManager),
		BuildStrategy:   result.BuildStrategy,
		InstallCommand:  optionalString(result.InstallCommand),
		BuildCommand:    optionalString(result.BuildCommand),
		StartCommand:    optionalString(result.StartCommand),
		OutputDirectory: optionalString(result.OutputDirectory),
		InternalPort:    result.InternalPort,
		HealthCheckPath: result.HealthCheckPath,
		Confidence:      result.Confidence,
		Reasons:         result.Reasons,
		Metadata:        result.Metadata,
	}
}

func optionalString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func isPublicGitURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	if parsed.Host == "" || parsed.User != nil {
		return false
	}
	return true
}

func noopCleanup() {}

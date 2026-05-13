package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type SourceDetection struct {
	ID              string         `json:"id"`
	ProjectID       string         `json:"project_id"`
	ApplicationID   *string        `json:"application_id"`
	DeploymentID    *string        `json:"deployment_id"`
	SourceType      string         `json:"source_type"`
	SourceRef       string         `json:"source_ref"`
	Branch          *string        `json:"branch"`
	Runtime         string         `json:"runtime"`
	Framework       string         `json:"framework"`
	PackageManager  *string        `json:"package_manager"`
	BuildStrategy   string         `json:"build_strategy"`
	InstallCommand  *string        `json:"install_command"`
	BuildCommand    *string        `json:"build_command"`
	StartCommand    *string        `json:"start_command"`
	OutputDirectory *string        `json:"output_directory"`
	InternalPort    int            `json:"internal_port"`
	HealthCheckPath string         `json:"health_check_path"`
	Confidence      int            `json:"confidence"`
	Reasons         []string       `json:"reasons"`
	Metadata        map[string]any `json:"metadata"`
	CreatedAt       time.Time      `json:"created_at"`
}

type CreateSourceDetectionParams struct {
	ProjectID       string
	ApplicationID   *string
	DeploymentID    *string
	SourceType      string
	SourceRef       string
	Branch          *string
	Runtime         string
	Framework       string
	PackageManager  *string
	BuildStrategy   string
	InstallCommand  *string
	BuildCommand    *string
	StartCommand    *string
	OutputDirectory *string
	InternalPort    int
	HealthCheckPath string
	Confidence      int
	Reasons         []string
	Metadata        map[string]any
}

func (s *Store) CreateSourceDetection(ctx context.Context, params CreateSourceDetectionParams) (SourceDetection, error) {
	if params.HealthCheckPath == "" {
		params.HealthCheckPath = "/"
	}
	if params.Reasons == nil {
		params.Reasons = []string{}
	}
	if params.Metadata == nil {
		params.Metadata = map[string]any{}
	}

	row := s.db.QueryRow(ctx, `
		INSERT INTO source_detections (
			project_id, application_id, deployment_id, source_type, source_ref, branch,
			runtime, framework, package_manager, build_strategy, install_command,
			build_command, start_command, output_directory, internal_port, health_check_path,
			confidence, reasons, metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		RETURNING id, project_id, application_id, deployment_id, source_type, source_ref, branch,
			runtime, framework, package_manager, build_strategy, install_command, build_command,
			start_command, output_directory, internal_port, health_check_path, confidence, reasons,
			metadata, created_at
	`, params.ProjectID, params.ApplicationID, params.DeploymentID, params.SourceType, params.SourceRef,
		params.Branch, params.Runtime, params.Framework, params.PackageManager, params.BuildStrategy,
		params.InstallCommand, params.BuildCommand, params.StartCommand, params.OutputDirectory,
		params.InternalPort, params.HealthCheckPath, params.Confidence, params.Reasons, params.Metadata)

	return scanSourceDetection(row)
}

func scanSourceDetection(row pgx.Row) (SourceDetection, error) {
	var detection SourceDetection
	err := row.Scan(
		&detection.ID,
		&detection.ProjectID,
		&detection.ApplicationID,
		&detection.DeploymentID,
		&detection.SourceType,
		&detection.SourceRef,
		&detection.Branch,
		&detection.Runtime,
		&detection.Framework,
		&detection.PackageManager,
		&detection.BuildStrategy,
		&detection.InstallCommand,
		&detection.BuildCommand,
		&detection.StartCommand,
		&detection.OutputDirectory,
		&detection.InternalPort,
		&detection.HealthCheckPath,
		&detection.Confidence,
		&detection.Reasons,
		&detection.Metadata,
		&detection.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return SourceDetection{}, ErrNotFound
	}
	return detection, err
}

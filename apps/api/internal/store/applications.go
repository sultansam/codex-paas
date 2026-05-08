package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Application struct {
	ID                  string           `json:"id"`
	ProjectID           string           `json:"project_id"`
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
	Status              string           `json:"status"`
	CurrentVersion      *string          `json:"current_version"`
	DeployedAt          *time.Time       `json:"deployed_at"`
	CreatedAt           time.Time        `json:"created_at"`
	UpdatedAt           time.Time        `json:"updated_at"`
	DeletedAt           *time.Time       `json:"-"`
}

type CreateApplicationParams struct {
	ProjectID           string
	Name                string
	Runtime             string
	BuildCommand        *string
	StartCommand        *string
	HealthCheckPath     string
	HealthCheckInterval int
	HealthCheckTimeout  int
	ScalingConfig       map[string]any
	Environment         map[string]any
	Ports               []map[string]any
}

type UpdateApplicationParams struct {
	ID                  string
	ProjectID           string
	Name                *string
	Runtime             *string
	BuildCommand        *string
	StartCommand        *string
	HealthCheckPath     *string
	HealthCheckInterval *int
	HealthCheckTimeout  *int
	ScalingConfig       map[string]any
	Environment         map[string]any
	Ports               []map[string]any
}

func (s *Store) ListApplications(ctx context.Context, projectID string, limit int) ([]Application, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, project_id, name, runtime, build_command, start_command, health_check_path,
			health_check_interval, health_check_timeout, scaling_config, environment, ports,
			status, current_version, deployed_at, created_at, updated_at, deleted_at
		FROM applications
		WHERE project_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC
		LIMIT $2
	`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applications := make([]Application, 0)
	for rows.Next() {
		application, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		applications = append(applications, application)
	}

	return applications, rows.Err()
}

func (s *Store) CreateApplication(ctx context.Context, params CreateApplicationParams) (Application, error) {
	normalizeCreateApplicationDefaults(&params)

	row := s.db.QueryRow(ctx, `
		INSERT INTO applications (
			project_id, name, runtime, build_command, start_command, health_check_path,
			health_check_interval, health_check_timeout, scaling_config, environment, ports
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, project_id, name, runtime, build_command, start_command, health_check_path,
			health_check_interval, health_check_timeout, scaling_config, environment, ports,
			status, current_version, deployed_at, created_at, updated_at, deleted_at
	`, params.ProjectID, params.Name, params.Runtime, params.BuildCommand, params.StartCommand, params.HealthCheckPath,
		params.HealthCheckInterval, params.HealthCheckTimeout, params.ScalingConfig, params.Environment, params.Ports)

	return scanApplication(row)
}

func (s *Store) GetApplication(ctx context.Context, projectID, applicationID string) (Application, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, project_id, name, runtime, build_command, start_command, health_check_path,
			health_check_interval, health_check_timeout, scaling_config, environment, ports,
			status, current_version, deployed_at, created_at, updated_at, deleted_at
		FROM applications
		WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL
	`, applicationID, projectID)

	return scanApplication(row)
}

func (s *Store) UpdateApplication(ctx context.Context, params UpdateApplicationParams) (Application, error) {
	current, err := s.GetApplication(ctx, params.ProjectID, params.ID)
	if err != nil {
		return Application{}, err
	}

	if params.Name != nil {
		current.Name = *params.Name
	}
	if params.Runtime != nil {
		current.Runtime = *params.Runtime
	}
	if params.BuildCommand != nil {
		current.BuildCommand = params.BuildCommand
	}
	if params.StartCommand != nil {
		current.StartCommand = params.StartCommand
	}
	if params.HealthCheckPath != nil {
		current.HealthCheckPath = *params.HealthCheckPath
	}
	if params.HealthCheckInterval != nil {
		current.HealthCheckInterval = *params.HealthCheckInterval
	}
	if params.HealthCheckTimeout != nil {
		current.HealthCheckTimeout = *params.HealthCheckTimeout
	}
	if params.ScalingConfig != nil {
		current.ScalingConfig = params.ScalingConfig
	}
	if params.Environment != nil {
		current.Environment = params.Environment
	}
	if params.Ports != nil {
		current.Ports = params.Ports
	}

	row := s.db.QueryRow(ctx, `
		UPDATE applications
		SET name = $3,
			runtime = $4,
			build_command = $5,
			start_command = $6,
			health_check_path = $7,
			health_check_interval = $8,
			health_check_timeout = $9,
			scaling_config = $10,
			environment = $11,
			ports = $12
		WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL
		RETURNING id, project_id, name, runtime, build_command, start_command, health_check_path,
			health_check_interval, health_check_timeout, scaling_config, environment, ports,
			status, current_version, deployed_at, created_at, updated_at, deleted_at
	`, params.ID, params.ProjectID, current.Name, current.Runtime, current.BuildCommand, current.StartCommand,
		current.HealthCheckPath, current.HealthCheckInterval, current.HealthCheckTimeout, current.ScalingConfig,
		current.Environment, current.Ports)

	return scanApplication(row)
}

func (s *Store) DeleteApplication(ctx context.Context, projectID, applicationID string) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE applications
		SET deleted_at = NOW()
		WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL
	`, applicationID, projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func normalizeCreateApplicationDefaults(params *CreateApplicationParams) {
	if params.HealthCheckPath == "" {
		params.HealthCheckPath = "/"
	}
	if params.HealthCheckInterval == 0 {
		params.HealthCheckInterval = 30
	}
	if params.HealthCheckTimeout == 0 {
		params.HealthCheckTimeout = 10
	}
	if params.ScalingConfig == nil {
		params.ScalingConfig = map[string]any{
			"min_instances":      float64(1),
			"max_instances":      float64(3),
			"target_cpu_percent": float64(70),
		}
	}
	if params.Environment == nil {
		params.Environment = map[string]any{}
	}
	if params.Ports == nil {
		params.Ports = []map[string]any{{
			"internal": float64(3000),
			"external": float64(80),
			"protocol": "http",
		}}
	}
}

func scanApplication(row pgx.Row) (Application, error) {
	var application Application
	err := row.Scan(
		&application.ID,
		&application.ProjectID,
		&application.Name,
		&application.Runtime,
		&application.BuildCommand,
		&application.StartCommand,
		&application.HealthCheckPath,
		&application.HealthCheckInterval,
		&application.HealthCheckTimeout,
		&application.ScalingConfig,
		&application.Environment,
		&application.Ports,
		&application.Status,
		&application.CurrentVersion,
		&application.DeployedAt,
		&application.CreatedAt,
		&application.UpdatedAt,
		&application.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	return application, err
}

package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Deployment struct {
	ID                 string         `json:"id"`
	ProjectID          string         `json:"project_id"`
	ApplicationID      string         `json:"application_id"`
	DeploymentNumber   int            `json:"deployment_number"`
	Status             string         `json:"status"`
	GitCommitSHA       *string        `json:"git_commit_sha"`
	GitCommitMessage   *string        `json:"git_commit_message"`
	GitCommitAuthor    *string        `json:"git_commit_author"`
	GitCommitTimestamp *time.Time     `json:"git_commit_timestamp"`
	Branch             *string        `json:"branch"`
	TriggerType        string         `json:"trigger_type"`
	TriggeredBy        *string        `json:"triggered_by"`
	RollbackFromID     *string        `json:"rollback_from_id"`
	DurationMs         *int           `json:"duration_ms"`
	Metadata           map[string]any `json:"metadata"`
	CreatedAt          time.Time      `json:"created_at"`
	FinishedAt         *time.Time     `json:"finished_at"`
}

type DeploymentStep struct {
	ID           string         `json:"id"`
	DeploymentID string         `json:"deployment_id"`
	StepOrder    int            `json:"step_order"`
	StepType     string         `json:"step_type"`
	Status       string         `json:"status"`
	StartedAt    *time.Time     `json:"started_at"`
	FinishedAt   *time.Time     `json:"finished_at"`
	Logs         []any          `json:"logs"`
	ErrorMessage *string        `json:"error_message"`
	Metadata     map[string]any `json:"metadata"`
}

type DeploymentLog struct {
	ID           int64          `json:"id"`
	DeploymentID string         `json:"deployment_id"`
	StepID       *string        `json:"step_id"`
	Level        string         `json:"level"`
	Source       string         `json:"source"`
	Message      string         `json:"message"`
	Metadata     map[string]any `json:"metadata"`
	Timestamp    time.Time      `json:"timestamp"`
}

type CreateDeploymentParams struct {
	ProjectID        string
	ApplicationID    string
	Branch           *string
	GitCommitSHA     *string
	GitCommitMessage *string
	TriggeredBy      string
	TriggerType      string
	Metadata         map[string]any
}

type DeploymentDetails struct {
	Deployment Deployment       `json:"deployment"`
	Steps      []DeploymentStep `json:"steps"`
}

func (s *Store) ListDeployments(ctx context.Context, projectID string, limit int) ([]Deployment, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, project_id, application_id, deployment_number, status, git_commit_sha,
			git_commit_message, git_commit_author, git_commit_timestamp, branch, trigger_type,
			triggered_by, rollback_from_id, duration_ms, metadata, created_at, finished_at
		FROM deployments
		WHERE project_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	deployments := make([]Deployment, 0)
	for rows.Next() {
		deployment, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		deployments = append(deployments, deployment)
	}

	return deployments, rows.Err()
}

func (s *Store) CreateDeployment(ctx context.Context, params CreateDeploymentParams) (DeploymentDetails, error) {
	if params.TriggerType == "" {
		params.TriggerType = "manual"
	}
	if params.Metadata == nil {
		params.Metadata = map[string]any{}
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return DeploymentDetails{}, err
	}
	defer tx.Rollback(ctx)

	var deploymentNumber int
	if err := tx.QueryRow(ctx, `SELECT next_deployment_number($1)`, params.ProjectID).Scan(&deploymentNumber); err != nil {
		return DeploymentDetails{}, err
	}

	var deployment Deployment
	row := tx.QueryRow(ctx, `
		INSERT INTO deployments (
			project_id, application_id, deployment_number, status, git_commit_sha,
			git_commit_message, branch, trigger_type, triggered_by, metadata
		)
		VALUES ($1, $2, $3, 'pending', $4, $5, $6, $7, $8, $9)
		RETURNING id, project_id, application_id, deployment_number, status, git_commit_sha,
			git_commit_message, git_commit_author, git_commit_timestamp, branch, trigger_type,
			triggered_by, rollback_from_id, duration_ms, metadata, created_at, finished_at
	`, params.ProjectID, params.ApplicationID, deploymentNumber, params.GitCommitSHA, params.GitCommitMessage,
		params.Branch, params.TriggerType, params.TriggeredBy, params.Metadata)
	if deployment, err = scanDeployment(row); err != nil {
		return DeploymentDetails{}, err
	}

	steps, err := insertDefaultDeploymentSteps(ctx, tx, deployment.ID)
	if err != nil {
		return DeploymentDetails{}, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO deployment_logs (deployment_id, level, source, message)
		VALUES ($1, 'info', 'api', 'Deployment queued')
	`, deployment.ID); err != nil {
		return DeploymentDetails{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return DeploymentDetails{}, err
	}

	return DeploymentDetails{Deployment: deployment, Steps: steps}, nil
}

func (s *Store) GetDeploymentDetails(ctx context.Context, projectID, deploymentID string) (DeploymentDetails, error) {
	deployment, err := s.GetDeployment(ctx, projectID, deploymentID)
	if err != nil {
		return DeploymentDetails{}, err
	}

	steps, err := s.ListDeploymentSteps(ctx, deploymentID)
	if err != nil {
		return DeploymentDetails{}, err
	}

	return DeploymentDetails{Deployment: deployment, Steps: steps}, nil
}

func (s *Store) GetDeployment(ctx context.Context, projectID, deploymentID string) (Deployment, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, project_id, application_id, deployment_number, status, git_commit_sha,
			git_commit_message, git_commit_author, git_commit_timestamp, branch, trigger_type,
			triggered_by, rollback_from_id, duration_ms, metadata, created_at, finished_at
		FROM deployments
		WHERE id = $1 AND project_id = $2
	`, deploymentID, projectID)

	return scanDeployment(row)
}

func (s *Store) ListDeploymentSteps(ctx context.Context, deploymentID string) ([]DeploymentStep, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, deployment_id, step_order, step_type, status, started_at, finished_at, logs, error_message, metadata
		FROM deployment_steps
		WHERE deployment_id = $1
		ORDER BY step_order ASC
	`, deploymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	steps := make([]DeploymentStep, 0)
	for rows.Next() {
		step, err := scanDeploymentStep(rows)
		if err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}

	return steps, rows.Err()
}

func (s *Store) ListDeploymentLogs(ctx context.Context, deploymentID string, afterID int64, limit int) ([]DeploymentLog, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, deployment_id, step_id, level, source, message, metadata, timestamp
		FROM deployment_logs
		WHERE deployment_id = $1 AND id > $2
		ORDER BY id ASC
		LIMIT $3
	`, deploymentID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]DeploymentLog, 0)
	for rows.Next() {
		logEntry, err := scanDeploymentLog(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, logEntry)
	}

	return logs, rows.Err()
}

func insertDefaultDeploymentSteps(ctx context.Context, tx pgx.Tx, deploymentID string) ([]DeploymentStep, error) {
	stepTypes := []string{"clone", "build", "deploy", "verify"}
	steps := make([]DeploymentStep, 0, len(stepTypes))

	for index, stepType := range stepTypes {
		row := tx.QueryRow(ctx, `
			INSERT INTO deployment_steps (deployment_id, step_order, step_type, status)
			VALUES ($1, $2, $3, 'pending')
			RETURNING id, deployment_id, step_order, step_type, status, started_at, finished_at, logs, error_message, metadata
		`, deploymentID, index+1, stepType)

		step, err := scanDeploymentStep(row)
		if err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}

	return steps, nil
}

func scanDeployment(row pgx.Row) (Deployment, error) {
	var deployment Deployment
	err := row.Scan(
		&deployment.ID,
		&deployment.ProjectID,
		&deployment.ApplicationID,
		&deployment.DeploymentNumber,
		&deployment.Status,
		&deployment.GitCommitSHA,
		&deployment.GitCommitMessage,
		&deployment.GitCommitAuthor,
		&deployment.GitCommitTimestamp,
		&deployment.Branch,
		&deployment.TriggerType,
		&deployment.TriggeredBy,
		&deployment.RollbackFromID,
		&deployment.DurationMs,
		&deployment.Metadata,
		&deployment.CreatedAt,
		&deployment.FinishedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deployment{}, ErrNotFound
	}
	return deployment, err
}

func scanDeploymentStep(row pgx.Row) (DeploymentStep, error) {
	var step DeploymentStep
	err := row.Scan(
		&step.ID,
		&step.DeploymentID,
		&step.StepOrder,
		&step.StepType,
		&step.Status,
		&step.StartedAt,
		&step.FinishedAt,
		&step.Logs,
		&step.ErrorMessage,
		&step.Metadata,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeploymentStep{}, ErrNotFound
	}
	return step, err
}

func scanDeploymentLog(row pgx.Row) (DeploymentLog, error) {
	var logEntry DeploymentLog
	err := row.Scan(
		&logEntry.ID,
		&logEntry.DeploymentID,
		&logEntry.StepID,
		&logEntry.Level,
		&logEntry.Source,
		&logEntry.Message,
		&logEntry.Metadata,
		&logEntry.Timestamp,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeploymentLog{}, ErrNotFound
	}
	return logEntry, err
}

package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Project struct {
	ID                 string         `json:"id"`
	OwnerID            string         `json:"owner_id"`
	Name               string         `json:"name"`
	Description        *string        `json:"description"`
	GitURL             *string        `json:"git_url"`
	DefaultBranch      string         `json:"default_branch"`
	DeploymentStrategy string         `json:"deployment_strategy"`
	IsPublic           bool           `json:"is_public"`
	Metadata           map[string]any `json:"metadata"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          *time.Time     `json:"-"`
}

type CreateProjectParams struct {
	OwnerID            string
	Name               string
	Description        *string
	GitURL             *string
	DefaultBranch      string
	DeploymentStrategy string
	IsPublic           bool
}

type UpdateProjectParams struct {
	ID                 string
	OwnerID            string
	Name               *string
	Description        *string
	GitURL             *string
	DefaultBranch      *string
	DeploymentStrategy *string
	IsPublic           *bool
}

func (s *Store) ListProjects(ctx context.Context, ownerID string, limit int) ([]Project, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, owner_id, name, description, git_url, default_branch, deployment_strategy, is_public, metadata, created_at, updated_at, deleted_at
		FROM projects
		WHERE owner_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC
		LIMIT $2
	`, ownerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	projects := make([]Project, 0)
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}

	return projects, rows.Err()
}

func (s *Store) CreateProject(ctx context.Context, params CreateProjectParams) (Project, error) {
	if params.DefaultBranch == "" {
		params.DefaultBranch = "main"
	}
	if params.DeploymentStrategy == "" {
		params.DeploymentStrategy = "rolling"
	}

	row := s.db.QueryRow(ctx, `
		INSERT INTO projects (owner_id, name, description, git_url, default_branch, deployment_strategy, is_public)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, owner_id, name, description, git_url, default_branch, deployment_strategy, is_public, metadata, created_at, updated_at, deleted_at
	`, params.OwnerID, params.Name, params.Description, params.GitURL, params.DefaultBranch, params.DeploymentStrategy, params.IsPublic)

	return scanProject(row)
}

func (s *Store) GetProject(ctx context.Context, ownerID, projectID string) (Project, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, owner_id, name, description, git_url, default_branch, deployment_strategy, is_public, metadata, created_at, updated_at, deleted_at
		FROM projects
		WHERE id = $1 AND owner_id = $2 AND deleted_at IS NULL
	`, projectID, ownerID)

	return scanProject(row)
}

func (s *Store) UpdateProject(ctx context.Context, params UpdateProjectParams) (Project, error) {
	current, err := s.GetProject(ctx, params.OwnerID, params.ID)
	if err != nil {
		return Project{}, err
	}

	if params.Name != nil {
		current.Name = *params.Name
	}
	if params.Description != nil {
		current.Description = params.Description
	}
	if params.GitURL != nil {
		current.GitURL = params.GitURL
	}
	if params.DefaultBranch != nil {
		current.DefaultBranch = *params.DefaultBranch
	}
	if params.DeploymentStrategy != nil {
		current.DeploymentStrategy = *params.DeploymentStrategy
	}
	if params.IsPublic != nil {
		current.IsPublic = *params.IsPublic
	}

	row := s.db.QueryRow(ctx, `
		UPDATE projects
		SET name = $3,
			description = $4,
			git_url = $5,
			default_branch = $6,
			deployment_strategy = $7,
			is_public = $8
		WHERE id = $1 AND owner_id = $2 AND deleted_at IS NULL
		RETURNING id, owner_id, name, description, git_url, default_branch, deployment_strategy, is_public, metadata, created_at, updated_at, deleted_at
	`, params.ID, params.OwnerID, current.Name, current.Description, current.GitURL, current.DefaultBranch, current.DeploymentStrategy, current.IsPublic)

	return scanProject(row)
}

func (s *Store) DeleteProject(ctx context.Context, ownerID, projectID string) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE projects
		SET deleted_at = NOW()
		WHERE id = $1 AND owner_id = $2 AND deleted_at IS NULL
	`, projectID, ownerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanProject(row pgx.Row) (Project, error) {
	var project Project
	err := row.Scan(
		&project.ID,
		&project.OwnerID,
		&project.Name,
		&project.Description,
		&project.GitURL,
		&project.DefaultBranch,
		&project.DeploymentStrategy,
		&project.IsPublic,
		&project.Metadata,
		&project.CreatedAt,
		&project.UpdatedAt,
		&project.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return project, err
}

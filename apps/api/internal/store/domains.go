package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Domain struct {
	ID               string     `json:"id"`
	ProjectID        string     `json:"project_id"`
	ApplicationID    *string    `json:"application_id"`
	Domain           string     `json:"domain"`
	ValidationMethod string     `json:"validation_method"`
	ValidationToken  *string    `json:"validation_token"`
	ValidationStatus string     `json:"validation_status"`
	SSLCertificateID *string    `json:"ssl_certificate_id"`
	SSLStatus        string     `json:"ssl_status"`
	SSLExpiresAt     *time.Time `json:"ssl_expires_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type CreateDomainParams struct {
	ProjectID        string
	ApplicationID    *string
	Domain           string
	ValidationMethod string
	ValidationToken  *string
}

func (s *Store) ListDomains(ctx context.Context, projectID string, limit int) ([]Domain, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, project_id, application_id, domain, validation_method, validation_token,
			validation_status, ssl_certificate_id, ssl_status, ssl_expires_at, created_at, updated_at
		FROM domains
		WHERE project_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	domains := make([]Domain, 0)
	for rows.Next() {
		domain, err := scanDomain(rows)
		if err != nil {
			return nil, err
		}
		domains = append(domains, domain)
	}

	return domains, rows.Err()
}

func (s *Store) CreateDomain(ctx context.Context, params CreateDomainParams) (Domain, error) {
	if params.ValidationMethod == "" {
		params.ValidationMethod = "dns"
	}

	row := s.db.QueryRow(ctx, `
		INSERT INTO domains (project_id, application_id, domain, validation_method, validation_token)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, project_id, application_id, domain, validation_method, validation_token,
			validation_status, ssl_certificate_id, ssl_status, ssl_expires_at, created_at, updated_at
	`, params.ProjectID, params.ApplicationID, params.Domain, params.ValidationMethod, params.ValidationToken)

	return scanDomain(row)
}

func (s *Store) GetDomain(ctx context.Context, projectID, domainID string) (Domain, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, project_id, application_id, domain, validation_method, validation_token,
			validation_status, ssl_certificate_id, ssl_status, ssl_expires_at, created_at, updated_at
		FROM domains
		WHERE id = $1 AND project_id = $2
	`, domainID, projectID)

	return scanDomain(row)
}

func (s *Store) VerifyDomain(ctx context.Context, projectID, domainID string) (Domain, error) {
	row := s.db.QueryRow(ctx, `
		UPDATE domains
		SET validation_status = 'verified',
			ssl_status = 'active',
			updated_at = NOW()
		WHERE id = $1 AND project_id = $2
		RETURNING id, project_id, application_id, domain, validation_method, validation_token,
			validation_status, ssl_certificate_id, ssl_status, ssl_expires_at, created_at, updated_at
	`, domainID, projectID)

	return scanDomain(row)
}

func (s *Store) DeleteDomain(ctx context.Context, projectID, domainID string) error {
	tag, err := s.db.Exec(ctx, `
		DELETE FROM domains
		WHERE id = $1 AND project_id = $2
	`, domainID, projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanDomain(row pgx.Row) (Domain, error) {
	var domain Domain
	err := row.Scan(
		&domain.ID,
		&domain.ProjectID,
		&domain.ApplicationID,
		&domain.Domain,
		&domain.ValidationMethod,
		&domain.ValidationToken,
		&domain.ValidationStatus,
		&domain.SSLCertificateID,
		&domain.SSLStatus,
		&domain.SSLExpiresAt,
		&domain.CreatedAt,
		&domain.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Domain{}, ErrNotFound
	}
	return domain, err
}

package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type User struct {
	ID            string     `json:"id"`
	Email         string     `json:"email"`
	PasswordHash  string     `json:"-"`
	FullName      string     `json:"full_name"`
	AvatarURL     *string    `json:"avatar_url"`
	Timezone      string     `json:"timezone"`
	EmailVerified bool       `json:"email_verified"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `json:"-"`
}

func (s *Store) CreateUser(ctx context.Context, email, passwordHash, fullName, timezone string) (User, error) {
	if timezone == "" {
		timezone = "Asia/Jakarta"
	}

	row := s.db.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, full_name, timezone)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email::text, password_hash, full_name, avatar_url, timezone, email_verified, created_at, updated_at, deleted_at
	`, email, passwordHash, fullName, timezone)

	return scanUser(row)
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, email::text, password_hash, full_name, avatar_url, timezone, email_verified, created_at, updated_at, deleted_at
		FROM users
		WHERE email = $1 AND deleted_at IS NULL
	`, email)

	return scanUser(row)
}

func (s *Store) GetUserByID(ctx context.Context, id string) (User, error) {
	row := s.db.QueryRow(ctx, `
		SELECT id, email::text, password_hash, full_name, avatar_url, timezone, email_verified, created_at, updated_at, deleted_at
		FROM users
		WHERE id = $1 AND deleted_at IS NULL
	`, id)

	return scanUser(row)
}

func scanUser(row pgx.Row) (User, error) {
	var user User
	err := row.Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.AvatarURL,
		&user.Timezone,
		&user.EmailVerified,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return user, err
}

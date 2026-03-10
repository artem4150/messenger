package main

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) CreateUser(ctx context.Context, email, passwordHash, displayName string) (User, error) {
	id := uuid.NewString()
	row := s.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, password_hash, display_name)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, password_hash, display_name, created_at
	`, id, email, passwordHash, displayName)
	var u User
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrUserExists
		}
		return User{}, err
	}
	return u, nil
}
func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, display_name, created_at
		FROM users
		WHERE email = $1
	`, email)
	var u User
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}
	return u, nil
}
func (s *PostgresStore) GetUserByID(ctx context.Context, userID string) (User, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, display_name, created_at
		FROM users
		WHERE id = $1
	`, userID)
	var u User
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}
	return u, nil
}

func (s *PostgresStore) UpdateUser(ctx context.Context, userID, displayName, avatarURL string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users
		SET display_name = $2, avatar_url = $3
		WHERE id = $1
	`, userID, displayName, avatarURL)
	return err
}

func (s *PostgresStore) UpdatePassword(ctx context.Context, userID, newHash string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users
		SET password_hash = $2
		WHERE id = $1
	`, userID, newHash)
	return err
}

func (s *PostgresStore) SaveSummary(ctx context.Context, userID, kind, title, content string) (UserSummary, error) {
	id := uuid.NewString()
	row := s.pool.QueryRow(ctx, `
		INSERT INTO user_summaries (id, user_id, kind, title, content)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, kind, title, content, created_at
	`, id, userID, kind, title, content)
	var sm UserSummary
	if err := row.Scan(&sm.ID, &sm.UserID, &sm.Kind, &sm.Title, &sm.Content, &sm.CreatedAt); err != nil {
		return UserSummary{}, err
	}
	return sm, nil
}

func (s *PostgresStore) ListSummaries(ctx context.Context, userID string) ([]UserSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, kind, title, content, created_at
		FROM user_summaries
		WHERE user_id = $1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var summaries []UserSummary
	for rows.Next() {
		var sm UserSummary
		if err := rows.Scan(&sm.ID, &sm.UserID, &sm.Kind, &sm.Title, &sm.Content, &sm.CreatedAt); err != nil {
			return nil, err
		}
		summaries = append(summaries, sm)
	}
	return summaries, nil
}

func (s *PostgresStore) CreateRefreshToken(ctx context.Context, userID, token string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token)
		VALUES ($1, $2, $3)
	`, uuid.NewString(), userID, token)
	return err
}

func (s *PostgresStore) RotateRefreshToken(ctx context.Context, oldToken, newToken string) (string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var userID string
	var revokedAt *time.Time
	row := tx.QueryRow(ctx, `
		SELECT user_id, revoked_at
		FROM refresh_tokens
		WHERE token = $1
		FOR UPDATE
	`, oldToken)
	if err := row.Scan(&userID, &revokedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrRefreshTokenMissing
		}
		return "", err
	}
	if revokedAt != nil {
		return "", ErrRefreshTokenRevoked
	}

	_, err = tx.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE token = $1
	`, oldToken)
	if err != nil {
		return "", err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token)
		VALUES ($1, $2, $3)
	`, uuid.NewString(), userID, newToken)
	if err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return userID, nil
}

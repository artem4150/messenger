package main

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUserExists          = errors.New("user exists")
	ErrUserNotFound        = errors.New("user not found")
	ErrRefreshTokenMissing = errors.New("refresh token missing")
	ErrRefreshTokenRevoked = errors.New("refresh token revoked")
)

type User struct {
	ID           string
	Email        string
	PasswordHash string
	DisplayName  string
	CreatedAt    time.Time
}

type UserSummary struct {
	ID        string
	UserID    string
	Kind      string
	Title     string
	Content   string
	CreatedAt time.Time
}

type Store interface {
	CreateUser(ctx context.Context, email, passwordHash, displayName string) (User, error)
	GetUserByID(ctx context.Context, userID string) (User, error)
	UpdateUser(ctx context.Context, userID, displayName, avatarURL string) error
	UpdatePassword(ctx context.Context, userID, newHash string) error
	GetUserByEmail(ctx context.Context, email string) (User, error)
	CreateRefreshToken(ctx context.Context, userID, token string) error
	RotateRefreshToken(ctx context.Context, oldToken, newToken string) (string, error)

	SaveSummary(ctx context.Context, userID, kind, title, content string) (UserSummary, error)
	ListSummaries(ctx context.Context, userID string) ([]UserSummary, error)
}

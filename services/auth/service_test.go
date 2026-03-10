package main

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.uber.org/zap"

	authpb "github.com/example/messenger/proto/auth"
)

type memStore struct {
	usersByEmail map[string]User
	refresh      map[string]string
}

func newMemStore() *memStore {
	return &memStore{
		usersByEmail: make(map[string]User),
		refresh:      make(map[string]string),
	}
}

func (m *memStore) CreateUser(ctx context.Context, email, passwordHash, displayName string) (User, error) {
	if _, ok := m.usersByEmail[email]; ok {
		return User{}, ErrUserExists
	}
	user := User{
		ID:           "u-1",
		Email:        email,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
		CreatedAt:    time.Now(),
	}
	m.usersByEmail[email] = user
	return user, nil
}

func (m *memStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	user, ok := m.usersByEmail[email]
	if !ok {
		return User{}, ErrUserNotFound
	}
	return user, nil
}

func (m *memStore) CreateRefreshToken(ctx context.Context, userID, token string) error {
	m.refresh[token] = userID
	return nil
}

func (m *memStore) RotateRefreshToken(ctx context.Context, oldToken, newToken string) (string, error) {
	userID, ok := m.refresh[oldToken]
	if !ok {
		return "", ErrRefreshTokenMissing
	}
	delete(m.refresh, oldToken)
	m.refresh[newToken] = userID
	return userID, nil
}

func TestRegisterAndLogin(t *testing.T) {
	store := newMemStore()
	log := zap.NewNop()
	svc := NewService(store, "secret", log, nil)

	_, err := svc.Register(context.Background(), registerReq)
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	resp, err := svc.Login(context.Background(), loginReq)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if resp.GetAccessToken() == "" || resp.GetRefreshToken() == "" {
		t.Fatalf("expected tokens")
	}
}

func TestLoginWrongPassword(t *testing.T) {
	store := newMemStore()
	log := zap.NewNop()
	svc := NewService(store, "secret", log, nil)

	_, err := svc.Register(context.Background(), registerReq)
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	_, err = svc.Login(context.Background(), wrongPasswordReq)
	if err == nil {
		t.Fatalf("expected error")
	}
	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected grpc status error")
	}
	if st.Code() != codes.Unauthenticated {
		t.Fatalf("expected unauthenticated, got %v", st.Code())
	}
}

var registerReq = &authpb.RegisterRequest{
	Email:       "user@example.com",
	Password:    "password123",
	DisplayName: "User",
}

var loginReq = &authpb.LoginRequest{
	Email:    "user@example.com",
	Password: "password123",
}

var wrongPasswordReq = &authpb.LoginRequest{
	Email:    "user@example.com",
	Password: "wrongpass",
}

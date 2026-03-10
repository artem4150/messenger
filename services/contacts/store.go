package main

import (
	"context"
	"errors"
	"time"
)

var (
	ErrContactExists  = errors.New("contact exists")
	ErrContactMissing = errors.New("contact missing")
	ErrUserNotFound   = errors.New("user not found")
)

type Contact struct {
	UserID      string
	ContactID   string
	Status      string
	DisplayName string
	Email       string
	CreatedAt   time.Time
}

type Store interface {
	AddContact(ctx context.Context, userID, contactID string) error
	RemoveContact(ctx context.Context, userID, contactID string) error
	BlockUser(ctx context.Context, userID, contactID string) error
	UnblockUser(ctx context.Context, userID, contactID string) error
	ListContacts(ctx context.Context, userID string, limit int, cursor string) ([]Contact, string, error)
	SearchUsers(ctx context.Context, query string, limit int, cursor string) ([]Contact, string, error)
}

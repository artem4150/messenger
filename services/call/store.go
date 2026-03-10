package main

import (
	"context"
	"errors"
	"time"
)

var (
	ErrRoomNotFound   = errors.New("room not found")
	ErrParticipantNot = errors.New("participant not found")
	ErrInvalidCursor  = errors.New("invalid cursor")
)

type CallRoom struct {
	ID        string
	ChatID    string
	CreatedBy string
	CreatedAt time.Time
	EndedAt   *time.Time
}

type Participant struct {
	RoomID   string
	UserID   string
	JoinedAt time.Time
	LeftAt   *time.Time
}

type CallHistoryItem struct {
	Room   CallRoom
	Joined bool
}

type Store interface {
	CreateRoom(ctx context.Context, roomID, chatID, createdBy string) (CallRoom, error)
	GetRoom(ctx context.Context, roomID string) (CallRoom, error)
	AddParticipant(ctx context.Context, roomID, userID string) error
	RemoveParticipant(ctx context.Context, roomID, userID string) error
	ListParticipants(ctx context.Context, roomID string) ([]Participant, error)
	ListHistory(ctx context.Context, userID string, limit int, cursor string) ([]CallHistoryItem, string, error)
	CountActiveParticipants(ctx context.Context, roomID string) (int, error)
	EndRoom(ctx context.Context, roomID string) error
	SaveSummary(ctx context.Context, roomID, userID string, summary []string, todos []TodoItem) error
	GetSummary(ctx context.Context, roomID string) (CallSummary, error)
}

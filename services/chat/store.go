package main

import (
	"context"
	"errors"
	"time"
)

var (
	ErrChatNotFound    = errors.New("chat not found")
	ErrMemberExists    = errors.New("member exists")
	ErrMemberNotFound  = errors.New("member not found")
	ErrNotMember       = errors.New("not a member")
	ErrMessageNotFound = errors.New("message not found")
	ErrInvalidChatType = errors.New("invalid chat type")
	ErrInvalidRole     = errors.New("invalid role")
	ErrInvalidMessage  = errors.New("invalid message")
	ErrInvalidCursor   = errors.New("invalid cursor")
)

type Chat struct {
	ID        string
	Type      string
	Title     string
	CreatedBy string
	CreatedAt time.Time
}

type ChatMember struct {
	ChatID   string
	UserID   string
	Role     string
	JoinedAt time.Time
}

type Message struct {
	ID          string
	ChatID      string
	SenderID    string
	Kind        string
	Text        string
	MediaURL    string
	CreatedAt   time.Time
	ClientMsgID string
}

type Store interface {
	CreateChat(ctx context.Context, chatType, title, createdBy string, memberIDs []string) (Chat, []ChatMember, error)
	FindDirectChat(ctx context.Context, userA, userB string) (Chat, []ChatMember, error)
	ListChats(ctx context.Context, userID string, limit int, cursor string) ([]Chat, string, error)
	ListMembers(ctx context.Context, chatIDs []string) ([]ChatMember, error)
	GetMemberRole(ctx context.Context, chatID, userID string) (string, error)
	AddMember(ctx context.Context, chatID, userID, role string) error
	RemoveMember(ctx context.Context, chatID, userID string) error
	CreateMessage(ctx context.Context, chatID, senderID, kind, text, mediaURL, clientMsgID string) (Message, error)
	ListMessages(ctx context.Context, chatID string, limit int, cursor string) ([]Message, string, error)
	MarkRead(ctx context.Context, chatID, userID string, readAt time.Time) error
	GetReadAt(ctx context.Context, chatID, userID string) (time.Time, error)
}

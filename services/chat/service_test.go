package main

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.uber.org/zap"

	"github.com/example/messenger/pkg/grpcutil"
	chatpb "github.com/example/messenger/proto/chat"
	commonpb "github.com/example/messenger/proto/common"
)

type memStore struct {
	chats    map[string]Chat
	members  map[string]map[string]string
	messages map[string][]Message
}

func newMemStore() *memStore {
	return &memStore{
		chats:    make(map[string]Chat),
		members:  make(map[string]map[string]string),
		messages: make(map[string][]Message),
	}
}

func (m *memStore) CreateChat(ctx context.Context, chatType, title, createdBy string, memberIDs []string) (Chat, []ChatMember, error) {
	chat := Chat{ID: "chat-1", Type: chatType, Title: title, CreatedBy: createdBy, CreatedAt: time.Now()}
	m.chats[chat.ID] = chat
	m.members[chat.ID] = map[string]string{createdBy: "owner"}
	members := []ChatMember{{ChatID: chat.ID, UserID: createdBy, Role: "owner", JoinedAt: time.Now()}}
	for _, id := range memberIDs {
		m.members[chat.ID][id] = "member"
		members = append(members, ChatMember{ChatID: chat.ID, UserID: id, Role: "member", JoinedAt: time.Now()})
	}
	return chat, members, nil
}

func (m *memStore) FindDirectChat(ctx context.Context, userA, userB string) (Chat, []ChatMember, error) {
	for _, chat := range m.chats {
		if chat.Type != "direct" {
			continue
		}
		members := m.members[chat.ID]
		if members == nil {
			continue
		}
		if _, ok := members[userA]; !ok {
			continue
		}
		if _, ok := members[userB]; !ok {
			continue
		}
		var list []ChatMember
		for userID, role := range members {
			list = append(list, ChatMember{ChatID: chat.ID, UserID: userID, Role: role, JoinedAt: time.Now()})
		}
		return chat, list, nil
	}
	return Chat{}, nil, ErrChatNotFound
}

func (m *memStore) ListChats(ctx context.Context, userID string, limit int, cursor string) ([]Chat, string, error) {
	return []Chat{}, "", nil
}

func (m *memStore) ListMembers(ctx context.Context, chatIDs []string) ([]ChatMember, error) {
	return nil, nil
}

func (m *memStore) GetMemberRole(ctx context.Context, chatID, userID string) (string, error) {
	members := m.members[chatID]
	if members == nil {
		return "", ErrNotMember
	}
	role, ok := members[userID]
	if !ok {
		return "", ErrNotMember
	}
	return role, nil
}

func (m *memStore) AddMember(ctx context.Context, chatID, userID, role string) error {
	if m.members[chatID] == nil {
		return ErrChatNotFound
	}
	if _, ok := m.members[chatID][userID]; ok {
		return ErrMemberExists
	}
	m.members[chatID][userID] = role
	return nil
}

func (m *memStore) RemoveMember(ctx context.Context, chatID, userID string) error {
	if m.members[chatID] == nil {
		return ErrChatNotFound
	}
	if _, ok := m.members[chatID][userID]; !ok {
		return ErrMemberNotFound
	}
	delete(m.members[chatID], userID)
	return nil
}

func (m *memStore) CreateMessage(ctx context.Context, chatID, senderID, kind, text, mediaURL, clientMsgID string) (Message, error) {
	msg := Message{
		ID:          "msg-1",
		ChatID:      chatID,
		SenderID:    senderID,
		Kind:        kind,
		Text:        text,
		MediaURL:    mediaURL,
		CreatedAt:   time.Now(),
		ClientMsgID: clientMsgID,
	}
	m.messages[chatID] = append(m.messages[chatID], msg)
	return msg, nil
}

func (m *memStore) ListMessages(ctx context.Context, chatID string, limit int, cursor string) ([]Message, string, error) {
	return m.messages[chatID], "", nil
}

func (m *memStore) MarkRead(ctx context.Context, chatID, userID string, readAt time.Time) error {
	if m.members[chatID] == nil {
		return ErrChatNotFound
	}
	return nil
}

func (m *memStore) GetReadAt(ctx context.Context, chatID, userID string) (time.Time, error) {
	return time.Time{}, nil
}

func TestSendMessage(t *testing.T) {
	store := newMemStore()
	log := zap.NewNop()
	svc := NewService(store, log, nil)

	ctx := grpcutil.WithAuth(context.Background(), grpcutil.AuthInfo{UserID: "u1"})
	chat, _, err := store.CreateChat(ctx, "direct", "", "u1", []string{"u2"})
	if err != nil {
		t.Fatalf("create chat: %v", err)
	}

	resp, err := svc.SendMessage(ctx, &chatpb.SendMessageRequest{
		ChatId: chat.ID,
		Kind:   commonpb.MessageKind_MESSAGE_KIND_TEXT,
		Text:   "hello",
	})
	if err != nil {
		t.Fatalf("send message: %v", err)
	}
	if resp.GetMessage().GetId() == "" {
		t.Fatalf("expected message id")
	}
}

func TestAddMemberRBAC(t *testing.T) {
	store := newMemStore()
	log := zap.NewNop()
	svc := NewService(store, log, nil)

	ctxOwner := grpcutil.WithAuth(context.Background(), grpcutil.AuthInfo{UserID: "u1"})
	chat, _, err := store.CreateChat(ctxOwner, "group", "team", "u1", []string{"u2"})
	if err != nil {
		t.Fatalf("create chat: %v", err)
	}

	ctxMember := grpcutil.WithAuth(context.Background(), grpcutil.AuthInfo{UserID: "u2"})
	_, err = svc.AddMember(ctxMember, &chatpb.AddMemberRequest{ChatId: chat.ID, UserId: "u3"})
	if err == nil {
		t.Fatalf("expected error")
	}
	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected grpc status")
	}
	if st.Code() != codes.PermissionDenied {
		t.Fatalf("expected permission denied, got %v", st.Code())
	}
}

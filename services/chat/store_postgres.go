package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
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

func (s *PostgresStore) CreateChat(ctx context.Context, chatType, title, createdBy string, memberIDs []string) (Chat, []ChatMember, error) {
	chatID := uuid.NewString()
	createdAt := time.Now().UTC()

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Chat{}, nil, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	_, err = tx.Exec(ctx, `
		INSERT INTO chats (id, type, title, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, chatID, chatType, title, createdBy, createdAt)
	if err != nil {
		return Chat{}, nil, err
	}

	members := make([]ChatMember, 0, len(memberIDs)+1)
	members = append(members, ChatMember{ChatID: chatID, UserID: createdBy, Role: "owner", JoinedAt: createdAt})
	for _, memberID := range memberIDs {
		if memberID == createdBy {
			continue
		}
		members = append(members, ChatMember{ChatID: chatID, UserID: memberID, Role: "member", JoinedAt: createdAt})
	}

	for _, member := range members {
		_, err = tx.Exec(ctx, `
			INSERT INTO chat_members (chat_id, user_id, role, joined_at)
			VALUES ($1, $2, $3, $4)
		`, member.ChatID, member.UserID, member.Role, member.JoinedAt)
		if err != nil {
			return Chat{}, nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Chat{}, nil, err
	}

	return Chat{
		ID:        chatID,
		Type:      chatType,
		Title:     title,
		CreatedBy: createdBy,
		CreatedAt: createdAt,
	}, members, nil
}

func (s *PostgresStore) FindDirectChat(ctx context.Context, userA, userB string) (Chat, []ChatMember, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT c.id, c.type, c.title, c.created_by, c.created_at
		FROM chats c
		JOIN chat_members m1 ON c.id = m1.chat_id AND m1.user_id = $1
		JOIN chat_members m2 ON c.id = m2.chat_id AND m2.user_id = $2
		WHERE c.type = 'direct'
		LIMIT 1
	`, userA, userB)
	var chat Chat
	if err := row.Scan(&chat.ID, &chat.Type, &chat.Title, &chat.CreatedBy, &chat.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Chat{}, nil, ErrChatNotFound
		}
		return Chat{}, nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT chat_id, user_id, role, joined_at
		FROM chat_members
		WHERE chat_id = $1
	`, chat.ID)
	if err != nil {
		return Chat{}, nil, err
	}
	defer rows.Close()

	var members []ChatMember
	for rows.Next() {
		var member ChatMember
		if err := rows.Scan(&member.ChatID, &member.UserID, &member.Role, &member.JoinedAt); err != nil {
			return Chat{}, nil, err
		}
		members = append(members, member)
	}
	if rows.Err() != nil {
		return Chat{}, nil, rows.Err()
	}
	return chat, members, nil
}

func (s *PostgresStore) ListChats(ctx context.Context, userID string, limit int, cursor string) ([]Chat, string, error) {
	if limit <= 0 {
		limit = 20
	}

	args := []interface{}{userID, limit}
	cursorClause := ""
	if cursor != "" {
		cursorTime, err := parseCursorTime(cursor)
		if err != nil {
			return nil, "", ErrInvalidCursor
		}
		args = append(args, cursorTime)
		cursorClause = "AND c.created_at < $3"
	}

	query := fmt.Sprintf(`
		SELECT c.id, c.type, c.title, c.created_by, c.created_at
		FROM chats c
		JOIN chat_members m ON c.id = m.chat_id
		WHERE m.user_id = $1
		%s
		ORDER BY c.created_at DESC
		LIMIT $2
	`, cursorClause)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var chats []Chat
	for rows.Next() {
		var chat Chat
		if err := rows.Scan(&chat.ID, &chat.Type, &chat.Title, &chat.CreatedBy, &chat.CreatedAt); err != nil {
			return nil, "", err
		}
		chats = append(chats, chat)
	}

	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	nextCursor := ""
	if len(chats) == limit {
		last := chats[len(chats)-1]
		nextCursor = fmt.Sprintf("%d", last.CreatedAt.UnixNano())
	}
	return chats, nextCursor, nil
}

func (s *PostgresStore) ListMembers(ctx context.Context, chatIDs []string) ([]ChatMember, error) {
	if len(chatIDs) == 0 {
		return nil, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT chat_id, user_id, role, joined_at
		FROM chat_members
		WHERE chat_id = ANY($1)
	`, chatIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []ChatMember
	for rows.Next() {
		var m ChatMember
		if err := rows.Scan(&m.ChatID, &m.UserID, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}

	return members, rows.Err()
}

func (s *PostgresStore) GetMemberRole(ctx context.Context, chatID, userID string) (string, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT role
		FROM chat_members
		WHERE chat_id = $1 AND user_id = $2
	`, chatID, userID)
	var role string
	if err := row.Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotMember
		}
		return "", err
	}
	return role, nil
}

func (s *PostgresStore) AddMember(ctx context.Context, chatID, userID, role string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO chat_members (chat_id, user_id, role, joined_at)
		VALUES ($1, $2, $3, NOW())
	`, chatID, userID, role)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrMemberExists
		}
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrChatNotFound
		}
		return err
	}
	return nil
}

func (s *PostgresStore) RemoveMember(ctx context.Context, chatID, userID string) error {
	ct, err := s.pool.Exec(ctx, `
		DELETE FROM chat_members
		WHERE chat_id = $1 AND user_id = $2
	`, chatID, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrMemberNotFound
	}
	return nil
}

func (s *PostgresStore) CreateMessage(ctx context.Context, chatID, senderID, kind, text, mediaURL, clientMsgID string) (Message, error) {
	id := uuid.NewString()
	createdAt := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO messages (id, chat_id, sender_id, kind, text, media_url, client_msg_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, id, chatID, senderID, kind, text, mediaURL, clientMsgID, createdAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return Message{}, ErrChatNotFound
		}
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && clientMsgID != "" {
			existing, findErr := s.getMessageByClientID(ctx, chatID, senderID, clientMsgID)
			if findErr == nil {
				return existing, nil
			}
		}
		return Message{}, err
	}
	return Message{
		ID:          id,
		ChatID:      chatID,
		SenderID:    senderID,
		Kind:        kind,
		Text:        text,
		MediaURL:    mediaURL,
		CreatedAt:   createdAt,
		ClientMsgID: clientMsgID,
	}, nil
}

func (s *PostgresStore) ListMessages(ctx context.Context, chatID string, limit int, cursor string) ([]Message, string, error) {
	if limit <= 0 {
		limit = 50
	}

	args := []interface{}{chatID, limit}
	cursorClause := ""
	if cursor != "" {
		cursorTime, cursorID, err := parseMessageCursor(cursor)
		if err != nil {
			return nil, "", ErrInvalidCursor
		}
		args = append(args, cursorTime, cursorID)
		cursorClause = "AND (created_at, id) < ($3, $4)"
	}

	query := fmt.Sprintf(`
		SELECT id, chat_id, sender_id, kind, text, media_url, client_msg_id, created_at
		FROM messages
		WHERE chat_id = $1
		%s
		ORDER BY created_at DESC, id DESC
		LIMIT $2
	`, cursorClause)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.ChatID, &m.SenderID, &m.Kind, &m.Text, &m.MediaURL, &m.ClientMsgID, &m.CreatedAt); err != nil {
			return nil, "", err
		}
		messages = append(messages, m)
	}

	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	nextCursor := ""
	if len(messages) == limit {
		last := messages[len(messages)-1]
		nextCursor = fmt.Sprintf("%d:%s", last.CreatedAt.UnixNano(), last.ID)
	}
	return messages, nextCursor, nil
}

func (s *PostgresStore) MarkRead(ctx context.Context, chatID, userID string, readAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO chat_reads (chat_id, user_id, last_read_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (chat_id, user_id)
		DO UPDATE SET last_read_at = GREATEST(chat_reads.last_read_at, EXCLUDED.last_read_at)
	`, chatID, userID, readAt)
	return err
}

func (s *PostgresStore) GetReadAt(ctx context.Context, chatID, userID string) (time.Time, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT last_read_at
		FROM chat_reads
		WHERE chat_id = $1 AND user_id = $2
	`, chatID, userID)
	var readAt time.Time
	if err := row.Scan(&readAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	return readAt, nil
}

func (s *PostgresStore) getMessageByClientID(ctx context.Context, chatID, senderID, clientMsgID string) (Message, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, chat_id, sender_id, kind, text, media_url, client_msg_id, created_at
		FROM messages
		WHERE chat_id = $1 AND sender_id = $2 AND client_msg_id = $3
	`, chatID, senderID, clientMsgID)
	var m Message
	if err := row.Scan(&m.ID, &m.ChatID, &m.SenderID, &m.Kind, &m.Text, &m.MediaURL, &m.ClientMsgID, &m.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Message{}, ErrMessageNotFound
		}
		return Message{}, err
	}
	return m, nil
}

func parseCursorTime(cursor string) (time.Time, error) {
	v, err := strconv.ParseInt(cursor, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, v).UTC(), nil
}

func parseMessageCursor(cursor string) (time.Time, string, error) {
	parts := strings.SplitN(cursor, ":", 2)
	if len(parts) != 2 {
		return time.Time{}, "", ErrInvalidCursor
	}
	v, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, "", err
	}
	return time.Unix(0, v).UTC(), parts[1], nil
}

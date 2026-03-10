package main

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) CreateRoom(ctx context.Context, roomID, chatID, createdBy string) (CallRoom, error) {
	if roomID == "" {
		roomID = uuid.NewString()
	}
	createdAt := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO call_rooms (id, chat_id, created_by, created_at)
		VALUES ($1, $2, $3, $4)
	`, roomID, nullUUID(chatID), createdBy, createdAt)
	if err != nil {
		return CallRoom{}, err
	}
	return CallRoom{ID: roomID, ChatID: chatID, CreatedBy: createdBy, CreatedAt: createdAt}, nil
}

func (s *PostgresStore) GetRoom(ctx context.Context, roomID string) (CallRoom, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, chat_id, created_by, created_at, ended_at
		FROM call_rooms
		WHERE id = $1
	`, roomID)
	var room CallRoom
	var chatID *string
	if err := row.Scan(&room.ID, &chatID, &room.CreatedBy, &room.CreatedAt, &room.EndedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CallRoom{}, ErrRoomNotFound
		}
		return CallRoom{}, err
	}
	if chatID != nil {
		room.ChatID = *chatID
	}
	return room, nil
}

func (s *PostgresStore) AddParticipant(ctx context.Context, roomID, userID string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO call_participants (room_id, user_id, joined_at, left_at)
		VALUES ($1, $2, NOW(), NULL)
		ON CONFLICT (room_id, user_id)
		DO UPDATE SET joined_at = NOW(), left_at = NULL
	`, roomID, userID)
	return err
}

func (s *PostgresStore) RemoveParticipant(ctx context.Context, roomID, userID string) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE call_participants
		SET left_at = NOW()
		WHERE room_id = $1 AND user_id = $2 AND left_at IS NULL
	`, roomID, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrParticipantNot
	}
	return nil
}

func (s *PostgresStore) ListParticipants(ctx context.Context, roomID string) ([]Participant, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT room_id, user_id, joined_at, left_at
		FROM call_participants
		WHERE room_id = $1 AND left_at IS NULL
	`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var participants []Participant
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.RoomID, &p.UserID, &p.JoinedAt, &p.LeftAt); err != nil {
			return nil, err
		}
		participants = append(participants, p)
	}
	return participants, rows.Err()
}

func (s *PostgresStore) ListHistory(ctx context.Context, userID string, limit int, cursor string) ([]CallHistoryItem, string, error) {
	if limit <= 0 {
		limit = 20
	}
	args := []interface{}{userID, limit}
	cursorClause := ""
	if cursor != "" {
		cursorTime, err := parseCursorTime(cursor)
		if err != nil {
			return nil, "", err
		}
		args = append(args, cursorTime)
		cursorClause = "AND r.created_at < $3"
	}
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.chat_id, r.created_by, r.created_at, r.ended_at,
		       (p.user_id IS NOT NULL) AS joined
		FROM call_rooms r
		LEFT JOIN call_participants p
		  ON p.room_id = r.id AND p.user_id = $1
		WHERE (p.user_id IS NOT NULL OR r.created_by = $1) `+cursorClause+`
		ORDER BY r.created_at DESC
		LIMIT $2
	`, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var items []CallHistoryItem
	for rows.Next() {
		var room CallRoom
		var chatID *string
		var joined bool
		if err := rows.Scan(&room.ID, &chatID, &room.CreatedBy, &room.CreatedAt, &room.EndedAt, &joined); err != nil {
			return nil, "", err
		}
		if chatID != nil {
			room.ChatID = *chatID
		}
		items = append(items, CallHistoryItem{Room: room, Joined: joined})
	}
	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	nextCursor := ""
	if len(items) == limit {
		last := items[len(items)-1]
		nextCursor = strconv.FormatInt(last.Room.CreatedAt.UnixNano(), 10)
	}
	return items, nextCursor, nil
}

func (s *PostgresStore) CountActiveParticipants(ctx context.Context, roomID string) (int, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT COUNT(1)
		FROM call_participants
		WHERE room_id = $1 AND left_at IS NULL
	`, roomID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *PostgresStore) EndRoom(ctx context.Context, roomID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE call_rooms
		SET ended_at = NOW()
		WHERE id = $1 AND ended_at IS NULL
	`, roomID)
	return err
}

func parseCursorTime(cursor string) (time.Time, error) {
	value, err := strconv.ParseInt(cursor, 10, 64)
	if err != nil {
		return time.Time{}, ErrInvalidCursor
	}
	return time.Unix(0, value).UTC(), nil
}

func nullUUID(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

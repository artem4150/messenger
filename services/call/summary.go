package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type CallSummary struct {
	RoomID    string
	UserID    string
	Summary   []string
	Todos     []TodoItem
	CreatedAt time.Time
}

type TodoItem struct {
	Text     string `json:"text"`
	Owner    string `json:"owner"`
	Priority string `json:"priority"`
}

func (s *PostgresStore) SaveSummary(ctx context.Context, roomID, userID string, summary []string, todos []TodoItem) error {
	payload, err := json.Marshal(todos)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO call_summaries (room_id, user_id, summary_text, todo_json, created_at)
		VALUES ($1, $2, $3, $4, NOW())
		ON CONFLICT (room_id, user_id)
		DO UPDATE SET summary_text = EXCLUDED.summary_text, todo_json = EXCLUDED.todo_json, created_at = NOW()
	`, roomID, userID, jsonSummary(summary), payload)
	return err
}

func (s *PostgresStore) GetSummary(ctx context.Context, roomID string) (CallSummary, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT room_id, user_id, summary_text, todo_json, created_at
		FROM call_summaries
		WHERE room_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, roomID)
	var summaryText string
	var todoRaw []byte
	var cs CallSummary
	if err := row.Scan(&cs.RoomID, &cs.UserID, &summaryText, &todoRaw, &cs.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CallSummary{}, ErrSummaryNotFound
		}
		return CallSummary{}, err
	}
	cs.Summary = parseSummary(summaryText)
	if len(todoRaw) > 0 {
		_ = json.Unmarshal(todoRaw, &cs.Todos)
	}
	return cs, nil
}

func jsonSummary(lines []string) string {
	payload, _ := json.Marshal(lines)
	return string(payload)
}

func parseSummary(raw string) []string {
	if raw == "" {
		return nil
	}
	var lines []string
	if err := json.Unmarshal([]byte(raw), &lines); err == nil {
		return lines
	}
	return []string{raw}
}

var ErrSummaryNotFound = errors.New("summary not found")

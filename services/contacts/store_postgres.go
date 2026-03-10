package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) AddContact(ctx context.Context, userID, contactID string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO contacts (user_id, contact_id, status)
		VALUES ($1, $2, 'accepted')
		ON CONFLICT (user_id, contact_id) DO UPDATE SET status = 'accepted'
	`, userID, contactID)
	return err
}

func (s *PostgresStore) RemoveContact(ctx context.Context, userID, contactID string) error {
	ct, err := s.pool.Exec(ctx, `
		DELETE FROM contacts WHERE user_id = $1 AND contact_id = $2
	`, userID, contactID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrContactMissing
	}
	return nil
}

func (s *PostgresStore) BlockUser(ctx context.Context, userID, contactID string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO contacts (user_id, contact_id, status)
		VALUES ($1, $2, 'blocked')
		ON CONFLICT (user_id, contact_id) DO UPDATE SET status = 'blocked'
	`, userID, contactID)
	return err
}

func (s *PostgresStore) UnblockUser(ctx context.Context, userID, contactID string) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE contacts SET status = 'accepted'
		WHERE user_id = $1 AND contact_id = $2 AND status = 'blocked'
	`, userID, contactID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrContactMissing
	}
	return nil
}

func (s *PostgresStore) ListContacts(ctx context.Context, userID string, limit int, cursor string) ([]Contact, string, error) {
	if limit <= 0 {
		limit = 50
	}
	args := []interface{}{userID, limit}
	cursorClause := ""
	if cursor != "" {
		cursorTime, err := parseCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		args = append(args, cursorTime)
		cursorClause = "AND c.created_at < $3"
	}

	query := fmt.Sprintf(`
		SELECT c.contact_id, c.status, u.display_name, u.email, c.created_at
		FROM contacts c
		JOIN users u ON u.id = c.contact_id
		WHERE c.user_id = $1
		%s
		ORDER BY c.created_at DESC
		LIMIT $2
	`, cursorClause)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var contacts []Contact
	for rows.Next() {
		var contact Contact
		if err := rows.Scan(&contact.ContactID, &contact.Status, &contact.DisplayName, &contact.Email, &contact.CreatedAt); err != nil {
			return nil, "", err
		}
		contact.UserID = userID
		contacts = append(contacts, contact)
	}
	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	nextCursor := ""
	if len(contacts) == limit {
		last := contacts[len(contacts)-1]
		nextCursor = fmt.Sprintf("%d", last.CreatedAt.UnixNano())
	}
	return contacts, nextCursor, nil
}

func (s *PostgresStore) SearchUsers(ctx context.Context, query string, limit int, cursor string) ([]Contact, string, error) {
	if limit <= 0 {
		limit = 50
	}
	like := "%" + escapeLike(query) + "%"
	args := []interface{}{like, limit}
	cursorClause := ""
	if cursor != "" {
		cursorTime, err := parseCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		args = append(args, cursorTime)
		cursorClause = "AND created_at < $3"
	}
	querySQL := fmt.Sprintf(`
		SELECT id, display_name, email, created_at
		FROM users
		WHERE (email ILIKE $1 OR display_name ILIKE $1)
		%s
		ORDER BY created_at DESC
		LIMIT $2
	`, cursorClause)
	rows, err := s.pool.Query(ctx, querySQL, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var users []Contact
	for rows.Next() {
		var user Contact
		if err := rows.Scan(&user.ContactID, &user.DisplayName, &user.Email, &user.CreatedAt); err != nil {
			return nil, "", err
		}
		users = append(users, user)
	}
	if rows.Err() != nil {
		return nil, "", rows.Err()
	}

	nextCursor := ""
	if len(users) == limit {
		last := users[len(users)-1]
		nextCursor = fmt.Sprintf("%d", last.CreatedAt.UnixNano())
	}
	return users, nextCursor, nil
}

func parseCursor(cursor string) (time.Time, error) {
	v, err := strconv.ParseInt(cursor, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, v).UTC(), nil
}

var _ = (*PostgresStore)(nil)

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

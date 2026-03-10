package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/metadata"

	callpb "github.com/example/messenger/proto/call"
	chatpb "github.com/example/messenger/proto/chat"
)

const presenceKeyPrefix = "presence:user:"

var (
	ErrUnauthorized   = errors.New("missing auth")
	ErrInvalidMessage = errors.New("invalid message")
	ErrForbidden      = errors.New("forbidden")
)

type clientMessage struct {
	Type      string `json:"type"`
	ChatID    string `json:"chatId"`
	RoomID    string `json:"roomId"`
	ToUser    string `json:"toUserId"`
	SDP       string `json:"sdp"`
	Candidate string `json:"candidate"`
}

type presenceStore struct {
	client *redis.Client
	ttl    time.Duration
}

func newPresenceStore(client *redis.Client, ttl time.Duration) *presenceStore {
	return &presenceStore{client: client, ttl: ttl}
}

func (p *presenceStore) MarkOnline(ctx context.Context, userID string) {
	if p == nil || p.client == nil || userID == "" {
		return
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	_ = p.client.Set(ctx, presenceKeyPrefix+userID, now, p.ttl).Err()
}

func (p *presenceStore) MarkOffline(ctx context.Context, userID string) {
	if p == nil || p.client == nil || userID == "" {
		return
	}
	_ = p.client.Del(ctx, presenceKeyPrefix+userID).Err()
}

func (s *gatewayService) handleClientMessage(ctx context.Context, data []byte) error {
	info, ok := authFromContext(ctx)
	if !ok || info.UserID == "" {
		return ErrUnauthorized
	}

	var msg clientMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return ErrInvalidMessage
	}
	msg.Type = strings.TrimSpace(msg.Type)
	if msg.Type == "" {
		return ErrInvalidMessage
	}

	switch msg.Type {
	case "typing.start", "typing.stop":
		if strings.TrimSpace(msg.ChatID) == "" {
			return ErrInvalidMessage
		}
		return s.handleTyping(ctx, info.UserID, msg.ChatID, msg.Type)
	case "presence.heartbeat":
		s.markOnline(info.UserID)
		return nil
	case "call.create":
		return s.handleCallCreate(ctx, info.UserID, msg.ChatID)
	case "call.join":
		if strings.TrimSpace(msg.RoomID) == "" {
			return ErrInvalidMessage
		}
		return s.handleCallJoin(ctx, info.UserID, msg.RoomID)
	case "call.leave":
		if strings.TrimSpace(msg.RoomID) == "" {
			return ErrInvalidMessage
		}
		return s.handleCallLeave(ctx, info.UserID, msg.RoomID)
	case "call.cancel":
		if strings.TrimSpace(msg.RoomID) == "" || strings.TrimSpace(msg.ChatID) == "" {
			return ErrInvalidMessage
		}
		return s.handleCallCancel(ctx, info.UserID, msg.RoomID, msg.ChatID)
	case "call.offer", "call.answer", "call.ice":
		if strings.TrimSpace(msg.RoomID) == "" || strings.TrimSpace(msg.ToUser) == "" {
			return ErrInvalidMessage
		}
		return s.handleCallSignal(ctx, info.UserID, msg)
	default:
		return ErrInvalidMessage
	}
}

func (s *gatewayService) handleTyping(ctx context.Context, userID, chatID, msgType string) error {
	members, err := s.members.GetOrFetch(chatID, func() ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ctx = withServiceAuth(ctx)
		resp, err := s.chat.ListMembers(ctx, &chatpb.ListMembersRequest{ChatId: chatID})
		if err != nil {
			return nil, err
		}
		return resp.GetUserIds(), nil
	})
	if err != nil {
		return err
	}
	payload := map[string]interface{}{
		"type":   msgType,
		"chatId": chatID,
		"userId": userID,
	}
	for _, member := range members {
		s.hub.Broadcast(member, payload)
	}
	return nil
}

func (s *gatewayService) handleCallCreate(ctx context.Context, userID, chatID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, userID)
	resp, err := s.call.CreateRoom(ctx, &callpb.CreateRoomRequest{ChatId: chatID})
	if err != nil {
		return err
	}
	roomID := resp.GetRoom().GetId()
	if s.roomMeta != nil && chatID != "" {
		s.roomMeta.Set(roomID, chatID)
	}
	s.hub.Broadcast(userID, map[string]interface{}{
		"type":   "call.created",
		"roomId": roomID,
		"chatId": chatID,
	})
	if chatID != "" {
		members, err := s.members.GetOrFetch(chatID, func() ([]string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			ctx = withServiceAuth(ctx)
			resp, err := s.chat.ListMembers(ctx, &chatpb.ListMembersRequest{ChatId: chatID})
			if err != nil {
				return nil, err
			}
			return resp.GetUserIds(), nil
		})
		if err == nil {
			payload := map[string]interface{}{
				"type":       "call.invite",
				"roomId":     roomID,
				"fromUserId": userID,
				"chatId":     chatID,
			}
			for _, member := range members {
				if member == userID {
					continue
				}
				s.hub.Broadcast(member, payload)
			}
		}
	}
	return s.broadcastRoomParticipants(userID, roomID)
}

func (s *gatewayService) handleCallJoin(ctx context.Context, userID, roomID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, userID)
	if _, err := s.call.JoinRoom(ctx, &callpb.JoinRoomRequest{RoomId: roomID}); err != nil {
		return err
	}
	s.invalidateRoomParticipants(roomID)
	return s.broadcastRoomParticipants(userID, roomID)
}

func (s *gatewayService) handleCallLeave(ctx context.Context, userID, roomID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, userID)
	if _, err := s.call.LeaveRoom(ctx, &callpb.LeaveRoomRequest{RoomId: roomID}); err != nil {
		return err
	}
	s.invalidateRoomParticipants(roomID)
	s.broadcastCallEnded(userID, roomID)
	if s.roomMeta != nil {
		if chatID := s.roomMeta.Get(roomID); chatID != "" {
			_ = s.broadcastCallEndedToChat(userID, roomID, chatID)
		}
	}
	return s.broadcastRoomParticipants(userID, roomID)
}

func (s *gatewayService) handleCallCancel(ctx context.Context, userID, roomID, chatID string) error {
	members, err := s.members.GetOrFetch(chatID, func() ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ctx = withServiceAuth(ctx)
		resp, err := s.chat.ListMembers(ctx, &chatpb.ListMembersRequest{ChatId: chatID})
		if err != nil {
			return nil, err
		}
		return resp.GetUserIds(), nil
	})
	if err != nil {
		return err
	}
	if !containsUser(members, userID) {
		return ErrForbidden
	}
	payload := map[string]interface{}{
		"type":       "call.canceled",
		"roomId":     roomID,
		"fromUserId": userID,
		"chatId":     chatID,
	}
	for _, member := range members {
		if member == userID {
			continue
		}
		s.hub.Broadcast(member, payload)
	}
	return nil
}

func (s *gatewayService) handleCallSignal(ctx context.Context, userID string, msg clientMessage) error {
	participants, err := s.fetchRoomParticipants(userID, msg.RoomID)
	if err != nil {
		return err
	}
	if !containsUser(participants, userID) || !containsUser(participants, msg.ToUser) {
		return ErrForbidden
	}

	payload := map[string]interface{}{
		"type":       msg.Type,
		"roomId":     msg.RoomID,
		"fromUserId": userID,
		"toUserId":   msg.ToUser,
	}
	if msg.Type == "call.offer" || msg.Type == "call.answer" {
		payload["sdp"] = msg.SDP
	} else if msg.Type == "call.ice" {
		payload["candidate"] = msg.Candidate
	}
	s.hub.Broadcast(msg.ToUser, payload)
	return nil
}

func (s *gatewayService) broadcastRoomParticipants(userID, roomID string) error {
	participants, err := s.getRoomParticipants(userID, roomID)
	if err != nil {
		return err
	}
	payload := map[string]interface{}{
		"type":         "call.participants",
		"roomId":       roomID,
		"participants": participants,
	}
	for _, member := range participants {
		s.hub.Broadcast(member, payload)
	}
	return nil
}

func (s *gatewayService) broadcastCallEnded(userID, roomID string) {
	participants, err := s.getRoomParticipants(userID, roomID)
	if err != nil || len(participants) == 0 {
		return
	}
	payload := map[string]interface{}{
		"type":       "call.ended",
		"roomId":     roomID,
		"fromUserId": userID,
	}
	for _, member := range participants {
		if member == userID {
			continue
		}
		s.hub.Broadcast(member, payload)
	}
}

func (s *gatewayService) broadcastCallEndedToChat(userID, roomID, chatID string) error {
	members, err := s.members.GetOrFetch(chatID, func() ([]string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ctx = withServiceAuth(ctx)
		resp, err := s.chat.ListMembers(ctx, &chatpb.ListMembersRequest{ChatId: chatID})
		if err != nil {
			return nil, err
		}
		return resp.GetUserIds(), nil
	})
	if err != nil {
		return err
	}
	payload := map[string]interface{}{
		"type":       "call.ended",
		"roomId":     roomID,
		"fromUserId": userID,
	}
	for _, member := range members {
		if member == userID {
			continue
		}
		s.hub.Broadcast(member, payload)
	}
	return nil
}

func (s *gatewayService) getRoomParticipants(userID, roomID string) ([]string, error) {
	cacheKey := "call:" + roomID
	if s.rooms == nil {
		s.rooms = newMemberCache(5 * time.Second)
	}
	return s.rooms.GetOrFetch(cacheKey, func() ([]string, error) {
		return s.fetchRoomParticipants(userID, roomID)
	})
}

func (s *gatewayService) invalidateRoomParticipants(roomID string) {
	if s.rooms == nil {
		return
	}
	s.rooms.Delete("call:" + roomID)
}

func (s *gatewayService) fetchRoomParticipants(userID, roomID string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctx = withUserAuth(ctx, userID)
	resp, err := s.call.ListParticipants(ctx, &callpb.ListParticipantsRequest{RoomId: roomID})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(resp.GetParticipants()))
	for _, p := range resp.GetParticipants() {
		ids = append(ids, p.GetUserId())
	}
	return ids, nil
}

func (s *gatewayService) markOnline(userID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if s.presence != nil {
		s.presence.MarkOnline(ctx, userID)
	}
	_ = s.broadcastPresence(userID, "online")
}

func (s *gatewayService) markOffline(userID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if s.presence != nil {
		s.presence.MarkOffline(ctx, userID)
	}
	_ = s.broadcastPresence(userID, "offline")
}

func (s *gatewayService) broadcastPresence(userID, status string) error {
	payload := map[string]interface{}{
		"type":   "presence.update",
		"userId": userID,
		"status": status,
	}
	s.hub.BroadcastAll(payload)
	return nil
}

func withServiceAuth(ctx context.Context) context.Context {
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(
		"x-user-id", "gateway",
		"x-role", "service",
	))
}

func withUserAuth(ctx context.Context, userID string) context.Context {
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(
		"x-user-id", userID,
	))
}

func containsUser(users []string, userID string) bool {
	for _, u := range users {
		if u == userID {
			return true
		}
	}
	return false
}

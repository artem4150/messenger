package main

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/example/messenger/pkg/errors"
	"github.com/example/messenger/pkg/grpcutil"
	"github.com/example/messenger/pkg/logger"
	aipb "github.com/example/messenger/proto/ai"
	callpb "github.com/example/messenger/proto/call"
	chatpb "github.com/example/messenger/proto/chat"
	commonpb "github.com/example/messenger/proto/common"
)

const roomTTL = 2 * time.Hour

const redisRoomPrefix = "call:room:"

type Service struct {
	callpb.UnimplementedCallServiceServer
	store Store
	chat  chatpb.ChatServiceClient
	redis *redis.Client
	log   *zap.Logger
}

func NewService(store Store, chat chatpb.ChatServiceClient, redisClient *redis.Client, log *zap.Logger) *Service {
	return &Service{store: store, chat: chat, redis: redisClient, log: log}
}

func (s *Service) CreateRoom(ctx context.Context, req *callpb.CreateRoomRequest) (*callpb.CreateRoomResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}

	chatID := req.GetChatId()
	if chatID != "" {
		if err := s.requireChatMember(ctx, chatID, info.UserID); err != nil {
			return nil, err
		}
	}

	room, err := s.store.CreateRoom(ctx, req.GetRoomId(), chatID, info.UserID)
	if err != nil {
		logger.WithContext(ctx, s.log).Error("create_room_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "create room failed", err))
	}
	if err := s.store.AddParticipant(ctx, room.ID, info.UserID); err != nil {
		logger.WithContext(ctx, s.log).Error("add_participant_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "create room failed", err))
	}
	s.redisAddParticipant(ctx, room.ID, info.UserID)

	return &callpb.CreateRoomResponse{Room: mapRoom(room)}, nil
}

func (s *Service) JoinRoom(ctx context.Context, req *callpb.JoinRoomRequest) (*callpb.JoinRoomResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}

	room, err := s.store.GetRoom(ctx, req.GetRoomId())
	if err != nil {
		if err == ErrRoomNotFound {
			return nil, status.Error(codes.NotFound, "room not found")
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "join room failed", err))
	}
	if room.ChatID != "" {
		if err := s.requireChatMember(ctx, room.ChatID, info.UserID); err != nil {
			return nil, err
		}
	}

	if err := s.store.AddParticipant(ctx, room.ID, info.UserID); err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "join room failed", err))
	}
	s.redisAddParticipant(ctx, room.ID, info.UserID)
	return &callpb.JoinRoomResponse{Ok: true}, nil
}

func (s *Service) LeaveRoom(ctx context.Context, req *callpb.LeaveRoomRequest) (*callpb.LeaveRoomResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if err := s.store.RemoveParticipant(ctx, req.GetRoomId(), info.UserID); err != nil {
		if err == ErrParticipantNot {
			return nil, status.Error(codes.NotFound, "participant not found")
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "leave room failed", err))
	}
	s.redisRemoveParticipant(ctx, req.GetRoomId(), info.UserID)
	if count, err := s.store.CountActiveParticipants(ctx, req.GetRoomId()); err == nil && count == 0 {
		_ = s.store.EndRoom(ctx, req.GetRoomId())
	}
	return &callpb.LeaveRoomResponse{Ok: true}, nil
}

func (s *Service) ListParticipants(ctx context.Context, req *callpb.ListParticipantsRequest) (*callpb.ListParticipantsResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	room, err := s.store.GetRoom(ctx, req.GetRoomId())
	if err != nil {
		if err == ErrRoomNotFound {
			return nil, status.Error(codes.NotFound, "room not found")
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list participants failed", err))
	}
	if room.ChatID != "" {
		if err := s.requireChatMember(ctx, room.ChatID, info.UserID); err != nil {
			return nil, err
		}
	}

	userIDs := s.redisListParticipants(ctx, req.GetRoomId())
	if len(userIDs) == 0 {
		participants, err := s.store.ListParticipants(ctx, req.GetRoomId())
		if err != nil {
			return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list participants failed", err))
		}
		for _, p := range participants {
			userIDs = append(userIDs, p.UserID)
		}
	}

	resp := &callpb.ListParticipantsResponse{}
	for _, userID := range userIDs {
		resp.Participants = append(resp.Participants, &commonpb.Participant{UserId: userID})
	}
	return resp, nil
}

func (s *Service) ListHistory(ctx context.Context, req *callpb.ListHistoryRequest) (*callpb.ListHistoryResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	limit := int(req.GetPagination().GetLimit())
	cursor := req.GetPagination().GetCursor()
	items, nextCursor, err := s.store.ListHistory(ctx, info.UserID, limit, cursor)
	if err != nil {
		if err == ErrInvalidCursor {
			return nil, status.Error(codes.InvalidArgument, "invalid cursor")
		}
		logger.WithContext(ctx, s.log).Error("list_history_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list history failed", err))
	}

	chatMembership := make(map[string]bool)
	resp := &callpb.ListHistoryResponse{NextCursor: nextCursor}
	for _, item := range items {
		if item.Room.ChatID != "" {
			ok, known := chatMembership[item.Room.ChatID]
			if !known {
				if err := s.requireChatMember(ctx, item.Room.ChatID, info.UserID); err != nil {
					chatMembership[item.Room.ChatID] = false
					continue
				}
				chatMembership[item.Room.ChatID] = true
				ok = true
			}
			if !ok {
				continue
			}
		}

		statusText := "incoming"
		if item.Room.CreatedBy == info.UserID {
			statusText = "outgoing"
		} else if !item.Joined && item.Room.EndedAt != nil {
			statusText = "missed"
		}

		endedAt := int64(0)
		if item.Room.EndedAt != nil {
			endedAt = item.Room.EndedAt.Unix()
		}
		resp.Calls = append(resp.Calls, &callpb.CallHistoryItem{
			RoomId:    item.Room.ID,
			ChatId:    item.Room.ChatID,
			CreatedBy: item.Room.CreatedBy,
			CreatedAt: item.Room.CreatedAt.Unix(),
			EndedAt:   endedAt,
			Status:    statusText,
			Joined:    item.Joined,
		})
	}
	return resp, nil
}

func (s *Service) SaveSummary(ctx context.Context, req *callpb.SaveSummaryRequest) (*callpb.SaveSummaryResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetRoomId() == "" {
		return nil, status.Error(codes.InvalidArgument, "room_id required")
	}
	if _, err := s.store.GetRoom(ctx, req.GetRoomId()); err != nil {
		if err == ErrRoomNotFound {
			return nil, status.Error(codes.NotFound, "room not found")
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "get room failed", err))
	}
	if err := s.ensureParticipant(ctx, req.GetRoomId(), info.UserID); err != nil {
		return nil, err
	}

	todos := make([]TodoItem, 0, len(req.GetTodos()))
	for _, item := range req.GetTodos() {
		todos = append(todos, TodoItem{
			Text:     item.GetText(),
			Owner:    item.GetOwner(),
			Priority: item.GetPriority(),
		})
	}
	if err := s.store.SaveSummary(ctx, req.GetRoomId(), info.UserID, req.GetSummary(), todos); err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "save summary failed", err))
	}
	return &callpb.SaveSummaryResponse{Ok: true}, nil
}

func (s *Service) GetSummary(ctx context.Context, req *callpb.GetSummaryRequest) (*callpb.GetSummaryResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetRoomId() == "" {
		return nil, status.Error(codes.InvalidArgument, "room_id required")
	}
	if _, err := s.store.GetRoom(ctx, req.GetRoomId()); err != nil {
		if err == ErrRoomNotFound {
			return nil, status.Error(codes.NotFound, "room not found")
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "get room failed", err))
	}
	if err := s.ensureParticipant(ctx, req.GetRoomId(), info.UserID); err != nil {
		return nil, err
	}

	summary, err := s.store.GetSummary(ctx, req.GetRoomId())
	if err != nil {
		if err == ErrSummaryNotFound {
			return nil, status.Error(codes.NotFound, "summary not found")
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "get summary failed", err))
	}

	resp := &callpb.GetSummaryResponse{
		Summary:   summary.Summary,
		CreatedBy: summary.UserID,
		CreatedAt: summary.CreatedAt.Unix(),
	}
	for _, todo := range summary.Todos {
		resp.Todos = append(resp.Todos, &aipb.TodoItem{
			Text:     todo.Text,
			Owner:    todo.Owner,
			Priority: todo.Priority,
		})
	}
	return resp, nil
}

func (s *Service) requireChatMember(ctx context.Context, chatID, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", userID))
	resp, err := s.chat.ListMembers(ctx, &chatpb.ListMembersRequest{ChatId: chatID})
	if err != nil {
		return status.Error(codes.PermissionDenied, "not a chat member")
	}
	for _, member := range resp.GetUserIds() {
		if member == userID {
			return nil
		}
	}
	return status.Error(codes.PermissionDenied, "not a chat member")
}

func (s *Service) ensureParticipant(ctx context.Context, roomID, userID string) error {
	participants, err := s.store.ListParticipants(ctx, roomID)
	if err != nil {
		return errors.ToStatus(errors.Wrap(errors.CodeInternal, "list participants failed", err))
	}
	for _, p := range participants {
		if p.UserID == userID {
			return nil
		}
	}
	return status.Error(codes.PermissionDenied, "not a participant")
}

func (s *Service) redisAddParticipant(ctx context.Context, roomID, userID string) {
	if s.redis == nil {
		return
	}
	key := redisRoomPrefix + roomID
	_ = s.redis.SAdd(ctx, key, userID).Err()
	_ = s.redis.Expire(ctx, key, roomTTL).Err()
}

func (s *Service) redisRemoveParticipant(ctx context.Context, roomID, userID string) {
	if s.redis == nil {
		return
	}
	key := redisRoomPrefix + roomID
	_ = s.redis.SRem(ctx, key, userID).Err()
}

func (s *Service) redisListParticipants(ctx context.Context, roomID string) []string {
	if s.redis == nil {
		return nil
	}
	key := redisRoomPrefix + roomID
	members, err := s.redis.SMembers(ctx, key).Result()
	if err != nil {
		return nil
	}
	return members
}

func mapRoom(room CallRoom) *commonpb.CallRoom {
	return &commonpb.CallRoom{
		Id:        room.ID,
		ChatId:    room.ChatID,
		OwnerId:   room.CreatedBy,
		Title:     "",
		CreatedAt: room.CreatedAt.Unix(),
	}
}

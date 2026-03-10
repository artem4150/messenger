package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/example/messenger/pkg/errors"
	"github.com/example/messenger/pkg/grpcutil"
	"github.com/example/messenger/pkg/logger"
	chatpb "github.com/example/messenger/proto/chat"
	commonpb "github.com/example/messenger/proto/common"
)

type Service struct {
	chatpb.UnimplementedChatServiceServer
	store Store
	log   *zap.Logger
	nats  *nats.Conn
}

func NewService(store Store, log *zap.Logger, natsConn *nats.Conn) *Service {
	return &Service{store: store, log: log, nats: natsConn}
}

func (s *Service) CreateChat(ctx context.Context, req *chatpb.CreateChatRequest) (*chatpb.CreateChatResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}

	chatType := chatTypeToString(req.GetType())
	if chatType == "" {
		return nil, status.Error(codes.InvalidArgument, "invalid chat type")
	}
	if chatType == "direct" && len(req.GetMemberIds()) != 1 {
		return nil, status.Error(codes.InvalidArgument, "direct chat requires exactly one member")
	}

	if chatType == "direct" {
		peerID := req.GetMemberIds()[0]
		if peerID == info.UserID {
			return nil, status.Error(codes.InvalidArgument, "direct chat requires another user")
		}
		existing, members, err := s.store.FindDirectChat(ctx, info.UserID, peerID)
		if err == nil {
			return &chatpb.CreateChatResponse{Chat: mapChat(existing, members)}, nil
		}
		if err != ErrChatNotFound {
			logger.WithContext(ctx, s.log).Error("find_direct_chat_failed", zap.Error(err))
			return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "find chat failed", err))
		}
	}

	chat, members, err := s.store.CreateChat(ctx, chatType, strings.TrimSpace(req.GetTitle()), info.UserID, req.GetMemberIds())
	if err != nil {
		logger.WithContext(ctx, s.log).Error("create_chat_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "create chat failed", err))
	}

	return &chatpb.CreateChatResponse{Chat: mapChat(chat, members)}, nil
}

func (s *Service) ListChats(ctx context.Context, req *chatpb.ListChatsRequest) (*chatpb.ListChatsResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	limit := int(req.GetPagination().GetLimit())
	chats, nextCursor, err := s.store.ListChats(ctx, info.UserID, limit, req.GetPagination().GetCursor())
	if err != nil {
		logger.WithContext(ctx, s.log).Error("list_chats_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list chats failed", err))
	}

	chatIDs := make([]string, 0, len(chats))
	for _, chat := range chats {
		chatIDs = append(chatIDs, chat.ID)
	}
	members, err := s.store.ListMembers(ctx, chatIDs)
	if err != nil {
		logger.WithContext(ctx, s.log).Error("list_members_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list chats failed", err))
	}

	memberMap := make(map[string][]ChatMember)
	for _, member := range members {
		memberMap[member.ChatID] = append(memberMap[member.ChatID], member)
	}

	resp := &chatpb.ListChatsResponse{NextCursor: nextCursor}
	for _, chat := range chats {
		resp.Chats = append(resp.Chats, mapChat(chat, memberMap[chat.ID]))
	}
	return resp, nil
}

func (s *Service) SendMessage(ctx context.Context, req *chatpb.SendMessageRequest) (*chatpb.SendMessageResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetChatId() == "" {
		return nil, status.Error(codes.InvalidArgument, "chat_id required")
	}
	kind := messageKindToString(req.GetKind())
	if kind == "" {
		return nil, status.Error(codes.InvalidArgument, "invalid message kind")
	}
	if kind == "text" && strings.TrimSpace(req.GetText()) == "" {
		return nil, status.Error(codes.InvalidArgument, "text required")
	}
	if kind == "voice" && strings.TrimSpace(req.GetMediaUrl()) == "" {
		return nil, status.Error(codes.InvalidArgument, "media_url required")
	}

	if _, err := s.store.GetMemberRole(ctx, req.GetChatId(), info.UserID); err != nil {
		return nil, status.Error(codes.PermissionDenied, "not a member")
	}

	message, err := s.store.CreateMessage(ctx, req.GetChatId(), info.UserID, kind, req.GetText(), req.GetMediaUrl(), req.GetClientMessageId())
	if err != nil {
		logger.WithContext(ctx, s.log).Error("send_message_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "send message failed", err))
	}
	s.publishMessageCreated(ctx, message)
	return &chatpb.SendMessageResponse{Message: mapMessage(message, false)}, nil
}

func (s *Service) ListMessages(ctx context.Context, req *chatpb.ListMessagesRequest) (*chatpb.ListMessagesResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetChatId() == "" {
		return nil, status.Error(codes.InvalidArgument, "chat_id required")
	}
	if _, err := s.store.GetMemberRole(ctx, req.GetChatId(), info.UserID); err != nil {
		return nil, status.Error(codes.PermissionDenied, "not a member")
	}

	limit := int(req.GetPagination().GetLimit())
	messages, nextCursor, err := s.store.ListMessages(ctx, req.GetChatId(), limit, req.GetPagination().GetCursor())
	if err != nil {
		logger.WithContext(ctx, s.log).Error("list_messages_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list messages failed", err))
	}

	var otherReadAt time.Time
	members, err := s.store.ListMembers(ctx, []string{req.GetChatId()})
	if err == nil && len(members) == 2 {
		for _, member := range members {
			if member.UserID != info.UserID {
				otherReadAt, _ = s.store.GetReadAt(ctx, req.GetChatId(), member.UserID)
				break
			}
		}
	}

	resp := &chatpb.ListMessagesResponse{NextCursor: nextCursor}
	for _, msg := range messages {
		read := false
		if msg.SenderID != info.UserID {
			read = true
		} else if !otherReadAt.IsZero() && !msg.CreatedAt.After(otherReadAt) {
			read = true
		}
		resp.Messages = append(resp.Messages, mapMessage(msg, read))
	}
	return resp, nil
}

func (s *Service) ListMembers(ctx context.Context, req *chatpb.ListMembersRequest) (*chatpb.ListMembersResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetChatId() == "" {
		return nil, status.Error(codes.InvalidArgument, "chat_id required")
	}
	if info.Role != "service" {
		if _, err := s.store.GetMemberRole(ctx, req.GetChatId(), info.UserID); err != nil {
			return nil, status.Error(codes.PermissionDenied, "not a member")
		}
	}
	members, err := s.store.ListMembers(ctx, []string{req.GetChatId()})
	if err != nil {
		logger.WithContext(ctx, s.log).Error("list_members_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list members failed", err))
	}
	resp := &chatpb.ListMembersResponse{}
	for _, member := range members {
		resp.UserIds = append(resp.UserIds, member.UserID)
	}
	return resp, nil
}

func (s *Service) AddMember(ctx context.Context, req *chatpb.AddMemberRequest) (*chatpb.AddMemberResponse, error) {
	_, err := s.updateMember(ctx, req.GetChatId(), req.GetUserId(), true)
	if err != nil {
		return nil, err
	}
	return &chatpb.AddMemberResponse{Ok: true}, nil
}

func (s *Service) RemoveMember(ctx context.Context, req *chatpb.RemoveMemberRequest) (*chatpb.RemoveMemberResponse, error) {
	_, err := s.updateMember(ctx, req.GetChatId(), req.GetUserId(), false)
	if err != nil {
		return nil, err
	}
	return &chatpb.RemoveMemberResponse{Ok: true}, nil
}

func (s *Service) MarkRead(ctx context.Context, req *chatpb.MarkReadRequest) (*chatpb.MarkReadResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetChatId() == "" {
		return nil, status.Error(codes.InvalidArgument, "chat_id required")
	}
	if _, err := s.store.GetMemberRole(ctx, req.GetChatId(), info.UserID); err != nil {
		return nil, status.Error(codes.PermissionDenied, "not a member")
	}
	readAt := time.Unix(req.GetReadAt(), 0).UTC()
	if readAt.IsZero() {
		readAt = time.Now().UTC()
	}
	if err := s.store.MarkRead(ctx, req.GetChatId(), info.UserID, readAt); err != nil {
		logger.WithContext(ctx, s.log).Error("mark_read_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "mark read failed", err))
	}
	return &chatpb.MarkReadResponse{Ok: true, ReadAt: readAt.Unix()}, nil
}

func (s *Service) updateMember(ctx context.Context, chatID, userID string, add bool) (*commonpb.Empty, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if chatID == "" || userID == "" {
		return nil, status.Error(codes.InvalidArgument, "chat_id and user_id required")
	}
	role, err := s.store.GetMemberRole(ctx, chatID, info.UserID)
	if err != nil {
		return nil, status.Error(codes.PermissionDenied, "not a member")
	}
	if add || userID != info.UserID {
		if role != "owner" && role != "admin" {
			return nil, status.Error(codes.PermissionDenied, "insufficient role")
		}
	}

	if add {
		err = s.store.AddMember(ctx, chatID, userID, "member")
	} else {
		err = s.store.RemoveMember(ctx, chatID, userID)
	}
	if err != nil {
		if err == ErrChatNotFound || err == ErrMemberNotFound {
			return nil, status.Error(codes.NotFound, "chat or member not found")
		}
		if err == ErrMemberExists {
			return nil, status.Error(codes.AlreadyExists, "member exists")
		}
		logger.WithContext(ctx, s.log).Error("member_update_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "member update failed", err))
	}

	return &commonpb.Empty{}, nil
}

func mapChat(chat Chat, members []ChatMember) *commonpb.Chat {
	protoMembers := make([]*commonpb.ChatMember, 0, len(members))
	for _, member := range members {
		protoMembers = append(protoMembers, &commonpb.ChatMember{
			User:     &commonpb.User{Id: member.UserID},
			Role:     memberRoleToProto(member.Role),
			JoinedAt: member.JoinedAt.Unix(),
		})
	}
	return &commonpb.Chat{
		Id:        chat.ID,
		Type:      chatTypeToProto(chat.Type),
		Title:     chat.Title,
		CreatedBy: chat.CreatedBy,
		Members:   protoMembers,
		CreatedAt: chat.CreatedAt.Unix(),
	}
}

func mapMessage(message Message, read bool) *commonpb.Message {
	return &commonpb.Message{
		Id:              message.ID,
		ChatId:          message.ChatID,
		SenderId:        message.SenderID,
		Kind:            messageKindToProto(message.Kind),
		Text:            message.Text,
		MediaUrl:        message.MediaURL,
		CreatedAt:       message.CreatedAt.Unix(),
		ClientMessageId: message.ClientMsgID,
		Read:            read,
	}
}

func chatTypeToString(chatType commonpb.ChatType) string {
	switch chatType {
	case commonpb.ChatType_CHAT_TYPE_DIRECT:
		return "direct"
	case commonpb.ChatType_CHAT_TYPE_GROUP:
		return "group"
	default:
		return ""
	}
}

func chatTypeToProto(chatType string) commonpb.ChatType {
	switch chatType {
	case "direct":
		return commonpb.ChatType_CHAT_TYPE_DIRECT
	case "group":
		return commonpb.ChatType_CHAT_TYPE_GROUP
	default:
		return commonpb.ChatType_CHAT_TYPE_UNSPECIFIED
	}
}

func memberRoleToProto(role string) commonpb.MemberRole {
	switch role {
	case "owner":
		return commonpb.MemberRole_MEMBER_ROLE_OWNER
	case "admin":
		return commonpb.MemberRole_MEMBER_ROLE_ADMIN
	case "member":
		return commonpb.MemberRole_MEMBER_ROLE_MEMBER
	default:
		return commonpb.MemberRole_MEMBER_ROLE_UNSPECIFIED
	}
}

func messageKindToString(kind commonpb.MessageKind) string {
	switch kind {
	case commonpb.MessageKind_MESSAGE_KIND_TEXT:
		return "text"
	case commonpb.MessageKind_MESSAGE_KIND_VOICE:
		return "voice"
	default:
		return ""
	}
}

func messageKindToProto(kind string) commonpb.MessageKind {
	switch kind {
	case "text":
		return commonpb.MessageKind_MESSAGE_KIND_TEXT
	case "voice":
		return commonpb.MessageKind_MESSAGE_KIND_VOICE
	default:
		return commonpb.MessageKind_MESSAGE_KIND_UNSPECIFIED
	}
}

func (s *Service) publishMessageCreated(ctx context.Context, msg Message) {
	if s.nats == nil {
		return
	}
	payload := map[string]interface{}{
		"chat_id":           msg.ChatID,
		"message_id":        msg.ID,
		"sender_id":         msg.SenderID,
		"created_at":        msg.CreatedAt.Unix(),
		"text":              msg.Text,
		"kind":              msg.Kind,
		"media_url":         msg.MediaURL,
		"client_message_id": msg.ClientMsgID,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		logger.WithContext(ctx, s.log).Warn("nats_payload_failed", zap.Error(err))
		return
	}
	if err := s.nats.Publish("chat.message.created", data); err != nil {
		logger.WithContext(ctx, s.log).Warn("nats_publish_failed", zap.Error(err))
	}
}

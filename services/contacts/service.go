package main

import (
	"context"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/example/messenger/pkg/errors"
	"github.com/example/messenger/pkg/grpcutil"
	"github.com/example/messenger/pkg/logger"
	contactspb "github.com/example/messenger/proto/contacts"
)

type Service struct {
	contactspb.UnimplementedContactsServiceServer
	store Store
	log   *zap.Logger
}

func NewService(store Store, log *zap.Logger) *Service {
	return &Service{store: store, log: log}
}

func (s *Service) AddContact(ctx context.Context, req *contactspb.AddContactRequest) (*contactspb.AddContactResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetContactId() == "" {
		return nil, status.Error(codes.InvalidArgument, "contact_id required")
	}
	if err := s.store.AddContact(ctx, info.UserID, req.GetContactId()); err != nil {
		logger.WithContext(ctx, s.log).Error("add_contact_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "add contact failed", err))
	}
	return &contactspb.AddContactResponse{Ok: true}, nil
}

func (s *Service) RemoveContact(ctx context.Context, req *contactspb.RemoveContactRequest) (*contactspb.RemoveContactResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetContactId() == "" {
		return nil, status.Error(codes.InvalidArgument, "contact_id required")
	}
	if err := s.store.RemoveContact(ctx, info.UserID, req.GetContactId()); err != nil {
		if err == ErrContactMissing {
			return nil, status.Error(codes.NotFound, "contact not found")
		}
		logger.WithContext(ctx, s.log).Error("remove_contact_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "remove contact failed", err))
	}
	return &contactspb.RemoveContactResponse{Ok: true}, nil
}

func (s *Service) BlockUser(ctx context.Context, req *contactspb.BlockUserRequest) (*contactspb.BlockUserResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id required")
	}
	if err := s.store.BlockUser(ctx, info.UserID, req.GetUserId()); err != nil {
		logger.WithContext(ctx, s.log).Error("block_user_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "block user failed", err))
	}
	return &contactspb.BlockUserResponse{Ok: true}, nil
}

func (s *Service) UnblockUser(ctx context.Context, req *contactspb.UnblockUserRequest) (*contactspb.UnblockUserResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id required")
	}
	if err := s.store.UnblockUser(ctx, info.UserID, req.GetUserId()); err != nil {
		if err == ErrContactMissing {
			return nil, status.Error(codes.NotFound, "contact not found")
		}
		logger.WithContext(ctx, s.log).Error("unblock_user_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "unblock user failed", err))
	}
	return &contactspb.UnblockUserResponse{Ok: true}, nil
}

func (s *Service) ListContacts(ctx context.Context, req *contactspb.ListContactsRequest) (*contactspb.ListContactsResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	limit := int(req.GetPagination().GetLimit())
	contacts, nextCursor, err := s.store.ListContacts(ctx, info.UserID, limit, req.GetPagination().GetCursor())
	if err != nil {
		logger.WithContext(ctx, s.log).Error("list_contacts_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "list contacts failed", err))
	}
	resp := &contactspb.ListContactsResponse{NextCursor: nextCursor}
	for _, c := range contacts {
		resp.Contacts = append(resp.Contacts, &contactspb.Contact{
			UserId:      c.ContactID,
			DisplayName: c.DisplayName,
			Email:       c.Email,
			Status:      c.Status,
		})
	}
	return resp, nil
}

func (s *Service) SearchUsers(ctx context.Context, req *contactspb.SearchUsersRequest) (*contactspb.SearchUsersResponse, error) {
	info, ok := grpcutil.AuthFromContext(ctx)
	if !ok || info.UserID == "" {
		return nil, status.Error(codes.Unauthenticated, "missing auth")
	}
	query := strings.TrimSpace(req.GetQuery())
	if query == "" {
		return nil, status.Error(codes.InvalidArgument, "query required")
	}
	limit := int(req.GetPagination().GetLimit())
	users, nextCursor, err := s.store.SearchUsers(ctx, query, limit, req.GetPagination().GetCursor())
	if err != nil {
		logger.WithContext(ctx, s.log).Error("search_users_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "search users failed", err))
	}
	resp := &contactspb.SearchUsersResponse{NextCursor: nextCursor}
	for _, u := range users {
		resp.Users = append(resp.Users, &contactspb.Contact{
			UserId:      u.ContactID,
			DisplayName: u.DisplayName,
			Email:       u.Email,
			Status:      u.Status,
		})
	}
	return resp, nil
}

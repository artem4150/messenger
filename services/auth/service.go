package main

import (
	"context"
	"expvar"
	"net/mail"
	"time"

	stdErrors "errors"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/example/messenger/pkg/errors"
	"github.com/example/messenger/pkg/jwt"
	"github.com/example/messenger/pkg/logger"
	authpb "github.com/example/messenger/proto/auth"
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 7 * 24 * time.Hour
	bcryptCost = 12
)

type Metrics struct {
	RegisterTotal *expvar.Int
	LoginTotal    *expvar.Int
	RefreshTotal  *expvar.Int
	ValidateTotal *expvar.Int
}

func NewMetrics() *Metrics {
	return &Metrics{
		RegisterTotal: expvar.NewInt("auth_register_total"),
		LoginTotal:    expvar.NewInt("auth_login_total"),
		RefreshTotal:  expvar.NewInt("auth_refresh_total"),
		ValidateTotal: expvar.NewInt("auth_validate_total"),
	}
}

type Service struct {
	authpb.UnimplementedAuthServiceServer
	store     Store
	jwtSecret string
	log       *zap.Logger
	metrics   *Metrics
}

func NewService(store Store, jwtSecret string, log *zap.Logger, metrics *Metrics) *Service {
	return &Service{store: store, jwtSecret: jwtSecret, log: log, metrics: metrics}
}

func (s *Service) Register(ctx context.Context, req *authpb.RegisterRequest) (*authpb.RegisterResponse, error) {
	s.inc(s.metrics.RegisterTotal)
	if err := validateEmail(req.GetEmail()); err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeInvalid, "invalid email"))
	}
	if err := validatePassword(req.GetPassword()); err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeInvalid, "invalid password"))
	}
	if req.GetDisplayName() == "" {
		return nil, errors.ToStatus(errors.WithCode(nil, errors.CodeInvalid, "display name required"))
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.GetPassword()), bcryptCost)
	if err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "password hashing failed", err))
	}

	user, err := s.store.CreateUser(ctx, req.GetEmail(), string(hash), req.GetDisplayName())
	if err != nil {
		if stdErrors.Is(err, ErrUserExists) {
			return nil, errors.ToStatus(errors.WithCode(err, errors.CodeInvalid, "email already exists"))
		}
		logger.WithContext(ctx, s.log).Error("register_failed", zap.Error(err))
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "register failed", err))
	}

	return &authpb.RegisterResponse{UserId: user.ID}, nil
}

func (s *Service) Login(ctx context.Context, req *authpb.LoginRequest) (*authpb.LoginResponse, error) {
	s.inc(s.metrics.LoginTotal)
	if err := validateEmail(req.GetEmail()); err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeInvalid, "invalid email"))
	}
	if req.GetPassword() == "" {
		return nil, errors.ToStatus(errors.WithCode(nil, errors.CodeInvalid, "password required"))
	}

	user, err := s.store.GetUserByEmail(ctx, req.GetEmail())
	if err != nil {
		if stdErrors.Is(err, ErrUserNotFound) {
			return nil, errors.ToStatus(errors.WithCode(err, errors.CodeUnauthorized, "invalid credentials"))
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "login failed", err))
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.GetPassword())); err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeUnauthorized, "invalid credentials"))
	}

	access, refresh, err := s.issueTokens(ctx, user.ID, "member")
	if err != nil {
		return nil, err
	}
	return &authpb.LoginResponse{AccessToken: access, RefreshToken: refresh}, nil
}

func (s *Service) Refresh(ctx context.Context, req *authpb.RefreshRequest) (*authpb.RefreshResponse, error) {
	s.inc(s.metrics.RefreshTotal)
	claims, err := jwt.ParseRefresh(s.jwtSecret, req.GetRefreshToken())
	if err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeUnauthorized, "invalid refresh token"))
	}

	newRefresh, err := jwt.GenerateRefresh(s.jwtSecret, claims.UserID, claims.Role, refreshTTL)
	if err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "refresh token generation failed", err))
	}
	userID, err := s.store.RotateRefreshToken(ctx, req.GetRefreshToken(), newRefresh)
	if err != nil {
		if stdErrors.Is(err, ErrRefreshTokenMissing) || stdErrors.Is(err, ErrRefreshTokenRevoked) {
			return nil, errors.ToStatus(errors.WithCode(err, errors.CodeUnauthorized, "refresh token invalid"))
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "refresh failed", err))
	}
	if userID != claims.UserID {
		return nil, errors.ToStatus(errors.WithCode(nil, errors.CodeUnauthorized, "refresh token mismatch"))
	}

	access, err := jwt.GenerateAccess(s.jwtSecret, claims.UserID, claims.Role, accessTTL)
	if err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "access token generation failed", err))
	}

	return &authpb.RefreshResponse{AccessToken: access, RefreshToken: newRefresh}, nil
}
func (s *Service) Validate(ctx context.Context, req *authpb.ValidateRequest) (*authpb.ValidateResponse, error) {
	s.inc(s.metrics.ValidateTotal)
	claims, err := jwt.ParseAccess(s.jwtSecret, req.GetAccessToken())
	if err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeUnauthorized, "invalid access token"))
	}
	return &authpb.ValidateResponse{
		UserId: claims.UserID,
		Claims: map[string]string{"role": claims.Role},
	}, nil
}

func (s *Service) GetProfile(ctx context.Context, req *authpb.GetProfileRequest) (*authpb.ProfileResponse, error) {
	user, err := s.store.GetUserByID(ctx, req.GetUserId())
	if err != nil {
		if stdErrors.Is(err, ErrUserNotFound) {
			return nil, errors.ToStatus(errors.WithCode(err, errors.CodeNotFound, "user not found"))
		}
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "failed to get profile", err))
	}
	return &authpb.ProfileResponse{
		UserId:      user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		CreatedAt:   user.CreatedAt.Unix(),
	}, nil
}

func (s *Service) UpdateProfile(ctx context.Context, req *authpb.UpdateProfileRequest) (*authpb.ProfileResponse, error) {
	if err := s.store.UpdateUser(ctx, req.GetUserId(), req.GetDisplayName(), req.GetAvatarUrl()); err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "failed to update profile", err))
	}
	return s.GetProfile(ctx, &authpb.GetProfileRequest{UserId: req.GetUserId()})
}

func (s *Service) ChangePassword(ctx context.Context, req *authpb.ChangePasswordRequest) (*authpb.ChangePasswordResponse, error) {
	user, err := s.store.GetUserByID(ctx, req.GetUserId())
	if err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeNotFound, "user not found"))
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.GetOldPassword())); err != nil {
		return nil, errors.ToStatus(errors.WithCode(err, errors.CodeUnauthorized, "invalid old password"))
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.GetNewPassword()), bcryptCost)
	if err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "password hashing failed", err))
	}
	if err := s.store.UpdatePassword(ctx, req.GetUserId(), string(newHash)); err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "failed to update password", err))
	}
	return &authpb.ChangePasswordResponse{}, nil
}

func (s *Service) SaveSummary(ctx context.Context, req *authpb.SaveSummaryRequest) (*authpb.SaveSummaryResponse, error) {
	sm, err := s.store.SaveSummary(ctx, req.GetUserId(), req.GetKind(), req.GetTitle(), req.GetContent())
	if err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "failed to save summary", err))
	}
	return &authpb.SaveSummaryResponse{
		Summary: &authpb.UserSummary{
			Id:        sm.ID,
			UserId:    sm.UserID,
			Kind:      sm.Kind,
			Title:     sm.Title,
			Content:   sm.Content,
			CreatedAt: sm.CreatedAt.Unix(),
		},
	}, nil
}

func (s *Service) ListSummaries(ctx context.Context, req *authpb.ListSummariesRequest) (*authpb.ListSummariesResponse, error) {
	sums, err := s.store.ListSummaries(ctx, req.GetUserId())
	if err != nil {
		return nil, errors.ToStatus(errors.Wrap(errors.CodeInternal, "failed to list summaries", err))
	}
	var res []*authpb.UserSummary
	for _, sm := range sums {
		res = append(res, &authpb.UserSummary{
			Id:        sm.ID,
			UserId:    sm.UserID,
			Kind:      sm.Kind,
			Title:     sm.Title,
			Content:   sm.Content,
			CreatedAt: sm.CreatedAt.Unix(),
		})
	}
	return &authpb.ListSummariesResponse{Summaries: res}, nil
}

func (s *Service) issueTokens(ctx context.Context, userID, role string) (string, string, error) {
	access, err := jwt.GenerateAccess(s.jwtSecret, userID, role, accessTTL)
	if err != nil {
		return "", "", errors.ToStatus(errors.Wrap(errors.CodeInternal, "access token generation failed", err))
	}
	refresh, err := jwt.GenerateRefresh(s.jwtSecret, userID, role, refreshTTL)
	if err != nil {
		return "", "", errors.ToStatus(errors.Wrap(errors.CodeInternal, "refresh token generation failed", err))
	}
	if err := s.store.CreateRefreshToken(ctx, userID, refresh); err != nil {
		return "", "", errors.ToStatus(errors.Wrap(errors.CodeInternal, "refresh token storage failed", err))
	}
	return access, refresh, nil
}

func (s *Service) inc(counter *expvar.Int) {
	if counter == nil {
		return
	}
	counter.Add(1)
}

func validateEmail(email string) error {
	_, err := mail.ParseAddress(email)
	return err
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return stdErrors.New("password too short")
	}
	return nil
}

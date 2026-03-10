package grpcutil

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/example/messenger/pkg/logger"
	"github.com/example/messenger/pkg/tracing"
)

type authKey struct{}

type AuthInfo struct {
	UserID string
	Role   string
}

func WithAuth(ctx context.Context, info AuthInfo) context.Context {
	return context.WithValue(ctx, authKey{}, info)
}

func AuthFromContext(ctx context.Context) (AuthInfo, bool) {
	v := ctx.Value(authKey{})
	info, ok := v.(AuthInfo)
	return info, ok
}

func UnaryServerInterceptor(log *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		start := time.Now()
		defer func() {
			if r := recover(); r != nil {
				err = status.Error(codes.Internal, "panic")
			}
			logger.WithContext(ctx, log).Info("grpc_request",
				zap.String("method", info.FullMethod),
				zap.Duration("duration", time.Since(start)),
				zap.Error(err),
			)
		}()

		ctx = attachIDs(ctx)
		ctx = attachAuth(ctx)

		return handler(ctx, req)
	}
}

func attachIDs(ctx context.Context) context.Context {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		md = metadata.MD{}
	}
	traceID := first(md.Get("x-trace-id"))
	if traceID == "" {
		traceID = uuid.NewString()
	}
	requestID := first(md.Get("x-request-id"))
	if requestID == "" {
		requestID = uuid.NewString()
	}
	ctx = tracing.WithTraceID(ctx, traceID)
	ctx = tracing.WithRequestID(ctx, requestID)
	return ctx
}

func attachAuth(ctx context.Context) context.Context {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ctx
	}
	info := AuthInfo{
		UserID: first(md.Get("x-user-id")),
		Role:   first(md.Get("x-role")),
	}
	if info.UserID == "" && info.Role == "" {
		return ctx
	}
	return WithAuth(ctx, info)
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

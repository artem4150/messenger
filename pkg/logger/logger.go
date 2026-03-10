package logger

import (
	"context"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/example/messenger/pkg/tracing"
)

func New(service string) (*zap.Logger, error) {
	cfg := zap.NewProductionConfig()
	cfg.Encoding = "json"
	cfg.EncoderConfig.TimeKey = "ts"
	cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	cfg.InitialFields = map[string]interface{}{"service": service}
	if lvl := os.Getenv("LOG_LEVEL"); lvl != "" {
		if err := cfg.Level.UnmarshalText([]byte(lvl)); err == nil {
			cfg.Level.SetLevel(cfg.Level.Level())
		}
	}
	return cfg.Build()
}

func WithContext(ctx context.Context, log *zap.Logger) *zap.Logger {
	traceID := tracing.TraceIDFromContext(ctx)
	requestID := tracing.RequestIDFromContext(ctx)
	fields := make([]zap.Field, 0, 2)
	if traceID != "" {
		fields = append(fields, zap.String("trace_id", traceID))
	}
	if requestID != "" {
		fields = append(fields, zap.String("request_id", requestID))
	}
	if len(fields) == 0 {
		return log
	}
	return log.With(fields...)
}

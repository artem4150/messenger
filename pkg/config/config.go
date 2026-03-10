package config

import (
	"errors"
	"fmt"

	"github.com/caarlos0/env/v10"
)

type Base struct {
	Env           string `env:"ENV" envDefault:"dev"`
	HTTPPort      string `env:"HTTP_PORT" envDefault:"8080"`
	GRPCPort      string `env:"GRPC_PORT" envDefault:"9090"`
	PostgresDSN   string `env:"POSTGRES_DSN" envDefault:"postgres://postgres:postgres@postgres:5432/messenger?sslmode=disable"`
	RedisAddr     string `env:"REDIS_ADDR" envDefault:"redis:6379"`
	NATSURL       string `env:"NATS_URL" envDefault:"nats://nats:4222"`
	MinioEndpoint string `env:"MINIO_ENDPOINT" envDefault:"minio:9000"`
	JWTSecret     string `env:"JWT_SECRET" envDefault:"dev-secret"`
}

func (b Base) Validate() error {
	if b.JWTSecret == "" {
		return errors.New("JWT_SECRET is required")
	}
	if b.Env != "dev" && b.JWTSecret == "dev-secret" {
		return errors.New("JWT_SECRET must not be 'dev-secret' outside dev environment")
	}
	if len(b.JWTSecret) < 16 && b.Env != "dev" {
		return errors.New("JWT_SECRET must be at least 16 characters in non-dev environments")
	}
	if b.HTTPPort == "" {
		return errors.New("HTTP_PORT is required")
	}
	if b.GRPCPort == "" {
		return errors.New("GRPC_PORT is required")
	}
	return nil
}

type Validator interface {
	Validate() error
}

func Load[T any]() (T, error) {
	var cfg T
	if err := env.Parse(&cfg); err != nil {
		return cfg, err
	}
	if v, ok := any(cfg).(Validator); ok {
		if err := v.Validate(); err != nil {
			return cfg, fmt.Errorf("config validation failed: %w", err)
		}
	}
	return cfg, nil
}

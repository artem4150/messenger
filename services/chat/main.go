package main

import (
	"context"
	"net"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"github.com/example/messenger/pkg/config"
	"github.com/example/messenger/pkg/grpcutil"
	"github.com/example/messenger/pkg/logger"
	chatpb "github.com/example/messenger/proto/chat"
)

type chatConfig struct {
	config.Base
}

func main() {
	cfg, err := config.Load[chatConfig]()
	if err != nil {
		panic(err)
	}
	log, err := logger.New("chat")
	if err != nil {
		panic(err)
	}
	defer log.Sync()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.PostgresDSN)
	if err != nil {
		panic(err)
	}
	defer pool.Close()

	nc, err := nats.Connect(cfg.NATSURL)
	if err != nil {
		panic(err)
	}
	defer nc.Close()

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		panic(err)
	}

	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcutil.UnaryServerInterceptor(log)))
	store := NewPostgresStore(pool)
	service := NewService(store, log, nc)
	chatpb.RegisterChatServiceServer(grpcServer, service)
	reflection.Register(grpcServer)

	log.Info("chat service started", zap.String("grpc_port", cfg.GRPCPort))
	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("grpc_server_failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Info("shutting down chat...")
	grpcServer.GracefulStop()
	log.Info("chat stopped")
}

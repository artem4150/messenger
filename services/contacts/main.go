package main

import (
	"context"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/example/messenger/pkg/config"
	"github.com/example/messenger/pkg/grpcutil"
	"github.com/example/messenger/pkg/logger"
	contactspb "github.com/example/messenger/proto/contacts"
)

type contactsConfig struct {
	config.Base
}

func main() {
	cfg, err := config.Load[contactsConfig]()
	if err != nil {
		panic(err)
	}
	log, err := logger.New("contacts")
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

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		panic(err)
	}

	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcutil.UnaryServerInterceptor(log)))
	service := NewService(NewPostgresStore(pool), log)
	contactspb.RegisterContactsServiceServer(grpcServer, service)

	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("contacts", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthSrv)
	reflection.Register(grpcServer)

	log.Info("contacts service started", zap.String("grpc_port", cfg.GRPCPort))
	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("grpc_server_failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Info("shutting down contacts...")
	grpcServer.GracefulStop()
	log.Info("contacts stopped")
}

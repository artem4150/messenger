package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/example/messenger/pkg/config"
	"github.com/example/messenger/pkg/grpcutil"
	"github.com/example/messenger/pkg/logger"
	callpb "github.com/example/messenger/proto/call"
	chatpb "github.com/example/messenger/proto/chat"
)

type callConfig struct {
	config.Base
	MetricsPort string `env:"METRICS_PORT" envDefault:"9096"`
	ChatAddr    string `env:"CHAT_GRPC_ADDR" envDefault:"chat:9090"`
}

func main() {
	cfg, err := config.Load[callConfig]()
	if err != nil {
		panic(err)
	}
	log, err := logger.New("call")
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

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer redisClient.Close()

	chatConn, err := grpc.NewClient(cfg.ChatAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer chatConn.Close()
	chatClient := chatpb.NewChatServiceClient(chatConn)

	go startHealthServer(log, cfg.MetricsPort)

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		panic(err)
	}

	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcutil.UnaryServerInterceptor(log)))
	store := NewPostgresStore(pool)
	service := NewService(store, chatClient, redisClient, log)
	callpb.RegisterCallServiceServer(grpcServer, service)

	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("call", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthSrv)
	reflection.Register(grpcServer)

	log.Info("call service started", zap.String("grpc_port", cfg.GRPCPort))
	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("grpc_server_failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Info("shutting down call...")
	grpcServer.GracefulStop()
	log.Info("call stopped")
}

func startHealthServer(log *zap.Logger, port string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("health_server_failed", zap.Error(err))
	}
}

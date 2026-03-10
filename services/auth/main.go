package main

import (
	"context"
	"expvar"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/messenger/pkg/config"
	"github.com/example/messenger/pkg/grpcutil"
	"github.com/example/messenger/pkg/logger"
	authpb "github.com/example/messenger/proto/auth"
)

type authConfig struct {
	config.Base
	MetricsPort string `env:"METRICS_PORT" envDefault:"9091"`
}

func main() {
	cfg, err := config.Load[authConfig]()
	if err != nil {
		panic(err)
	}
	log, err := logger.New("auth")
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

	store := NewPostgresStore(pool)
	metrics := NewMetrics()
	service := NewService(store, cfg.JWTSecret, log, metrics)

	go startMetricsServer(log, cfg.MetricsPort)

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		panic(err)
	}

	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcutil.UnaryServerInterceptor(log)))
	authpb.RegisterAuthServiceServer(grpcServer, service)
	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("auth", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthSrv)
	reflection.Register(grpcServer)

	log.Info("auth service started", zap.String("grpc_port", cfg.GRPCPort))
	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("grpc_server_failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Info("shutting down auth...")
	grpcServer.GracefulStop()
	log.Info("auth stopped")
}

func startMetricsServer(log *zap.Logger, port string) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", expvar.Handler())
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
		log.Error("metrics_server_failed", zap.Error(err))
	}
}

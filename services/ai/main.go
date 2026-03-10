package main

import (
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/example/messenger/pkg/config"
	"github.com/example/messenger/pkg/logger"
	aipb "github.com/example/messenger/proto/ai"
)

type aiConfig struct {
	config.Base
	AIProvider           string  `env:"AI_PROVIDER" envDefault:"auto"`
	GeminiAPIKey         string  `env:"GEMINI_API_KEY"`
	GeminiModel          string  `env:"GEMINI_MODEL" envDefault:"gemini-1.5-flash"`
	OpenAIAPIKey         string  `env:"OPENAI_API_KEY"`
	OpenAIModel          string  `env:"OPENAI_MODEL" envDefault:"gpt-4o-mini"`
	OpenAIBaseURL        string  `env:"OPENAI_BASE_URL" envDefault:"https://api.openai.com/v1/chat/completions"`
	OpenAITimeoutSeconds int     `env:"OPENAI_TIMEOUT_SECONDS" envDefault:"20"`
	OpenAIMaxTokens      int     `env:"OPENAI_MAX_TOKENS" envDefault:"120"`
	OpenAITemperature    float64 `env:"OPENAI_TEMPERATURE" envDefault:"0.4"`
	OpenAIResponseFormat string  `env:"OPENAI_RESPONSE_FORMAT" envDefault:"json_object"`
}

func main() {
	cfg, err := config.Load[aiConfig]()
	if err != nil {
		panic(err)
	}
	log, err := logger.New("ai")
	if err != nil {
		panic(err)
	}
	defer log.Sync()

	var provider LLMProvider
	selectedProvider := "local"
	providerName := strings.ToLower(strings.TrimSpace(cfg.AIProvider))
	switch providerName {
	case "gemini":
		if cfg.GeminiAPIKey == "" {
			log.Fatal("GEMINI_API_KEY required when AI_PROVIDER=gemini")
		}
		provider = NewGeminiProvider(cfg.GeminiAPIKey, cfg.GeminiModel, cfg.OpenAIMaxTokens)
		selectedProvider = "gemini"
	case "openai":
		if cfg.OpenAIAPIKey == "" {
			log.Fatal("OPENAI_API_KEY required when AI_PROVIDER=openai")
		}
		provider = NewOpenAIProvider(cfg.OpenAIAPIKey, cfg.OpenAIModel, cfg.OpenAIBaseURL, time.Duration(cfg.OpenAITimeoutSeconds)*time.Second, cfg.OpenAIMaxTokens, cfg.OpenAITemperature, cfg.OpenAIResponseFormat)
		selectedProvider = "openai"
	case "local":
		provider = NewLocalProvider()
		selectedProvider = "local"
	case "auto", "":
		if cfg.OpenAIAPIKey != "" {
			provider = NewOpenAIProvider(cfg.OpenAIAPIKey, cfg.OpenAIModel, cfg.OpenAIBaseURL, time.Duration(cfg.OpenAITimeoutSeconds)*time.Second, cfg.OpenAIMaxTokens, cfg.OpenAITemperature, cfg.OpenAIResponseFormat)
			selectedProvider = "openai"
		} else {
			log.Warn("OPENAI_API_KEY missing, using local fallback provider")
			provider = NewLocalProvider()
			selectedProvider = "local"
		}
	default:
		log.Warn("unknown AI_PROVIDER, using auto", zap.String("ai_provider", cfg.AIProvider))
		if cfg.OpenAIAPIKey != "" {
			provider = NewOpenAIProvider(cfg.OpenAIAPIKey, cfg.OpenAIModel, cfg.OpenAIBaseURL, time.Duration(cfg.OpenAITimeoutSeconds)*time.Second, cfg.OpenAIMaxTokens, cfg.OpenAITemperature, cfg.OpenAIResponseFormat)
			selectedProvider = "openai"
		} else {
			provider = NewLocalProvider()
			selectedProvider = "local"
		}
	}

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		panic(err)
	}

	grpcServer := grpc.NewServer()
	aipb.RegisterAIServiceServer(grpcServer, NewService(provider, log, cfg.OpenAIMaxTokens))
	reflection.Register(grpcServer)

	log.Info("ai service started", zap.String("grpc_port", cfg.GRPCPort), zap.String("provider", selectedProvider))
	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatal("grpc_server_failed", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Info("shutting down ai...")
	grpcServer.GracefulStop()
	log.Info("ai stopped")
}

package main

import (
	"context"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/example/messenger/pkg/logger"
	aipb "github.com/example/messenger/proto/ai"
)

type Service struct {
	aipb.UnimplementedAIServiceServer
	provider  LLMProvider
	log       *zap.Logger
	maxTokens int
}

func NewService(provider LLMProvider, log *zap.Logger, maxTokens int) *Service {
	if maxTokens <= 0 {
		maxTokens = 120
	}
	return &Service{provider: provider, log: log, maxTokens: maxTokens}
}

func (s *Service) SmartReply(ctx context.Context, req *aipb.SmartReplyRequest) (*aipb.SmartReplyResponse, error) {
	text := strings.TrimSpace(req.GetText())
	contextMsgs := req.GetContext()
	if len(contextMsgs) > maxContextMessages {
		contextMsgs = contextMsgs[len(contextMsgs)-maxContextMessages:]
	}

	// Detect AI chat mode: gateway passes tone="friendly" and context with senderID="assistant"
	isChat := false
	for _, m := range contextMsgs {
		if m.GetSenderId() == "assistant" {
			isChat = true
			break
		}
	}

	var system, user string
	kind := LLMKindSmartReply
	if isChat {
		kind = LLMKindChat
		system, user = buildChatPrompt(text, req.GetTone(), contextMsgs)
	} else {
		system, user = buildSmartReplyPrompt(text, req.GetTone(), contextMsgs)
	}

	start := time.Now()
	result, err := s.provider.Generate(ctx, LLMRequest{
		Kind:      kind,
		System:    system,
		User:      user,
		MaxTokens: s.maxTokens,
	})
	elapsed := time.Since(start)
	if err != nil {
		logger.WithContext(ctx, s.log).Error("smart_reply_failed", zap.Error(err), zap.Duration("duration", elapsed))
		return nil, status.Error(codes.Internal, "smart reply failed")
	}
	logger.WithContext(ctx, s.log).Info("smart_reply_done", zap.Duration("duration", elapsed), zap.String("model", result.Model))
	return &aipb.SmartReplyResponse{Variants: result.Replies}, nil
}

func (s *Service) CallSummary(ctx context.Context, req *aipb.CallSummaryRequest) (*aipb.CallSummaryResponse, error) {
	notes := strings.TrimSpace(req.GetNotes())
	if notes == "" {
		return nil, status.Error(codes.InvalidArgument, "notes required")
	}
	system, user := buildCallSummaryPrompt(notes, req.GetLanguage())
	start := time.Now()
	result, err := s.provider.Generate(ctx, LLMRequest{
		Kind:      LLMKindCallSummary,
		System:    system,
		User:      user,
		MaxTokens: s.maxTokens,
	})
	elapsed := time.Since(start)
	if err != nil {
		logger.WithContext(ctx, s.log).Error("call_summary_failed", zap.Error(err), zap.Duration("duration", elapsed))
		return nil, status.Error(codes.Internal, "call summary failed")
	}
	parsed := parseCallSummary(result.Raw)
	logger.WithContext(ctx, s.log).Info("call_summary_done", zap.Duration("duration", elapsed), zap.String("model", result.Model))

	resp := &aipb.CallSummaryResponse{Summary: parsed.Summary}
	for _, todo := range parsed.Todos {
		resp.Todos = append(resp.Todos, &aipb.TodoItem{
			Text:     todo.Text,
			Owner:    todo.Owner,
			Priority: todo.Priority,
		})
	}
	return resp, nil
}

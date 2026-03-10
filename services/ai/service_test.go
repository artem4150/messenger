package main

import (
	"context"
	"strings"
	"testing"

	"go.uber.org/zap"

	aipb "github.com/example/messenger/proto/ai"
	commonpb "github.com/example/messenger/proto/common"
)

type mockProvider struct {
	last LLMRequest
	raw  string
}

func (m *mockProvider) Generate(ctx context.Context, req LLMRequest) (LLMResult, error) {
	m.last = req
	raw := m.raw
	if raw == "" {
		raw = "[\"one\",\"two\",\"three\"]"
	}
	return LLMResult{Replies: []string{"one", "two", "three"}, Model: "mock", Raw: raw}, nil
}

func TestSmartReplyPrompt(t *testing.T) {
	provider := &mockProvider{}
	svc := NewService(provider, zap.NewNop(), 120)

	resp, err := svc.SmartReply(context.Background(), &aipb.SmartReplyRequest{
		Text:    "Hello there",
		Tone:    "formal",
		Context: []*commonpb.Message{{SenderId: "u1", Text: "Hi"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.GetVariants()) != 3 {
		t.Fatalf("expected 3 replies")
	}
	if !strings.Contains(provider.last.User, "Tone: formal") {
		t.Fatalf("expected tone in prompt")
	}
	if !strings.Contains(provider.last.User, "Context:") {
		t.Fatalf("expected context in prompt")
	}
}

func TestCallSummaryStructure(t *testing.T) {
	provider := &mockProvider{raw: `{"summary":["a","b","c","d","e"],"todos":[{"text":"Follow up","owner":"Alice","priority":"high"}]}`}
	svc := NewService(provider, zap.NewNop(), 120)

	resp, err := svc.CallSummary(context.Background(), &aipb.CallSummaryRequest{
		Notes:    "Discussed roadmap.",
		Language: "en",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.GetSummary()) < 5 || len(resp.GetSummary()) > 8 {
		t.Fatalf("unexpected summary length: %d", len(resp.GetSummary()))
	}
	if len(resp.GetTodos()) == 0 {
		t.Fatalf("expected todos")
	}
	if resp.GetTodos()[0].GetPriority() == "" {
		t.Fatalf("expected priority")
	}
}

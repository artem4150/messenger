package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestLocalProviderSmartReply(t *testing.T) {
	provider := NewLocalProvider()
	res, err := provider.Generate(context.Background(), LLMRequest{
		Kind:   LLMKindSmartReply,
		System: "smart replies",
		User:   "Tone: formal\nUser message: hello",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Replies) != 3 {
		t.Fatalf("expected 3 replies, got %d", len(res.Replies))
	}
	if res.Raw == "" {
		t.Fatalf("expected raw output")
	}
}

func TestLocalProviderCallSummary(t *testing.T) {
	provider := NewLocalProvider()
	res, err := provider.Generate(context.Background(), LLMRequest{
		Kind:   LLMKindCallSummary,
		System: "summarize call notes",
		User:   "Notes:\nDiscussed roadmap.\nTODO: follow up with @Alex high priority.",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var parsed CallSummaryResult
	if err := json.Unmarshal([]byte(res.Raw), &parsed); err != nil {
		t.Fatalf("expected JSON output: %v", err)
	}
	if len(parsed.Summary) < 5 {
		t.Fatalf("expected summary items, got %d", len(parsed.Summary))
	}
	if len(parsed.Todos) == 0 {
		t.Fatalf("expected todos")
	}
}

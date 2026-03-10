package main

import "context"

type LLMRequest struct {
	Kind      string
	System    string
	User      string
	MaxTokens int
}

type LLMResult struct {
	Replies []string
	Model   string
	Raw     string
}

type LLMProvider interface {
	Generate(ctx context.Context, req LLMRequest) (LLMResult, error)
}

const (
	LLMKindSmartReply  = "smart_reply"
	LLMKindCallSummary = "call_summary"
	LLMKindChat        = "chat"
)

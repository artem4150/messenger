package main

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/genai"
)

type geminiProvider struct {
	apiKey    string
	model     string
	maxTokens int32
}

func NewGeminiProvider(apiKey, model string, maxTokens int) *geminiProvider {
	if model == "" {
		model = "gemini-2.0-flash-lite"
	}
	if maxTokens <= 0 {
		maxTokens = 512
	}
	return &geminiProvider{
		apiKey:    apiKey,
		model:     model,
		maxTokens: int32(maxTokens),
	}
}

func (p *geminiProvider) Generate(ctx context.Context, req LLMRequest) (LLMResult, error) {
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  p.apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return LLMResult{}, fmt.Errorf("gemini client: %w", err)
	}

	config := &genai.GenerateContentConfig{
		MaxOutputTokens: p.maxTokens,
		Temperature:     ptr(float32(0.4)),
	}

	// Use system instruction when provided — prepending it to user prompt
	// This avoids 400 Bad Request errors when passing genai.RoleUser to SystemInstruction
	if strings.TrimSpace(req.System) != "" {
		req.User = req.System + "\n\n" + req.User
	}

	result, err := client.Models.GenerateContent(
		ctx,
		p.model,
		genai.Text(req.User),
		config,
	)
	if err != nil {
		return LLMResult{}, fmt.Errorf("gemini generate: %w", err)
	}

	text := strings.TrimSpace(result.Text())
	// For non-smart-reply kinds, return raw text directly as the first reply
	// so AI chat gets the full untruncated response
	if req.Kind != LLMKindSmartReply {
		return LLMResult{
			Replies: []string{text},
			Model:   p.model,
			Raw:     text,
		}, nil
	}

	return LLMResult{
		Replies: parseReplies(text),
		Model:   p.model,
		Raw:     text,
	}, nil
}

func ptr[T any](v T) *T { return &v }

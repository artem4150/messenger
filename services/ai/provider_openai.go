package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type openAIProvider struct {
	apiKey         string
	model          string
	endpoint       string
	client         *http.Client
	maxTokens      int
	temperature    float64
	responseFormat string
}

func NewOpenAIProvider(apiKey, model, baseURL string, timeout time.Duration, maxTokens int, temperature float64, responseFormat string) *openAIProvider {
	if model == "" {
		model = "gpt-4o-mini"
	}
	if maxTokens <= 0 {
		maxTokens = 120
	}
	if temperature <= 0 {
		temperature = 0.4
	}
	return &openAIProvider{
		apiKey:         apiKey,
		model:          model,
		endpoint:       normalizeOpenAIEndpoint(baseURL),
		client:         &http.Client{Timeout: timeout},
		maxTokens:      maxTokens,
		temperature:    temperature,
		responseFormat: strings.TrimSpace(responseFormat),
	}
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIRequest struct {
	Model          string                `json:"model"`
	Messages       []openAIMessage       `json:"messages"`
	MaxTokens      int                   `json:"max_tokens"`
	Temperature    float64               `json:"temperature"`
	ResponseFormat *openAIResponseFormat `json:"response_format,omitempty"`
}

type openAIResponseFormat struct {
	Type string `json:"type"`
}

type openAIResponse struct {
	Choices []struct {
		Message openAIMessage `json:"message"`
	} `json:"choices"`
}

func (p *openAIProvider) Generate(ctx context.Context, req LLMRequest) (LLMResult, error) {
	payload := openAIRequest{
		Model: p.model,
		Messages: []openAIMessage{
			{Role: "system", Content: req.System},
			{Role: "user", Content: req.User},
		},
		MaxTokens:   req.MaxTokens,
		Temperature: p.temperature,
	}
	if req.Kind == LLMKindCallSummary && p.responseFormat != "" {
		payload.ResponseFormat = &openAIResponseFormat{Type: p.responseFormat}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return LLMResult{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return LLMResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return LLMResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return LLMResult{}, fmt.Errorf("openai status %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}

	var decoded openAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return LLMResult{}, err
	}
	if len(decoded.Choices) == 0 {
		return LLMResult{}, fmt.Errorf("openai empty response")
	}
	content := decoded.Choices[0].Message.Content
	return LLMResult{Replies: parseReplies(content), Model: p.model, Raw: content}, nil
}

func normalizeOpenAIEndpoint(baseURL string) string {
	base := strings.TrimSpace(baseURL)
	if base == "" {
		return "https://api.openai.com/v1/chat/completions"
	}
	lower := strings.ToLower(base)
	if strings.Contains(lower, "/chat/completions") {
		return base
	}
	// Handle trailing slash variants: /v1, /v1/, /openai, /openai/
	trimmed := strings.TrimRight(base, "/")
	lowerTrimmed := strings.ToLower(trimmed)
	if strings.HasSuffix(lowerTrimmed, "/v1") ||
		strings.HasSuffix(lowerTrimmed, "/openai") ||
		strings.HasSuffix(lowerTrimmed, "/openai/v1") {
		return trimmed + "/chat/completions"
	}
	return base
}

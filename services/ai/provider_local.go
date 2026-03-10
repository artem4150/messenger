package main

import (
	"context"
	"encoding/json"
	"strings"
)

type localProvider struct{}

func NewLocalProvider() *localProvider {
	return &localProvider{}
}

func (p *localProvider) Generate(ctx context.Context, req LLMRequest) (LLMResult, error) {
	if req.Kind == LLMKindCallSummary || looksLikeCallSummary(req.System) {
		result := buildLocalSummary(req.User)
		raw, _ := json.Marshal(result)
		return LLMResult{Model: "local", Raw: string(raw)}, nil
	}
	replies := buildLocalReplies(req.User)
	raw, _ := json.Marshal(replies)
	return LLMResult{Replies: replies, Model: "local", Raw: string(raw)}, nil
}

func looksLikeCallSummary(system string) bool {
	lower := strings.ToLower(system)
	return strings.Contains(lower, "summarize call notes") || strings.Contains(lower, "summary and todos")
}

func buildLocalReplies(user string) []string {
	tone := "neutral"
	for _, line := range strings.Split(user, "\n") {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "tone:") {
			tone = strings.TrimSpace(strings.TrimPrefix(lower, "tone:"))
			break
		}
	}

	switch tone {
	case "formal":
		return []string{"Understood.", "That sounds good.", "Thank you for the update."}
	case "friendly":
		return []string{"Got it!", "Sounds good!", "Thanks!"}
	case "short":
		return []string{"OK.", "Sure.", "Thanks."}
	default:
		return []string{"Got it.", "Sounds good.", "Thanks."}
	}
}

func buildLocalSummary(user string) CallSummaryResult {
	notes := extractNotes(user)
	lines := splitNotesLines(notes)
	summary := sanitizeLines(lines, 5, 8)
	todos := sanitizeTodos(extractTodos(lines))
	return CallSummaryResult{
		Summary: summary,
		Todos:   todos,
	}
}

func extractNotes(user string) string {
	lower := strings.ToLower(user)
	if idx := strings.Index(lower, "notes:"); idx >= 0 {
		return strings.TrimSpace(user[idx+len("notes:"):])
	}
	return strings.TrimSpace(user)
}

func splitNotesLines(notes string) []string {
	rawLines := strings.Split(notes, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		clean := strings.TrimSpace(strings.TrimPrefix(line, "-"))
		clean = strings.TrimSpace(strings.TrimPrefix(clean, "*"))
		if clean == "" {
			continue
		}
		lines = append(lines, clean)
	}
	if len(lines) >= 5 {
		return lines
	}
	parts := strings.FieldsFunc(notes, func(r rune) bool {
		return r == '.' || r == '!' || r == '?'
	})
	for _, part := range parts {
		clean := strings.TrimSpace(part)
		if clean == "" {
			continue
		}
		lines = append(lines, clean)
		if len(lines) >= 8 {
			break
		}
	}
	return lines
}

func extractTodos(lines []string) []Todo {
	result := make([]Todo, 0, 4)
	for _, line := range lines {
		lower := strings.ToLower(line)
		if !(strings.Contains(lower, "todo") || strings.Contains(lower, "action")) {
			continue
		}
		priority := "low"
		if strings.Contains(lower, "high") || strings.Contains(lower, "urgent") {
			priority = "high"
		} else if strings.Contains(lower, "med") || strings.Contains(lower, "middle") {
			priority = "med"
		}
		owner := ""
		if at := strings.Index(line, "@"); at >= 0 {
			owner = strings.TrimSpace(strings.TrimPrefix(line[at:], "@"))
		}
		text := strings.TrimSpace(strings.TrimPrefix(line, "TODO:"))
		text = strings.TrimSpace(strings.TrimPrefix(text, "todo:"))
		text = strings.TrimSpace(strings.TrimPrefix(text, "Action:"))
		text = strings.TrimSpace(strings.TrimPrefix(text, "action:"))
		result = append(result, Todo{Text: text, Owner: owner, Priority: priority})
		if len(result) >= 6 {
			break
		}
	}
	return result
}

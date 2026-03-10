package main

import (
	"encoding/json"
	"regexp"
	"strings"

	commonpb "github.com/example/messenger/proto/common"
)

const (
	maxContextMessages = 10
	maxContextChars    = 1200
	maxInputChars      = 280
	maxNotesChars      = 2000
)

func buildSmartReplyPrompt(text, tone string, context []*commonpb.Message) (string, string) {
	cleanTone := normalizeTone(tone)
	input := strings.TrimSpace(text)
	if input == "" && len(context) > 0 {
		input = strings.TrimSpace(context[len(context)-1].GetText())
	}
	if len(input) > maxInputChars {
		input = input[:maxInputChars]
	}

	lines := make([]string, 0, maxContextMessages)
	for i := len(context) - 1; i >= 0 && len(lines) < maxContextMessages; i-- {
		msg := context[i]
		if msg.GetText() == "" {
			continue
		}
		entry := strings.TrimSpace(msg.GetSenderId())
		if entry == "" {
			entry = "user"
		}
		lines = append(lines, entry+": "+strings.TrimSpace(msg.GetText()))
	}

	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}

	contextBlock := strings.Join(lines, "\n")
	if len(contextBlock) > maxContextChars {
		contextBlock = contextBlock[:maxContextChars]
	}

	system := strings.Join([]string{
		"You generate smart replies for a chat app.",
		"Return exactly 3 short replies.",
		"No toxicity. No personal data.",
		"Use the same language as the context.",
		"Output JSON array of 3 strings and nothing else.",
	}, " ")

	user := "Tone: " + cleanTone + "\n"
	if contextBlock != "" {
		user += "Context:\n" + contextBlock + "\n"
	}
	if input != "" {
		user += "User message: " + input + "\n"
	}
	user += "Reply now."

	return system, user
}

func buildChatPrompt(text, tone string, context []*commonpb.Message) (string, string) {
	system := "You are a helpful personal AI assistant in a messaging app. Answer clearly and naturally. Do NOT output JSON. Do NOT wrap your answer in code blocks."

	var lines []string
	for _, msg := range context {
		if msg.GetText() == "" {
			continue
		}
		role := msg.GetSenderId()
		if role == "" {
			role = "user"
		}
		lines = append(lines, role+": "+msg.GetText())
	}

	user := strings.Join(lines, "\n")
	if text != "" {
		if user != "" {
			user += "\n"
		}
		user += "user: " + text
	}
	return system, user
}

func normalizeTone(tone string) string {
	clean := strings.ToLower(strings.TrimSpace(tone))
	switch clean {
	case "formal", "friendly", "short":
		return clean
	default:
		return "neutral"
	}
}

func parseReplies(raw string) []string {
	trimmed := stripMarkdownFence(strings.TrimSpace(raw))
	var replies []string
	// Try JSON array first
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &replies); err == nil {
			return normalizeReplies(replies)
		}
		// Try to find the array even if there is extra content
		if start := strings.Index(trimmed, "["); start >= 0 {
			if end := strings.LastIndex(trimmed, "]"); end > start {
				if err := json.Unmarshal([]byte(trimmed[start:end+1]), &replies); err == nil {
					return normalizeReplies(replies)
				}
			}
		}
	}

	lines := strings.Split(trimmed, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "-")
		// strip numbered list prefixes like "1.", "2.", "3."
		for _, pfx := range []string{"1.", "2.", "3."} {
			line = strings.TrimPrefix(line, pfx)
		}
		line = strings.TrimSpace(line)
		// strip surrounding quotes added by model
		line = strings.Trim(line, `"`)
		if line != "" {
			replies = append(replies, line)
		}
	}
	return normalizeReplies(replies)
}

// stripMarkdownFence removes ```json ... ``` or ``` ... ``` wrappers that
// some models (e.g. Gemini 2.5 Flash) add around their JSON output.
func stripMarkdownFence(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	for _, line := range lines {
		trimLine := strings.TrimSpace(line)
		if strings.HasPrefix(trimLine, "```") {
			continue // skip fence lines
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func normalizeReplies(replies []string) []string {
	result := make([]string, 0, 3)
	for _, reply := range replies {
		clean := strings.TrimSpace(reply)
		if clean == "" {
			continue
		}
		result = append(result, clean)
		if len(result) == 3 {
			break
		}
	}
	for len(result) < 3 {
		result = append(result, "Got it.")
	}
	return result
}

type CallSummaryResult struct {
	Summary []string `json:"summary"`
	Todos   []Todo   `json:"todos"`
}

type Todo struct {
	Text     string `json:"text"`
	Owner    string `json:"owner"`
	Priority string `json:"priority"`
}

func buildCallSummaryPrompt(notes, language string) (string, string) {
	cleanNotes := strings.TrimSpace(notes)
	if len(cleanNotes) > maxNotesChars {
		cleanNotes = cleanNotes[:maxNotesChars]
	}
	lang := strings.TrimSpace(language)
	if lang == "" {
		lang = "auto"
	}

	system := strings.Join([]string{
		"You summarize chat or call notes.",
		"Return a single well-formatted markdown text summarizing the conversation.",
		"Do NOT use 'Key Points' or 'Action Items' headings unless necessary.",
		"Just provide a normal, conversational summary.",
		"No toxicity. Do not fabricate facts.",
		"Use the same language as input when possible.",
		"Do NOT output JSON.",
	}, " ")

	user := "Language: " + lang + "\nNotes:\n" + cleanNotes + "\nSummarize now."
	return system, user
}

func parseCallSummary(raw string) CallSummaryResult {
	trimmed := strings.TrimSpace(raw)
	return CallSummaryResult{
		Summary: []string{trimmed},
		Todos:   []Todo{},
	}
}

func sanitizeLines(lines []string, min, max int) []string {
	result := make([]string, 0, max)
	for _, line := range lines {
		clean := strings.TrimSpace(line)
		if clean == "" {
			continue
		}
		result = append(result, redactPII(clean))
		if len(result) == max {
			break
		}
	}
	for len(result) < min {
		result = append(result, "неясно")
	}
	return result
}

func sanitizeTodos(todos []Todo) []Todo {
	result := make([]Todo, 0, len(todos))
	for _, todo := range todos {
		text := strings.TrimSpace(todo.Text)
		if text == "" {
			continue
		}
		owner := strings.TrimSpace(todo.Owner)
		if owner == "" {
			owner = "неясно"
		}
		priority := normalizePriority(todo.Priority)
		result = append(result, Todo{
			Text:     redactPII(text),
			Owner:    redactPII(owner),
			Priority: priority,
		})
	}
	if len(result) == 0 {
		result = append(result, Todo{Text: "неясно", Owner: "неясно", Priority: "low"})
	}
	if len(result) > 8 {
		result = result[:8]
	}
	return result
}

func normalizePriority(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "high":
		return "high"
	case "med", "medium":
		return "med"
	default:
		return "low"
	}
}

var (
	emailRegex = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	phoneRegex = regexp.MustCompile(`\+?\d[\d\s\-()]{7,}`)
)

func redactPII(input string) string {
	redacted := input
	redacted = emailRegex.ReplaceAllString(redacted, "[redacted]")
	redacted = phoneRegex.ReplaceAllString(redacted, "[redacted]")
	return redacted
}

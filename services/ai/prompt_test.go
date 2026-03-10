package main

import (
	"strings"
	"testing"

	commonpb "github.com/example/messenger/proto/common"
)

func TestBuildSmartReplyPromptLimits(t *testing.T) {
	ctx := make([]*commonpb.Message, 0, 12)
	for i := 0; i < 12; i++ {
		ctx = append(ctx, &commonpb.Message{SenderId: "u", Text: "msg-" + string(rune('A'+i))})
	}
	system, user := buildSmartReplyPrompt("hello", "friendly", ctx)
	if !strings.Contains(system, "3 short replies") {
		t.Fatalf("expected rule about 3 replies")
	}
	if !strings.Contains(user, "Tone: friendly") {
		t.Fatalf("expected tone in user prompt")
	}
	if strings.Count(user, "u:") > maxContextMessages {
		t.Fatalf("expected context trimmed")
	}
}

func TestParseRepliesJSON(t *testing.T) {
	replies := parseReplies("[\"a\", \"b\", \"c\"]")
	if len(replies) != 3 {
		t.Fatalf("expected 3 replies")
	}
}

package main

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	chatpb "github.com/example/messenger/proto/chat"
	commonpb "github.com/example/messenger/proto/common"
	contactspb "github.com/example/messenger/proto/contacts"
)

var (
	reReplyColon = regexp.MustCompile(`(?is)^(?:ответь|напиши|reply|send(?:\s+message)?\s+to)\s+(.+?)\s*[:,-]\s*(.+)$`)
	reReplyWhat  = regexp.MustCompile(`(?is)^(?:ответь|напиши)\s+(.+?)\s+что\s+(.+)$`)
	reTimeHM     = regexp.MustCompile(`\b(\d{1,2}):(\d{2})\b`)
	reDateISO    = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	reDateDot    = regexp.MustCompile(`\b(\d{2})\.(\d{2})\.(\d{4})\b`)
	reDurationM  = regexp.MustCompile(`(?i)(\d{1,3})\s*(?:мин|min|minutes?)`)
)

func (s *gatewayService) tryHandleAssistantAction(ctx context.Context, userID, text string) (map[string]interface{}, bool) {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return nil, false
	}

	if target, msg, ok := parseReplyInstruction(raw); ok {
		resp := s.execReplyAction(ctx, userID, target, msg)
		return resp, true
	}
	if looksLikeMeetingInstruction(raw) {
		resp := s.execCalendarAction(raw)
		return resp, true
	}
	return nil, false
}

func parseReplyInstruction(raw string) (target, message string, ok bool) {
	if m := reReplyColon.FindStringSubmatch(strings.TrimSpace(raw)); len(m) == 3 {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	if m := reReplyWhat.FindStringSubmatch(strings.TrimSpace(raw)); len(m) == 3 {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	return "", "", false
}

func looksLikeMeetingInstruction(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.Contains(lower, "встреч") ||
		strings.Contains(lower, "meeting") ||
		strings.Contains(lower, "calendar") ||
		strings.Contains(lower, "календар")
}

func (s *gatewayService) execReplyAction(ctx context.Context, userID, targetQuery, text string) map[string]interface{} {
	target, err := s.findTargetContact(ctx, userID, targetQuery)
	if err != nil {
		return map[string]interface{}{
			"reply":  fmt.Sprintf("Не нашёл контакт \"%s\". Укажи email или имя точнее.", targetQuery),
			"action": "send_message",
			"ok":     false,
		}
	}

	actx := withUserAuth(ctx, userID)
	chatResp, err := s.chat.CreateChat(actx, &chatpb.CreateChatRequest{
		Type:      commonpb.ChatType_CHAT_TYPE_DIRECT,
		MemberIds: []string{target.GetUserId()},
	})
	if err != nil {
		return map[string]interface{}{
			"reply":  "Не удалось открыть личный чат для отправки сообщения.",
			"action": "send_message",
			"ok":     false,
		}
	}
	chatID := chatResp.GetChat().GetId()
	if chatID == "" {
		return map[string]interface{}{
			"reply":  "Не удалось определить чат для отправки сообщения.",
			"action": "send_message",
			"ok":     false,
		}
	}

	_, err = s.chat.SendMessage(actx, &chatpb.SendMessageRequest{
		ChatId: chatID,
		Kind:   commonpb.MessageKind_MESSAGE_KIND_TEXT,
		Text:   text,
	})
	if err != nil {
		return map[string]interface{}{
			"reply":  "Не удалось отправить сообщение. Попробуй ещё раз.",
			"action": "send_message",
			"ok":     false,
		}
	}

	name := strings.TrimSpace(target.GetDisplayName())
	if name == "" {
		name = target.GetEmail()
	}
	if name == "" {
		name = target.GetUserId()
	}
	return map[string]interface{}{
		"reply":   fmt.Sprintf("Готово. Отправил сообщение пользователю %s.", name),
		"action":  "send_message",
		"ok":      true,
		"chat_id": chatID,
	}
}

func (s *gatewayService) findTargetContact(ctx context.Context, userID, query string) (*contactspb.Contact, error) {
	actx := withUserAuth(ctx, userID)
	resp, err := s.contacts.SearchUsers(actx, &contactspb.SearchUsersRequest{
		Query:      query,
		Pagination: &commonpb.Pagination{Limit: 20},
	})
	if err != nil {
		return nil, err
	}
	users := resp.GetUsers()
	if len(users) == 0 {
		return nil, fmt.Errorf("not found")
	}

	q := strings.ToLower(strings.TrimSpace(query))
	var best *contactspb.Contact
	for _, c := range users {
		if c.GetUserId() == userID {
			continue
		}
		if best == nil {
			best = c
		}
		email := strings.ToLower(strings.TrimSpace(c.GetEmail()))
		name := strings.ToLower(strings.TrimSpace(c.GetDisplayName()))
		uid := strings.ToLower(strings.TrimSpace(c.GetUserId()))
		if email == q || name == q || uid == q {
			best = c
			break
		}
	}
	if best == nil {
		return nil, fmt.Errorf("not found")
	}
	return best, nil
}

func (s *gatewayService) execCalendarAction(raw string) map[string]interface{} {
	start, end, title := parseMeetingDetails(raw, time.Now())

	values := url.Values{}
	values.Set("action", "TEMPLATE")
	values.Set("text", title)
	values.Set("dates", start.UTC().Format("20060102T150405Z")+"/"+end.UTC().Format("20060102T150405Z"))
	values.Set("details", "Создано через Messenger AI Assistant")
	link := "https://calendar.google.com/calendar/render?" + values.Encode()

	reply := fmt.Sprintf("Готово. Событие \"%s\" на %s. Открой ссылку, чтобы добавить в календарь: %s",
		title,
		start.Format("02.01.2006 15:04"),
		link,
	)
	return map[string]interface{}{
		"reply":             reply,
		"action":            "calendar_event",
		"ok":                true,
		"calendar_link":     link,
		"event_title":       title,
		"event_start_unix":  start.Unix(),
		"event_finish_unix": end.Unix(),
	}
}

func parseMeetingDetails(raw string, now time.Time) (time.Time, time.Time, string) {
	text := strings.TrimSpace(raw)
	lower := strings.ToLower(text)
	loc := now.Location()

	start := now.Add(1 * time.Hour).Truncate(5 * time.Minute)
	if strings.Contains(lower, "завтра") || strings.Contains(lower, "tomorrow") {
		start = time.Date(now.Year(), now.Month(), now.Day()+1, start.Hour(), start.Minute(), 0, 0, loc)
	} else if strings.Contains(lower, "сегодня") || strings.Contains(lower, "today") {
		start = time.Date(now.Year(), now.Month(), now.Day(), start.Hour(), start.Minute(), 0, 0, loc)
	}
	if m := reDateISO.FindStringSubmatch(text); len(m) == 4 {
		year, month, day := atoi(m[1]), atoi(m[2]), atoi(m[3])
		start = time.Date(year, time.Month(month), day, start.Hour(), start.Minute(), 0, 0, loc)
	}
	if m := reDateDot.FindStringSubmatch(text); len(m) == 4 {
		day, month, year := atoi(m[1]), atoi(m[2]), atoi(m[3])
		start = time.Date(year, time.Month(month), day, start.Hour(), start.Minute(), 0, 0, loc)
	}
	if m := reTimeHM.FindStringSubmatch(text); len(m) == 3 {
		hour, minute := atoi(m[1]), atoi(m[2])
		start = time.Date(start.Year(), start.Month(), start.Day(), hour, minute, 0, 0, loc)
	} else if strings.Contains(lower, "утро") {
		start = time.Date(start.Year(), start.Month(), start.Day(), 10, 0, 0, 0, loc)
	}

	duration := 60 * time.Minute
	if m := reDurationM.FindStringSubmatch(lower); len(m) == 2 {
		duration = time.Duration(atoi(m[1])) * time.Minute
		if duration < 15*time.Minute {
			duration = 15 * time.Minute
		}
	}
	end := start.Add(duration)

	title := "Встреча"
	clean := strings.NewReplacer(
		"добавь встречу", "",
		"создай встречу", "",
		"добавить встречу", "",
		"add meeting", "",
		"create meeting", "",
		"schedule meeting", "",
	).Replace(lower)
	clean = reDateISO.ReplaceAllString(clean, "")
	clean = reDateDot.ReplaceAllString(clean, "")
	clean = reTimeHM.ReplaceAllString(clean, "")
	clean = reDurationM.ReplaceAllString(clean, "")
	clean = strings.NewReplacer("завтра", "", "сегодня", "", "today", "", "tomorrow", "").Replace(clean)
	clean = strings.TrimSpace(clean)
	if clean != "" {
		title = strings.Title(clean)
	}

	return start, end, title
}

func atoi(raw string) int {
	var n int
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			continue
		}
		n = n*10 + int(ch-'0')
	}
	return n
}

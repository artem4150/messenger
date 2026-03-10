package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const pushKeyPrefix = "push:subs:"

type pushConfig struct {
	PublicKey  string
	PrivateKey string
	Subject    string
}

type pushService struct {
	cfg   pushConfig
	redis *redis.Client
	log   *zap.Logger
}

type pushSubscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

type pushPayload struct {
	Title string                 `json:"title"`
	Body  string                 `json:"body"`
	Data  map[string]interface{} `json:"data"`
}

func newPushService(cfg pushConfig, redisClient *redis.Client, log *zap.Logger) *pushService {
	if cfg.PublicKey == "" || cfg.PrivateKey == "" || cfg.Subject == "" || redisClient == nil {
		return nil
	}
	return &pushService{cfg: cfg, redis: redisClient, log: log}
}

func (s *pushService) publicKey() string {
	if s == nil {
		return ""
	}
	return s.cfg.PublicKey
}

func (s *pushService) addSubscription(ctx context.Context, userID string, sub pushSubscription) error {
	if s == nil || userID == "" || sub.Endpoint == "" {
		return errors.New("push disabled")
	}
	data, err := json.Marshal(sub)
	if err != nil {
		return err
	}
	key := pushKeyPrefix + userID
	return s.redis.SAdd(ctx, key, string(data)).Err()
}

func (s *pushService) removeSubscription(ctx context.Context, userID string, sub pushSubscription) error {
	if s == nil || userID == "" || sub.Endpoint == "" {
		return errors.New("push disabled")
	}
	key := pushKeyPrefix + userID
	items, err := s.redis.SMembers(ctx, key).Result()
	if err != nil {
		return err
	}
	for _, item := range items {
		var stored pushSubscription
		if err := json.Unmarshal([]byte(item), &stored); err != nil {
			continue
		}
		if stored.Endpoint == sub.Endpoint {
			_ = s.redis.SRem(ctx, key, item).Err()
		}
	}
	return nil
}

func (s *pushService) notifyChatMembers(ctx context.Context, members []string, senderID string, chatID string, messageID string, text string, presence *redis.Client) {
	if s == nil || len(members) == 0 {
		return
	}
	ids := make([]string, 0, len(members))
	for _, member := range members {
		if member == senderID {
			continue
		}
		ids = append(ids, member)
	}
	if len(ids) == 0 {
		return
	}
	offline := s.filterOffline(ctx, ids, presence)
	if len(offline) == 0 {
		return
	}
	body := strings.TrimSpace(text)
	if body == "" {
		body = "New message"
	}
	payload := pushPayload{
		Title: "New message",
		Body:  body,
		Data: map[string]interface{}{
			"chatId":    chatID,
			"messageId": messageID,
			"url":       "/chats/" + chatID,
		},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	for _, userID := range offline {
		s.sendToUser(ctx, userID, data)
	}
}

func (s *pushService) filterOffline(ctx context.Context, userIDs []string, presence *redis.Client) []string {
	if presence == nil || len(userIDs) == 0 {
		return userIDs
	}
	keys := make([]string, 0, len(userIDs))
	for _, id := range userIDs {
		keys = append(keys, presenceKeyPrefix+id)
	}
	values, err := presence.MGet(ctx, keys...).Result()
	if err != nil {
		return userIDs
	}
	offline := make([]string, 0, len(userIDs))
	for i, id := range userIDs {
		if values[i] == nil {
			offline = append(offline, id)
		}
	}
	return offline
}

func (s *pushService) sendToUser(ctx context.Context, userID string, payload []byte) {
	key := pushKeyPrefix + userID
	items, err := s.redis.SMembers(ctx, key).Result()
	if err != nil {
		return
	}
	for _, item := range items {
		var sub pushSubscription
		if err := json.Unmarshal([]byte(item), &sub); err != nil {
			continue
		}
		resp, err := webpush.SendNotification(payload, &webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys: webpush.Keys{
				P256dh: sub.Keys.P256dh,
				Auth:   sub.Keys.Auth,
			},
		}, &webpush.Options{
			Subscriber:      s.cfg.Subject,
			VAPIDPublicKey:  s.cfg.PublicKey,
			VAPIDPrivateKey: s.cfg.PrivateKey,
			TTL:             int(5 * time.Minute / time.Second),
		})
		if resp != nil {
			if resp.StatusCode == 404 || resp.StatusCode == 410 {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = s.removeSubscription(ctx, userID, sub)
				cancel()
			}
			_ = resp.Body.Close()
		}
		if err != nil && s.log != nil {
			s.log.Warn("push_send_failed", zap.Error(err))
		}
	}
}

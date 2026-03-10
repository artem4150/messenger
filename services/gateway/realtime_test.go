package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type fakeHub struct {
	broadcasts    map[string][]interface{}
	broadcastAlls []interface{}
}

func newFakeHub() *fakeHub {
	return &fakeHub{broadcasts: make(map[string][]interface{})}
}

func (f *fakeHub) Add(userID string, conn *websocket.Conn) {}

func (f *fakeHub) Remove(userID string, conn *websocket.Conn) {}

func (f *fakeHub) Broadcast(userID string, payload interface{}) {
	f.broadcasts[userID] = append(f.broadcasts[userID], payload)
}

func (f *fakeHub) BroadcastAll(payload interface{}) {
	f.broadcastAlls = append(f.broadcastAlls, payload)
}

func TestHandleClientMessageValidation(t *testing.T) {
	cases := []struct {
		name    string
		ctx     context.Context
		payload string
		wantErr error
	}{
		{name: "missing auth", ctx: context.Background(), payload: `{"type":"presence.heartbeat"}`, wantErr: ErrUnauthorized},
		{name: "invalid json", ctx: authCtx("u1"), payload: `invalid`, wantErr: ErrInvalidMessage},
		{name: "missing type", ctx: authCtx("u1"), payload: `{}`, wantErr: ErrInvalidMessage},
		{name: "missing chatId", ctx: authCtx("u1"), payload: `{"type":"typing.start"}`, wantErr: ErrInvalidMessage},
	}

	for _, tc := range cases {
		store := newMemberCache(30 * time.Second)
		hub := newFakeHub()
		svc := &gatewayService{members: store, hub: hub}
		err := svc.handleClientMessage(tc.ctx, []byte(tc.payload))
		if err != tc.wantErr {
			t.Fatalf("%s: expected %v, got %v", tc.name, tc.wantErr, err)
		}
	}
}

func TestHandleClientMessageTyping(t *testing.T) {
	hub := newFakeHub()
	store := newMemberCache(30 * time.Second)
	store.Set("chat-1", []string{"u1", "u2"})
	svc := &gatewayService{members: store, hub: hub}

	payload := `{"type":"typing.start","chatId":"chat-1"}`
	if err := svc.handleClientMessage(authCtx("u1"), []byte(payload)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(hub.broadcasts["u1"]) == 0 || len(hub.broadcasts["u2"]) == 0 {
		t.Fatalf("expected broadcasts to members")
	}

	msg := hub.broadcasts["u1"][0]
	data, _ := json.Marshal(msg)
	if !strings.Contains(string(data), "\"type\":\"typing.start\"") || !strings.Contains(string(data), "\"userId\":\"u1\"") {
		t.Fatalf("unexpected payload: %s", string(data))
	}
}

func TestHandleClientMessagePresence(t *testing.T) {
	hub := newFakeHub()
	svc := &gatewayService{hub: hub}

	payload := `{"type":"presence.heartbeat"}`
	if err := svc.handleClientMessage(authCtx("u1"), []byte(payload)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(hub.broadcastAlls) == 0 {
		t.Fatalf("expected broadcast to all")
	}
}

func authCtx(userID string) context.Context {
	return context.WithValue(context.Background(), authKey{}, authInfo{UserID: userID})
}

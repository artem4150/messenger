package jwt

import (
	"testing"
	"time"
)

func TestGenerateAndParseAccess(t *testing.T) {
	secret := "test-secret"
	token, err := GenerateAccess(secret, "u1", "member", time.Minute)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	claims, err := ParseAccess(secret, token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.UserID != "u1" {
		t.Fatalf("unexpected user id")
	}
	if claims.Role != "member" {
		t.Fatalf("unexpected role")
	}
}

func TestAccessRejectsRefresh(t *testing.T) {
	secret := "test-secret"
	refresh, err := GenerateRefresh(secret, "u2", "member", time.Minute)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := ParseAccess(secret, refresh); err == nil {
		t.Fatalf("expected error")
	}
}

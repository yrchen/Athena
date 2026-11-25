package web

import (
	"testing"
	"time"

	"athena-go/internal/identity"
)

func TestSessionLifetime(t *testing.T) {
	store := &sessions{entries: make(map[string]loginSession)}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	principal := identity.Principal{ID: 1, Generation: 1, Name: "reader"}
	token, ok := store.create(principal, now)
	if !ok {
		t.Fatal("create session")
	}
	entry, ok := store.get(token, now.Add(11*time.Hour))
	if !ok || entry.principal != principal {
		t.Fatal("session before expiration")
	}
	if _, ok := store.get(token, now.Add(12*time.Hour)); ok {
		t.Fatal("session should expire at 12 hours")
	}
	if len(store.entries) != 0 {
		t.Fatal("expired entry should be removed")
	}
}

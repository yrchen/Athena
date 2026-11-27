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

func TestRetroSessionLimits(t *testing.T) {
	store := &sessions{entries: make(map[string]loginSession)}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var first string
	for i := 0; i < maxRetroSessions; i++ {
		token, ok := store.createWithLimits(identity.Principal{}, now, retroLifetime, maxRetroSessions)
		if !ok {
			t.Fatalf("session %d rejected", i)
		}
		if i == 0 {
			first = token
		}
	}
	if _, ok := store.createWithLimits(identity.Principal{}, now, retroLifetime, maxRetroSessions); ok {
		t.Fatal("accepted guest session above limit")
	}
	if _, ok := store.get(first, now.Add(retroLifetime-time.Second)); !ok {
		t.Fatal("guest expired too early")
	}
	if _, ok := store.get(first, now.Add(retroLifetime)); ok {
		t.Fatal("guest session did not expire")
	}
	if _, ok := store.createWithLimits(identity.Principal{}, now.Add(retroLifetime), retroLifetime, maxRetroSessions); !ok {
		t.Fatal("expired guests not reclaimed")
	}
	if len(store.entries) != 1 {
		t.Fatalf("expired sessions retained: %d", len(store.entries))
	}
}

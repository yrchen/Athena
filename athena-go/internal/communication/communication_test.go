package communication

import (
	"context"
	"errors"
	"testing"
	"time"

	"athena-go/internal/identity"
	"athena-go/internal/presence"
)

func TestWaterball(t *testing.T) {
	ctx := t.Context()
	tracker := presence.New()
	alice := identity.Principal{ID: 1, Name: "alice"}
	bob := identity.Principal{ID: 2, Name: "bob"}
	closeAlice := tracker.Open(alice, time.Now().Add(time.Hour))
	defer closeAlice()
	closeBob := tracker.Open(bob, time.Now().Add(time.Hour))
	defer closeBob()
	service := New(tracker, func(context.Context, identity.Principal) error { return nil })
	if err := service.Waterball(ctx, alice, "bob", "synthetic hello"); err != nil {
		t.Fatal(err)
	}
	received, err := service.Receive(ctx, bob)
	if err != nil || len(received) != 1 || received[0].From != "alice" || received[0].Text != "synthetic hello" {
		t.Fatalf("received %v %v", received, err)
	}
	if got, err := service.Receive(ctx, alice); err != nil || len(got) != 0 {
		t.Fatalf("sender queue: %v %v", got, err)
	}
	closeBob()
	if err := service.Waterball(ctx, alice, "bob", "offline"); err == nil {
		t.Fatal("offline delivery accepted")
	}
}

func TestConversation(t *testing.T) {
	ctx := t.Context()
	tracker := presence.New()
	alice := identity.Principal{ID: 1, Name: "alice"}
	bob := identity.Principal{ID: 2, Name: "bob"}
	staff := identity.Principal{ID: 3, Name: "staff", Staff: true}
	for _, p := range []identity.Principal{alice, bob, staff} {
		defer tracker.Open(p, time.Now().Add(time.Hour))()
	}
	service := New(tracker, func(context.Context, identity.Principal) error { return nil })
	if err := service.Talk(ctx, alice, "bob", "synthetic private"); err != nil {
		t.Fatal(err)
	}
	if got, err := service.Receive(ctx, bob); err != nil || len(got) != 1 || got[0].Kind != "talk" {
		t.Fatalf("talk: %v %v", got, err)
	}
	if got, err := service.Receive(ctx, staff); err != nil || len(got) != 0 {
		t.Fatalf("staff queue: %v %v", got, err)
	}
	for _, p := range []identity.Principal{alice, bob} {
		if err := service.JoinRoom(ctx, p, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Chat(ctx, alice, "synthetic room"); err != nil {
		t.Fatal(err)
	}
	if got, err := service.Receive(ctx, bob); err != nil || len(got) != 1 || got[0].Kind != "chat" {
		t.Fatalf("room: %v %v", got, err)
	}
	if got, err := service.Receive(ctx, staff); err != nil || len(got) != 0 {
		t.Fatalf("nonparticipant: %v %v", got, err)
	}
	if err := service.Mute(ctx, staff, "alice", true); err != nil {
		t.Fatal(err)
	}
	if err := service.Chat(ctx, alice, "muted"); err == nil {
		t.Fatal("muted member sent message")
	}
	if err := service.Mute(ctx, staff, "alice", false); err != nil {
		t.Fatal(err)
	}
	if err := service.JoinRoom(ctx, bob, false); err != nil {
		t.Fatal(err)
	}
	if err := service.Chat(ctx, alice, "after leaving"); err != nil {
		t.Fatal(err)
	}
	if got, err := service.Receive(ctx, bob); err != nil || len(got) != 0 {
		t.Fatalf("left room: %v %v", got, err)
	}
}

func TestNewOnlinePeriod(t *testing.T) {
	ctx := t.Context()
	tracker := presence.New()
	alice := identity.Principal{ID: 1, Name: "alice"}
	bob := identity.Principal{ID: 2, Name: "bob"}
	defer tracker.Open(alice, time.Now().Add(time.Hour))()
	closeBob := tracker.Open(bob, time.Now().Add(time.Hour))
	service := New(tracker, func(context.Context, identity.Principal) error { return nil })
	if err := service.JoinRoom(ctx, bob, true); err != nil {
		t.Fatal(err)
	}
	if err := service.Waterball(ctx, alice, "bob", "old message"); err != nil {
		t.Fatal(err)
	}
	closeBob()
	defer tracker.Open(bob, time.Now().Add(time.Hour))()
	if got, err := service.Receive(ctx, bob); err != nil || len(got) != 0 {
		t.Fatalf("new online period: %v %v", got, err)
	}
	if err := service.JoinRoom(ctx, alice, true); err != nil {
		t.Fatal(err)
	}
	if err := service.Chat(ctx, alice, "new room message"); err != nil {
		t.Fatal(err)
	}
	if got, err := service.Receive(ctx, bob); err != nil || len(got) != 0 {
		t.Fatalf("former room membership: %v %v", got, err)
	}
}

func TestTemporarySessionLookupFailure(t *testing.T) {
	ctx := t.Context()
	tracker := presence.New()
	alice := identity.Principal{ID: 1, Name: "alice"}
	bob := identity.Principal{ID: 2, Name: "bob"}
	for _, p := range []identity.Principal{alice, bob} {
		defer tracker.Open(p, time.Now().Add(time.Hour))()
	}
	unavailable := errors.New("temporary unavailable")
	fail := false
	service := New(tracker, func(_ context.Context, p identity.Principal) error {
		if fail && p.ID == bob.ID {
			return unavailable
		}
		return nil
	})
	if err := service.Waterball(ctx, alice, "bob", "synthetic queued"); err != nil {
		t.Fatal(err)
	}
	fail = true
	if _, err := service.Receive(ctx, alice); !errors.Is(err, unavailable) {
		t.Fatalf("lookup error %v", err)
	}
	fail = false
	if got, err := service.Receive(ctx, bob); err != nil || len(got) != 1 || got[0].Text != "synthetic queued" {
		t.Fatalf("preserved: %v %v", got, err)
	}
}
func TestQueueCapacity(t *testing.T) {
	ctx := t.Context()
	tracker := presence.New()
	alice := identity.Principal{ID: 1, Name: "alice"}
	bob := identity.Principal{ID: 2, Name: "bob"}
	for _, p := range []identity.Principal{alice, bob} {
		defer tracker.Open(p, time.Now().Add(time.Hour))()
	}
	service := New(tracker, func(context.Context, identity.Principal) error { return nil })
	for i := 0; i < 100; i++ {
		if err := service.Waterball(ctx, alice, "bob", "synthetic"); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Waterball(ctx, alice, "bob", "extra"); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("capacity: %v", err)
	}
	if got, err := service.Receive(ctx, bob); err != nil || len(got) != 100 {
		t.Fatalf("queued: %d %v", len(got), err)
	}
}

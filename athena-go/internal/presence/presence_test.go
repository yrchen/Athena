package presence

import (
	"testing"
	"time"

	"athena-go/internal/identity"
)

func TestMultipleSessions(t *testing.T) {
	now := time.Unix(1700000000, 0)
	p := identity.Principal{ID: 1, Name: "synthetic"}
	tracker := New()
	first := tracker.Open(p, now.Add(time.Hour))
	second := tracker.Open(p, now.Add(time.Hour))
	if got := tracker.Online(now); len(got) != 1 || got[0].Name != p.Name {
		t.Fatalf("online: %+v", got)
	}
	first()
	if got := tracker.Online(now); len(got) != 1 {
		t.Fatalf("remaining session: %+v", got)
	}
	second()
	if got := tracker.Online(now); len(got) != 0 {
		t.Fatalf("closed sessions: %+v", got)
	}
}

func TestSessionExpiry(t *testing.T) {
	now := time.Unix(1700000000, 0)
	tracker := New()
	closeSession := tracker.Open(identity.Principal{ID: 1, Name: "synthetic"}, now.Add(time.Minute))
	if got := tracker.Online(now); len(got) != 1 {
		t.Fatalf("before expiry: %v", got)
	}
	if got := tracker.Online(now.Add(time.Minute)); len(got) != 0 {
		t.Fatalf("expired: %v", got)
	}
	closeSession()
}

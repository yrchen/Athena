package app

import (
	"errors"
	"testing"
	"time"

	"athena-go/internal/identity"
	"athena-go/internal/storage/sqlite"
)

func TestAccountLifecycle(t *testing.T) {
	ctx := t.Context()
	c, err := sqlite.Open(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	staff, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Bootstrap(ctx, "second", "another synthetic password"); err == nil {
		t.Fatal("bootstrap succeeded twice")
	}
	now := time.Unix(1700000000, 0)
	code, err := c.IssueCode(ctx, staff, "", now)
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.Redeem(ctx, false, "reader", "synthetic member password", code, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Redeem(ctx, false, "second", "another synthetic password", code, now); err == nil {
		t.Fatal("invitation accepted twice")
	}
	reset, err := c.IssueCode(ctx, staff, "reader", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Redeem(ctx, true, "reader", "replacement synthetic password", reset, now.Add(time.Hour)); err == nil {
		t.Fatal("expired reset accepted")
	}
	if _, err := c.Redeem(ctx, true, "reader", "replacement synthetic password", reset, now); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckSession(ctx, first); !errors.Is(err, identity.ErrSessionExpired) {
		t.Fatalf("old session check: %v", err)
	}
	if _, err := c.Authenticate(ctx, "reader", "synthetic member password"); err == nil {
		t.Fatal("old password accepted")
	}
	if _, err := c.Authenticate(ctx, "reader", "replacement synthetic password"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Redeem(ctx, true, "reader", "replacement synthetic password", reset, now); err == nil {
		t.Fatal("reset accepted twice")
	}
}

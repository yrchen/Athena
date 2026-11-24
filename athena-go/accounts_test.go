package main

import (
	"errors"
	"testing"
	"time"
)

func TestAccountLifecycle(t *testing.T) {
	ctx := t.Context()
	c, err := openCatalog(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	staff, err := c.bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.bootstrap(ctx, "second", "another synthetic password"); err == nil {
		t.Fatal("bootstrap succeeded twice")
	}
	now := time.Unix(1700000000, 0)
	code, err := c.issueCode(ctx, staff, "", now)
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.redeem(ctx, false, "reader", "synthetic member password", code, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.redeem(ctx, false, "second", "another synthetic password", code, now); err == nil {
		t.Fatal("invitation accepted twice")
	}
	reset, err := c.issueCode(ctx, staff, "reader", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.redeem(ctx, true, "reader", "replacement synthetic password", reset, now.Add(time.Hour)); err == nil {
		t.Fatal("expired reset accepted")
	}
	if _, err := c.redeem(ctx, true, "reader", "replacement synthetic password", reset, now); err != nil {
		t.Fatal(err)
	}
	if err := c.checkSession(ctx, c.db, first); !errors.Is(err, errSessionExpired) {
		t.Fatalf("old session check: %v", err)
	}
	if _, err := c.authenticate(ctx, "reader", "synthetic member password"); err == nil {
		t.Fatal("old password accepted")
	}
	if _, err := c.authenticate(ctx, "reader", "replacement synthetic password"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.redeem(ctx, true, "reader", "replacement synthetic password", reset, now); err == nil {
		t.Fatal("reset accepted twice")
	}
}

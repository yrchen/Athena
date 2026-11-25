package sqlite

import (
	"strings"
	"testing"
	"time"

	"athena-go/internal/identity"
)

func TestLegacyMemberTransition(t *testing.T) {
	ctx := t.Context()
	c, err := Open(ctx, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := identity.New(c)
	manifest := "source_id,name\n42,member42\n"
	if _, err = c.ImportLegacyMembers(ctx, strings.NewReader(manifest)); err == nil {
		t.Fatal("import before bootstrap")
	}
	admin, err := s.Bootstrap(ctx, "administrator", "synthetic-password")
	if err != nil {
		t.Fatal(err)
	}
	report, err := c.ImportLegacyMembers(ctx, strings.NewReader(manifest))
	if err != nil || report.Imported != 1 {
		t.Fatalf("import: %+v %v", report, err)
	}
	report, err = c.ImportLegacyMembers(ctx, strings.NewReader(manifest))
	if err != nil || report.Unchanged != 1 {
		t.Fatalf("repeat: %+v %v", report, err)
	}
	if _, err := c.ImportLegacyMembers(ctx, strings.NewReader("source_id,name\n43,member43\n44,administrator\n")); err == nil {
		t.Fatal("collision accepted")
	}
	var leftovers int
	if err := c.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM accounts WHERE name='member43') + (SELECT count(*) FROM legacy_members WHERE source_id=43)`).Scan(&leftovers); err != nil || leftovers != 0 {
		t.Fatalf("partial import: %d %v", leftovers, err)
	}
	if _, err := s.Authenticate(ctx, "member42", "synthetic-password"); err == nil {
		t.Fatal("unclaimed member authenticated")
	}
	now := time.Now()
	code, err := s.IssueCode(ctx, admin, "member42", now)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Redeem(ctx, true, "member42", "new-synthetic-password", code, now)
	if err != nil || p.Staff || p.SystemAdmin {
		t.Fatalf("reset: %+v %v", p, err)
	}
	if _, err := s.Authenticate(ctx, "member42", "new-synthetic-password"); err != nil {
		t.Fatal(err)
	}
	report, err = c.ImportLegacyMembers(ctx, strings.NewReader(manifest))
	if err != nil || report.Unchanged != 1 {
		t.Fatalf("repeat after reset: %+v %v", report, err)
	}
	if _, err := s.Authenticate(ctx, "member42", "new-synthetic-password"); err != nil {
		t.Fatal(err)
	}
}

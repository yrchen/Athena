package sqlite

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"athena-go/internal/identity"
	"athena-go/internal/mail"
)

func TestLegacyPrivateMail(t *testing.T) {
	ctx := t.Context()
	c, err := Open(ctx, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := identity.New(c)
	admin, err := s.Bootstrap(ctx, "administrator", "synthetic-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ImportLegacyMembers(ctx, strings.NewReader("source_id,name\n1,sender\n2,recipient\n3,other\n")); err != nil {
		t.Fatal(err)
	}
	data := "source_id,sender_id,recipient_id,subject,body,sent_at\n1,1,2,synthetic subject,synthetic body,1700000000\n"
	if report, err := c.ImportLegacyPrivate(ctx, "mail", strings.NewReader(data)); err != nil || report.Imported != 1 {
		t.Fatalf("import: %+v %v", report, err)
	}
	if report, err := c.ImportLegacyPrivate(ctx, "mail", strings.NewReader(data)); err != nil || report.Unchanged != 1 {
		t.Fatalf("repeat: %+v %v", report, err)
	}
	if _, err := c.ImportLegacyPrivate(ctx, "mail", strings.NewReader(data+"2,1,2,new subject,new body,1700000000\n3,1,99,subject,body,1700000000\n")); err == nil {
		t.Fatal("unmapped recipient accepted")
	}
	if _, err := c.ImportLegacyPrivate(ctx, "mail", strings.NewReader(strings.Replace(data, "synthetic body", "changed body", 1))); err == nil {
		t.Fatal("changed source accepted")
	}
	var count int
	if err := c.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM private_mail)+(SELECT count(*) FROM legacy_mail)`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("partial import: %d %v", count, err)
	}
	activate := func(name string) identity.Principal {
		t.Helper()
		now := time.Now()
		code, err := s.IssueCode(ctx, admin, name, now)
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.Redeem(ctx, true, name, "new-synthetic-password", code, now)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	recipient, other := activate("recipient"), activate("other")
	m := mail.New(c)
	entries, err := m.Inbox(ctx, recipient)
	if err != nil || len(entries) != 1 {
		t.Fatalf("inbox: %+v %v", entries, err)
	}
	msg, err := m.ReadMail(ctx, recipient, entries[0].ID)
	if err != nil || msg.Body != "synthetic body" || msg.Author != "sender" || msg.SentAt != 1700000000 {
		t.Fatalf("mail: %+v %v", msg, err)
	}
	if _, err := m.ReadMail(ctx, other, entries[0].ID); err == nil {
		t.Fatal("unrelated member read mail")
	}
}

func TestLegacyFavorites(t *testing.T) {
	ctx := t.Context()
	c, err := Open(ctx, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := identity.New(c)
	if _, err := s.Bootstrap(ctx, "administrator", "synthetic-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ImportLegacyMembers(ctx, strings.NewReader("source_id,name\n1,member1\n")); err != nil {
		t.Fatal(err)
	}
	if err := c.write(ctx, func(tx *sql.Tx) error {
		id, err := insertBoard(ctx, tx, "Synthetic", true)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO legacy_boards VALUES (?,?,?)", "Public", id, 1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	data := "member_id,board_name\n1,Public\n"
	if _, err := c.ImportLegacyPrivate(ctx, "favorites", strings.NewReader(data+"1,Unknown\n")); err == nil {
		t.Fatal("unknown board accepted")
	}
	if r, err := c.ImportLegacyPrivate(ctx, "favorites", strings.NewReader(data)); err != nil || r.Imported != 1 {
		t.Fatalf("import %v %v", r, err)
	}
	if _, err := c.db.ExecContext(ctx, "DELETE FROM member_favorites"); err != nil {
		t.Fatal(err)
	}
	if r, err := c.ImportLegacyPrivate(ctx, "favorites", strings.NewReader(data)); err != nil || r.Unchanged != 1 {
		t.Fatalf("repeat %v %v", r, err)
	}
	var count int
	if err := c.db.QueryRowContext(ctx, "SELECT count(*) FROM member_favorites").Scan(&count); err != nil || count != 0 {
		t.Fatalf("changed member preference %d %v", count, err)
	}
}

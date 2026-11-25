package main

import (
	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/storage/sqlite"
	"errors"
	"strings"
	"testing"
)

func TestPrivateInboxAndMailLimits(t *testing.T) {
	ctx := t.Context()
	c, err := sqlite.Open(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sender, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	reader := addTestMember(t, c, sender, "reader")
	other := addTestMember(t, c, sender, "onlooker")
	subject := strings.Repeat("字", 120)
	body := strings.Repeat("a", 16*1024)
	id, err := c.SendMail(ctx, sender, reader.Name, subject, body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SendMail(ctx, sender, reader.Name, subject+"字", body); !errors.Is(err, article.ErrInvalidText) {
		t.Fatalf("subject limit: %v", err)
	}
	if _, err := c.SendMail(ctx, sender, reader.Name, subject, body+"a"); !errors.Is(err, article.ErrInvalidText) {
		t.Fatalf("body limit: %v", err)
	}
	if entries, err := c.Inbox(ctx, other); err != nil || len(entries) != 0 {
		t.Fatalf("other reader inbox %+v: %v", entries, err)
	}
	for _, member := range []identity.Principal{sender, other} {
		if message, err := c.ReadMail(ctx, member, id); !errors.Is(err, identity.ErrUnavailable) {
			t.Fatalf("mail exposed: subject length %d, error %v", len(message.Title), err)
		}
	}
	if entries, err := c.Inbox(ctx, reader); err != nil || len(entries) != 1 || entries[0].ID != id {
		t.Fatalf("recipient inbox: %v %v", entries, err)
	}
	message, err := c.ReadMail(ctx, reader, id)
	if err != nil || message.Author != sender.Name || message.Body != body || message.Title != subject {
		t.Fatalf("recipient mail: sender %q, body length %d, error %v", message.Author, len(message.Body), err)
	}
}

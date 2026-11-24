package main

import (
	"errors"
	"strings"
	"testing"
)

func TestPrivateInboxAndMailLimits(t *testing.T) {
	ctx := t.Context()
	c, err := openCatalog(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sender, err := c.bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	reader := addTestMember(t, c, sender, "reader")
	other := addTestMember(t, c, sender, "onlooker")
	subject := strings.Repeat("字", 120)
	body := strings.Repeat("a", 16*1024)
	id, err := c.sendMail(ctx, sender, reader.name, subject, body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.sendMail(ctx, sender, reader.name, subject+"字", body); !errors.Is(err, errInvalidText) {
		t.Fatalf("subject limit: %v", err)
	}
	if _, err := c.sendMail(ctx, sender, reader.name, subject, body+"a"); !errors.Is(err, errInvalidText) {
		t.Fatalf("body limit: %v", err)
	}
	if entries, err := c.inbox(ctx, other); err != nil || len(entries) != 0 {
		t.Fatalf("other reader inbox %+v: %v", entries, err)
	}
	for _, identity := range []principal{sender, other} {
		if message, err := c.readMail(ctx, identity, id); !errors.Is(err, errUnavailable) {
			t.Fatalf("mail exposed: subject length %d, error %v", len(message.title), err)
		}
	}
	if entries, err := c.inbox(ctx, reader); err != nil || len(entries) != 1 || entries[0].id != id {
		t.Fatalf("recipient inbox: %v %v", entries, err)
	}
	message, err := c.readMail(ctx, reader, id)
	if err != nil || message.author != sender.name || message.body != body || message.title != subject {
		t.Fatalf("recipient mail: sender %q, body length %d, error %v", message.author, len(message.body), err)
	}
}

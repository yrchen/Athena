package app

import (
	"context"
	"io"
	"io/fs"

	"athena-go/internal/administration"
	"athena-go/internal/archive"
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/communication"
	"athena-go/internal/identity"
	"athena-go/internal/legacy"
	"athena-go/internal/mail"
	"athena-go/internal/presence"
	"athena-go/internal/reading"
	"athena-go/internal/storage/sqlite"
)

type archiveManager interface{ archive.Manager }

type accountOperations interface {
	identity.Accounts
	Bootstrap(context.Context, string, string) (identity.Principal, error)
}

// station assembles the domain services and the read/maintenance adapters;
// transports receive only their own domain contracts.
type station struct {
	accountOperations
	board.Catalog
	board.Manager
	article.Writer
	administration.Moderation
	mail.Mailbox
	reading.Library
	archiveManager
	legacy.Importer
	legacy.MemberImporter
	legacy.PrivateImporter
	*presence.Tracker
	communication.Messenger
	io.Closer
}

func openStation(ctx context.Context, file string, demo fs.FS, report func(string, ...any)) (*station, error) {
	store, err := sqlite.Open(ctx, file, demo, report)
	if err != nil {
		return nil, err
	}
	tracker := presence.New()
	accounts := identity.New(store)
	return &station{
		accountOperations: accounts,
		Catalog:           store,
		Manager:           board.New(store),
		Writer:            article.New(store),
		Moderation:        administration.New(store),
		Mailbox:           mail.New(store),
		Library:           store,
		archiveManager:    store,
		Importer:          store,
		MemberImporter:    store,
		PrivateImporter:   store,
		Tracker:           tracker,
		Messenger:         communication.New(tracker, accounts.CheckSession),
		Closer:            store,
	}, nil
}

func (s *station) OnlineMembers(ctx context.Context, viewer identity.Principal) ([]string, error) {
	return s.Tracker.OnlineMembers(ctx, viewer, s.CheckSession)
}

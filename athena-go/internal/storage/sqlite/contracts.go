package sqlite

import (
	"athena-go/internal/administration"
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/identity"
	"athena-go/internal/legacy"
	"athena-go/internal/mail"
)

// Verify the storage adapter satisfies the domain contracts at compile time.
var (
	_ identity.Accounts         = (*Catalog)(nil)
	_ board.Catalog             = (*Catalog)(nil)
	_ board.Manager             = (*Catalog)(nil)
	_ article.Writer            = (*Catalog)(nil)
	_ administration.Moderation = (*Catalog)(nil)
	_ mail.Mailbox              = (*Catalog)(nil)
	_ legacy.Importer           = (*Catalog)(nil)
	_ board.Reader              = catalogReader{}
)

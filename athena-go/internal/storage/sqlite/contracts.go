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
	_ identity.Repository       = (*Catalog)(nil)
	_ board.Catalog             = (*Catalog)(nil)
	_ board.Repository          = (*Catalog)(nil)
	_ article.Repository        = (*Catalog)(nil)
	_ administration.Repository = (*Catalog)(nil)
	_ mail.Repository           = (*Catalog)(nil)
	_ legacy.Importer           = (*Catalog)(nil)
	_ board.Reader              = catalogReader{}
)

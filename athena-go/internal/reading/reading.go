package reading

import (
	"athena-go/internal/article"
	"athena-go/internal/identity"
	"context"
	"errors"
)

type Kind string

const (
	Favorite   Kind = "favorite"
	Collection Kind = "collection"
)

var ErrInvalidProgress = errors.New("閱讀進度須為 0 至 100")

type State struct {
	Read     bool
	Progress int
}

type Library interface {
	Saved(context.Context, identity.Principal, Kind) ([]article.Entry, error)
	SetSaved(context.Context, identity.Principal, Kind, int64, bool) error
	ReadingState(context.Context, identity.Principal, int64) (State, error)
	SetRead(context.Context, identity.Principal, int64, bool) error
	SetProgress(context.Context, identity.Principal, int64, int) error
}

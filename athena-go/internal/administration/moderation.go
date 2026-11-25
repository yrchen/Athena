package administration

import (
	"context"

	"athena-go/internal/article"
	"athena-go/internal/identity"
)

type ModerationEvent struct {
	Actor  string
	Hidden bool
	Reason string
	At     int64
}
type Moderation interface {
	Moderate(context.Context, identity.Principal, int64, bool, string) error
	ModerationLog(context.Context, identity.Principal, int64) ([]ModerationEvent, error)
}

func validateReason(reason string) error {
	if !article.ValidTitle(reason) {
		return article.ErrInvalidText
	}
	return nil
}

type Repository interface {
	SetModeration(context.Context, identity.Principal, int64, bool, string) error
	ModerationLog(context.Context, identity.Principal, int64) ([]ModerationEvent, error)
}
type Service struct{ store Repository }

func New(store Repository) Service { return Service{store: store} }
func (s Service) Moderate(ctx context.Context, p identity.Principal, id int64, hidden bool, reason string) error {
	if err := validateReason(reason); err != nil {
		return err
	}
	return s.store.SetModeration(ctx, p, id, hidden, reason)
}
func (s Service) ModerationLog(ctx context.Context, p identity.Principal, id int64) ([]ModerationEvent, error) {
	return s.store.ModerationLog(ctx, p, id)
}

var _ Moderation = Service{}

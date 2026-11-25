package administration

import (
	"context"

	"athena-go/internal/article"
	"athena-go/internal/identity"
)

type ModerationEvent struct {
	Actor  string
	Action string
	Hidden bool
	Reason string
	At     int64
}
type Moderation interface {
	CanModerate(context.Context, identity.Principal, int64) (bool, error)
	DeleteArticle(context.Context, identity.Principal, int64, bool, string) error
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
	CanModerate(context.Context, identity.Principal, int64) (bool, error)
	SetDeletion(context.Context, identity.Principal, int64, bool, string) error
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
func (s Service) DeleteArticle(ctx context.Context, p identity.Principal, id int64, deleted bool, reason string) error {
	if err := validateReason(reason); err != nil {
		return err
	}
	return s.store.SetDeletion(ctx, p, id, deleted, reason)
}
func (s Service) ModerationLog(ctx context.Context, p identity.Principal, id int64) ([]ModerationEvent, error) {
	return s.store.ModerationLog(ctx, p, id)
}

func (s Service) CanModerate(ctx context.Context, p identity.Principal, boardID int64) (bool, error) {
	return s.store.CanModerate(ctx, p, boardID)
}

var _ Moderation = Service{}

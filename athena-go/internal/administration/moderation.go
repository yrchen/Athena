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

func ValidateReason(reason string) error {
	if !article.ValidTitle(reason) {
		return article.ErrInvalidText
	}
	return nil
}

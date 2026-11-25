package mail

import (
	"context"

	"athena-go/internal/article"
	"athena-go/internal/identity"
)

type Message struct {
	Title  string
	Body   string
	Author string
	SentAt int64
}
type Mailbox interface {
	SendMail(context.Context, identity.Principal, string, string, string) (int64, error)
	Inbox(context.Context, identity.Principal) ([]article.Entry, error)
	ReadMail(context.Context, identity.Principal, int64) (Message, error)
}

func ValidateMessage(subject, body string) error {
	if !article.ValidTitle(subject) || !article.ValidBody(body) {
		return article.ErrInvalidText
	}
	return nil
}

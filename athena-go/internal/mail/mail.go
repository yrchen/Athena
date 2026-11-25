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

func validateMessage(subject, body string) error {
	if !article.ValidTitle(subject) || !article.ValidBody(body) {
		return article.ErrInvalidText
	}
	return nil
}

type Repository interface {
	DeliverMail(context.Context, identity.Principal, string, string, string) (int64, error)
	Inbox(context.Context, identity.Principal) ([]article.Entry, error)
	ReadMail(context.Context, identity.Principal, int64) (Message, error)
}
type Service struct{ store Repository }

func New(store Repository) Service { return Service{store: store} }
func (s Service) SendMail(ctx context.Context, p identity.Principal, recipient, subject, body string) (int64, error) {
	if err := validateMessage(subject, body); err != nil {
		return 0, err
	}
	return s.store.DeliverMail(ctx, p, recipient, subject, body)
}
func (s Service) Inbox(ctx context.Context, p identity.Principal) ([]article.Entry, error) {
	return s.store.Inbox(ctx, p)
}
func (s Service) ReadMail(ctx context.Context, p identity.Principal, id int64) (Message, error) {
	return s.store.ReadMail(ctx, p, id)
}

var _ Mailbox = Service{}

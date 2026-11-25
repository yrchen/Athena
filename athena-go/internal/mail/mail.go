package mail

import (
	"athena-go/internal/article"
	"athena-go/internal/identity"
	"context"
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

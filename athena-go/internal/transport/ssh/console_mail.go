package sshtransport

import (
	"context"
	"fmt"
	"time"

	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/transport"
)

func consoleMailCommand(ctx context.Context, c Backend, p identity.Principal, term *console, args []string) error {
	switch {
	case len(args) == 1 && args[0] == "inbox":
		items, err := c.Inbox(ctx, p)
		return printEntries(term, items, err)
	case len(args) == 2 && args[0] == "mail":
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		mail, err := c.ReadMail(ctx, p, id)
		if err != nil {
			return err
		}
		return term.print(fmt.Sprintf("%s\n寄件者 %s · %s\n\n%s\n", article.PlainText(mail.Title), mail.Author,
			time.Unix(mail.SentAt, 0).UTC().Format(time.RFC3339), article.PlainText(mail.Body)))
	case len(args) == 2 && args[0] == "send":
		subject, err := term.ask("主旨: ")
		if err != nil {
			return err
		}
		body, err := term.compose()
		if err != nil {
			return err
		}
		if _, err := c.SendMail(ctx, p, args[1], subject, body); err != nil {
			return err
		}
		return term.print("已寄出站內信。\n")
	default:
		return term.print("用法：inbox｜mail 信件編號｜send 帳號\n")
	}
}

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const mailSchema = `
CREATE TABLE private_mail (
    id INTEGER PRIMARY KEY,
    sender_id INTEGER NOT NULL REFERENCES accounts(id),
    recipient_id INTEGER NOT NULL REFERENCES accounts(id),
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    sent_at INTEGER NOT NULL
);
CREATE INDEX private_mail_inbox ON private_mail(recipient_id,id);
`

func (c *catalog) sendMail(ctx context.Context, p principal, recipient, subject, body string) (int64, error) {
	if !validTitle(subject) || !validBody(body) {
		return 0, errInvalidText
	}
	var id int64
	err := c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `
INSERT INTO private_mail(sender_id,recipient_id,subject,body,sent_at)
SELECT ?,id,?,?,? FROM accounts WHERE name = ? RETURNING id`, p.id, subject, body, time.Now().Unix(), recipient).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return errUnavailable
		}
		return err
	})
	return id, err
}

const inboxRecipient = `private_mail.recipient_id = ? AND EXISTS (
	SELECT 1 FROM accounts WHERE accounts.id = private_mail.recipient_id AND generation = ?
)`

func (c *catalog) inbox(ctx context.Context, p principal) ([]catalogEntry, error) {
	return queryEntries(ctx, c.db, "SELECT id, subject FROM private_mail WHERE "+inboxRecipient+" ORDER BY id DESC", p.id, p.generation)
}

type mailMessage struct {
	title  string
	body   string
	author string
	sentAt int64
}

func (c *catalog) readMail(ctx context.Context, p principal, id int64) (mailMessage, error) {
	var mail mailMessage
	err := c.db.QueryRowContext(ctx, `
SELECT private_mail.subject,private_mail.body,accounts.name,private_mail.sent_at
FROM private_mail JOIN accounts ON accounts.id = private_mail.sender_id
WHERE private_mail.id = ? AND `+inboxRecipient, id, p.id, p.generation).
		Scan(&mail.title, &mail.body, &mail.author, &mail.sentAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = errUnavailable
	}
	return mail, err
}

func consoleMailCommand(ctx context.Context, c *catalog, p principal, term *console, args []string) error {
	switch {
	case len(args) == 1 && args[0] == "inbox":
		items, err := c.inbox(ctx, p)
		return printEntries(term, items, err)
	case len(args) == 2 && args[0] == "mail":
		id, err := positiveID(args[1])
		if err != nil {
			return err
		}
		mail, err := c.readMail(ctx, p, id)
		if err != nil {
			return err
		}
		return term.print(fmt.Sprintf("%s\n寄件者 %s · %s\n\n%s\n", plainText(mail.title), mail.author,
			time.Unix(mail.sentAt, 0).UTC().Format(time.RFC3339), plainText(mail.body)))
	case len(args) == 2 && args[0] == "send":
		subject, err := term.ask("主旨: ")
		if err != nil {
			return err
		}
		body, err := term.compose()
		if err != nil {
			return err
		}
		if _, err := c.sendMail(ctx, p, args[1], subject, body); err != nil {
			return err
		}
		return term.print("已寄出站內信。\n")
	default:
		return term.print("用法：inbox｜mail 信件編號｜send 帳號\n")
	}
}

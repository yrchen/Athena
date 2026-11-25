package sqlite

import (
	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/mail"
	"context"
	"database/sql"
	"errors"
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

func (c *Catalog) SendMail(ctx context.Context, p identity.Principal, recipient, subject, body string) (int64, error) {
	if !article.ValidTitle(subject) || !article.ValidBody(body) {
		return 0, article.ErrInvalidText
	}
	var id int64
	err := c.write(ctx, func(tx *sql.Tx) error {
		if err := c.checkSession(ctx, tx, p); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `
INSERT INTO private_mail(sender_id,recipient_id,subject,body,sent_at)
SELECT ?,id,?,?,? FROM accounts WHERE name = ? RETURNING id`, p.ID, subject, body, time.Now().Unix(), recipient).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrUnavailable
		}
		return err
	})
	return id, err
}

const inboxRecipient = `private_mail.recipient_id = ? AND EXISTS (
	SELECT 1 FROM accounts WHERE accounts.id = private_mail.recipient_id AND generation = ?
)`

func (c *Catalog) Inbox(ctx context.Context, p identity.Principal) ([]article.Entry, error) {
	return queryEntries(ctx, c.db, "SELECT id, subject FROM private_mail WHERE "+inboxRecipient+" ORDER BY id DESC", p.ID, p.Generation)
}

func (c *Catalog) ReadMail(ctx context.Context, p identity.Principal, id int64) (mail.Message, error) {
	var mail mail.Message
	err := c.db.QueryRowContext(ctx, `
SELECT private_mail.subject,private_mail.body,accounts.name,private_mail.sent_at
FROM private_mail JOIN accounts ON accounts.id = private_mail.sender_id
WHERE private_mail.id = ? AND `+inboxRecipient, id, p.ID, p.Generation).
		Scan(&mail.Title, &mail.Body, &mail.Author, &mail.SentAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = identity.ErrUnavailable
	}
	return mail, err
}

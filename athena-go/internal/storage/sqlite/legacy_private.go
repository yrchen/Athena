package sqlite

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"athena-go/internal/article"
	"athena-go/internal/legacy"
)

const legacyPrivateSchema = `
CREATE TABLE legacy_mail (
 source_id INTEGER PRIMARY KEY CHECK(source_id > 0),
 mail_id INTEGER NOT NULL UNIQUE REFERENCES private_mail(id)
 );
CREATE TABLE legacy_favorites (
 account_id INTEGER NOT NULL REFERENCES accounts(id),
 board_id INTEGER NOT NULL REFERENCES boards(id),
 PRIMARY KEY(account_id,board_id)
);`

// ImportLegacyPrivate imports an explicitly selected, normalized private-data file.
func (c *Catalog) ImportLegacyPrivate(ctx context.Context, kind string, input io.Reader) (legacy.MemberReport, error) {
	var report legacy.MemberReport
	if kind == "favorites" {
		return c.importLegacyFavorites(ctx, input)
	}
	if kind != "mail" {
		return report, errors.New("不支援的私有資料類型")
	}
	reader := csv.NewReader(input)
	reader.FieldsPerRecord = 6
	header, err := reader.Read()
	if err != nil || strings.Join(header, ",") != "source_id,sender_id,recipient_id,subject,body,sent_at" {
		return report, errors.New("私信對照表格式錯誤")
	}
	err = c.write(ctx, func(tx *sql.Tx) error {
		seen := map[int64]bool{}
		for row := 2; ; row++ {
			fields, err := reader.Read()
			if errors.Is(err, io.EOF) {
				return nil
			}
			invalid := fmt.Errorf("私信對照表第 %d 筆格式或對照錯誤", row)
			if err != nil {
				return invalid
			}
			id, e1 := strconv.ParseInt(fields[0], 10, 64)
			sender, e2 := strconv.ParseInt(fields[1], 10, 64)
			recipient, e3 := strconv.ParseInt(fields[2], 10, 64)
			sent, e4 := strconv.ParseInt(fields[5], 10, 64)
			if e1 != nil || e2 != nil || e3 != nil || e4 != nil || id <= 0 || sender <= 0 || recipient <= 0 || sent <= 0 || seen[id] || !article.ValidTitle(fields[3]) || !article.ValidBody(fields[4]) {
				return invalid
			}
			seen[id] = true
			var from, to int64
			if err := tx.QueryRowContext(ctx, `SELECT s.account_id,r.account_id FROM legacy_members s CROSS JOIN legacy_members r WHERE s.source_id=? AND r.source_id=?`, sender, recipient).Scan(&from, &to); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return invalid
				}
				return err
			}
			var match bool
			err = tx.QueryRowContext(ctx, `SELECT p.sender_id=? AND p.recipient_id=? AND p.subject=? AND p.body=? AND p.sent_at=? FROM legacy_mail m JOIN private_mail p ON p.id=m.mail_id WHERE m.source_id=?`, from, to, fields[3], fields[4], sent, id).Scan(&match)
			if err == nil {
				if !match {
					return invalid
				}
				report.Unchanged++
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			var mailID int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO private_mail(sender_id,recipient_id,subject,body,sent_at) VALUES(?,?,?,?,?) RETURNING id`, from, to, fields[3], fields[4], sent).Scan(&mailID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO legacy_mail(source_id,mail_id) VALUES(?,?)`, id, mailID); err != nil {
				return err
			}
			report.Imported++
		}
	})
	if err != nil {
		return legacy.MemberReport{}, err
	}
	return report, nil
}

// Preserve the first import history independently of later member edits.
func (c *Catalog) importLegacyFavorites(ctx context.Context, input io.Reader) (legacy.MemberReport, error) {
	var report legacy.MemberReport
	reader := csv.NewReader(input)
	reader.FieldsPerRecord = 2
	header, err := reader.Read()
	if err != nil || header[0] != "member_id" || header[1] != "board_name" {
		return report, errors.New("最愛看板對照表格式錯誤")
	}
	err = c.write(ctx, func(tx *sql.Tx) error {
		for row := 2; ; row++ {
			fields, err := reader.Read()
			if errors.Is(err, io.EOF) {
				return nil
			}
			invalid := fmt.Errorf("最愛看板對照表第 %d 筆格式或對照錯誤", row)
			if err != nil {
				return invalid
			}
			member, err := strconv.ParseInt(fields[0], 10, 64)
			if err != nil || member <= 0 || fields[1] == "" {
				return invalid
			}
			var account, board int64
			err = tx.QueryRowContext(ctx, `SELECT m.account_id,b.board_id FROM legacy_members m CROSS JOIN legacy_boards b JOIN boards ON boards.id=b.board_id WHERE m.source_id=? AND b.name=? AND boards.public=1`, member, fields[1]).Scan(&account, &board)
			if errors.Is(err, sql.ErrNoRows) {
				return invalid
			}
			if err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, `INSERT INTO legacy_favorites(account_id,board_id) VALUES(?,?) ON CONFLICT DO NOTHING`, account, board)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n == 0 {
				report.Unchanged++
				continue
			}
			result, err = tx.ExecContext(ctx, `INSERT INTO member_favorites(account_id,board_id) VALUES(?,?) ON CONFLICT DO NOTHING`, account, board)
			if err != nil {
				return err
			}
			n, err = result.RowsAffected()
			if err != nil {
				return err
			}
			if n == 0 {
				report.Unchanged++
			} else {
				report.Imported++
			}
		}
	})
	if err != nil {
		return legacy.MemberReport{}, err
	}
	return report, nil
}

package sshtransport

import (
	"context"
	"fmt"
	"strings"
	"time"

	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/transport"
)

func (term *console) ask(prompt string) (string, error) {
	if err := term.print(prompt); err != nil {
		return "", err
	}
	return term.line(512)
}

func (term *console) compose() (string, error) {
	if err := term.print("輸入內文。單獨一行 . 送出，.. 可輸入一個句點。\n"); err != nil {
		return "", err
	}
	var body strings.Builder
	overflow := false
	lines := 0
	for {
		line, err := term.line(article.MaxBodyBytes)
		if err == errInputLarge {
			overflow = true
			continue
		}
		if err != nil {
			return "", err
		}
		if line == "." {
			if overflow {
				return "", errInputLarge
			}
			return body.String(), nil
		}
		if overflow {
			continue
		}
		if lines > 0 {
			body.WriteByte('\n')
		}
		lines++
		if line == ".." {
			line = "."
		}
		body.WriteString(line)
		if body.Len() > article.MaxBodyBytes {
			overflow = true
		}
	}
}

func consoleBoardCommand(ctx context.Context, c Backend, p identity.Principal, term *console, args []string) error {
	switch {
	case len(args) == 2 && args[0] == "mkboard":
		if !p.Staff {
			return identity.ErrDenied
		}
		if args[1] != "public" && args[1] != "members" {
			return term.print("用法：mkboard public 或 mkboard members\n")
		}
		title, err := term.ask("看板名稱: ")
		if err != nil {
			return err
		}
		id, err := c.CreateBoard(ctx, p, title, args[1] == "public")
		if err != nil {
			return err
		}
		return term.print(fmt.Sprintf("已建立看板 %d\n", id))
	case len(args) == 3 && args[0] == "staff":
		if args[2] != "on" && args[2] != "off" {
			return term.print("用法：staff 帳號 on 或 off\n")
		}
		if err := c.SetStaff(ctx, p, args[1], args[2] == "on"); err != nil {
			return err
		}
		return term.print("已更新站務角色。\n")
	case len(args) == 3 && (args[0] == "moderator" || args[0] == "unmoderator"):
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		if args[0] == "unmoderator" {
			if err := c.RemoveModerator(ctx, p, id, args[2]); err != nil {
				return err
			}
			return term.print("已取消板主。\n")
		}
		if err := c.AssignModerator(ctx, p, id, args[2]); err != nil {
			return err
		}
		return term.print("已指派板主。\n")
	case len(args) == 2 && (args[0] == "post" || args[0] == "reply"):
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		var boardID, replyTo int64
		var title string
		if args[0] == "post" {
			boardID = id
			title, err = term.ask("主旨: ")
			if err != nil {
				return err
			}
		} else {
			replyTo = id
		}
		body, err := term.compose()
		if err != nil {
			return err
		}
		article, err := c.Post(ctx, p, boardID, replyTo, title, body)
		if err != nil {
			return err
		}
		return term.print(fmt.Sprintf("已發表 %d\n", article))
	case len(args) == 2 && (args[0] == "hide" || args[0] == "restore" || args[0] == "delete" || args[0] == "undelete"):
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		reason, err := term.ask("原因: ")
		if err != nil {
			return err
		}
		if args[0] == "delete" || args[0] == "undelete" {
			if err := c.DeleteArticle(ctx, p, id, args[0] == "delete", reason); err != nil {
				return err
			}
		} else if err := c.Moderate(ctx, p, id, args[0] == "hide", reason); err != nil {
			return err
		}
		return term.print("板務狀態已更新。\n")
	case len(args) == 2 && args[0] == "audit":
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		events, err := c.ModerationLog(ctx, p, id)
		if err != nil {
			return err
		}
		for _, event := range events {
			action := map[string]string{"hide": "隱藏", "restore": "恢復", "delete": "刪除", "undelete": "復原刪除"}[event.Action]
			if err := term.print(fmt.Sprintf("%s %s %s %s\n", time.Unix(event.At, 0).UTC().Format(time.RFC3339), event.Actor, action, article.PlainText(event.Reason))); err != nil {
				return err
			}
		}
		return nil
	default:
		return term.print("請輸入 help 查看用法。\n")
	}
}

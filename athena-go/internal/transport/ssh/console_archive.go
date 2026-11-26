package sshtransport

import (
	"context"
	"fmt"
	"strconv"

	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/transport"
)

func consoleArchive(ctx context.Context, c Backend, p identity.Principal, term *console, args []string) error {
	if len(args) >= 3 {
		boardID, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		folder, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil || folder < 0 {
			return identity.ErrUnavailable
		}
		switch {
		case args[0] == "archive" && len(args) == 3:
			reader := c.MemberReader(p)
			folders, err := reader.ArchiveFolders(ctx, boardID, folder)
			if err != nil {
				return err
			}
			for _, f := range folders {
				if err := term.print(fmt.Sprintf("分類 %d %s\n", f.ID, article.PlainText(f.Title))); err != nil {
					return err
				}
			}
			if folder != 0 {
				items, err := reader.ArchiveItems(ctx, boardID, folder)
				return printEntries(term, items, err)
			}
			return nil
		case args[0] == "archive-mkdir" && len(args) == 3:
			title, err := term.ask("分類名稱: ")
			if err != nil {
				return err
			}
			id, err := c.CreateFolder(ctx, p, boardID, folder, title)
			if err != nil {
				return err
			}
			return term.print(fmt.Sprintf("已建立精華區分類 %d\n", id))
		case args[0] == "archive-rename" && len(args) == 3 && folder > 0:
			title, err := term.ask("分類名稱: ")
			if err != nil {
				return err
			}
			if err := c.RenameFolder(ctx, p, boardID, folder, title); err != nil {
				return err
			}
		case args[0] == "archive-rmdir" && len(args) == 3 && folder > 0:
			if err := c.RemoveFolder(ctx, p, boardID, folder); err != nil {
				return err
			}
		case (args[0] == "archive-add" || args[0] == "archive-detach") && len(args) == 4 && folder > 0:
			id, err := transport.PositiveID(args[3])
			if err != nil {
				return err
			}
			if err := c.SetArchivedArticle(ctx, p, boardID, folder, id, args[0] == "archive-add"); err != nil {
				return err
			}
		default:
			return term.print("請輸入 help 查看精華區用法。\n")
		}
		return term.print("精華區已更新。\n")
	}
	return term.print("請輸入 help 查看精華區用法。\n")
}

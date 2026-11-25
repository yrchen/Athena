package sshtransport

import (
	"context"
	"fmt"
	"strconv"

	"athena-go/internal/identity"
	"athena-go/internal/reading"
	"athena-go/internal/transport"
)

func consoleReading(ctx context.Context, c reading.Library, p identity.Principal, term *console, args []string) error {
	if len(args) == 1 && (args[0] == "favorites" || args[0] == "collections") {
		kind := reading.Favorite
		if args[0] == "collections" {
			kind = reading.Collection
		}
		entries, err := c.Saved(ctx, p, kind)
		return printEntries(term, entries, err)
	}
	if len(args) == 2 && args[0] == "reading" {
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		state, err := c.ReadingState(ctx, p, id)
		if err != nil {
			return err
		}
		label := "未讀"
		if state.Read {
			label = "已讀"
		}
		return term.print(fmt.Sprintf("%s · 閱讀進度 %d%%\n", label, state.Progress))
	}
	if len(args) == 3 {
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		if args[0] == "progress" {
			value, err := strconv.Atoi(args[2])
			if err != nil {
				return reading.ErrInvalidProgress
			}
			if err := c.SetProgress(ctx, p, id, value); err != nil {
				return err
			}
			return term.print("已更新閱讀進度。\n")
		}
		if args[2] == "on" || args[2] == "off" {
			on := args[2] == "on"
			var err error
			switch args[0] {
			case "favorite":
				err = c.SetSaved(ctx, p, reading.Favorite, id, on)
			case "collect":
				err = c.SetSaved(ctx, p, reading.Collection, id, on)
			case "markread":
				err = c.SetRead(ctx, p, id, on)
			default:
				return term.print("用法：help\n")
			}
			if err != nil {
				return err
			}
			return term.print("已更新個人閱讀。\n")
		}
	}
	return term.print("用法：favorites｜favorite 編號 on/off｜collections｜collect 編號 on/off｜reading 編號｜markread 編號 on/off｜progress 編號 0-100\n")
}

package sqlite

import (
	"context"
	"database/sql"

	"athena-go/internal/board"
)

func (reader catalogReader) SearchPage(ctx context.Context, search board.Search, number int64) (board.Page, error) {
	search, err := search.Validate()
	if err != nil {
		return board.Page{}, err
	}
	if search.Field == "board" {
		return reader.entriesPage(ctx, number, `SELECT id,title FROM boards WHERE `+readableBoard+` AND (instr(lower(name),lower(:term))>0 OR instr(lower(title),lower(:term))>0) ORDER BY id`, sql.Named("term", search.Query))
	}
	var predicate string
	switch search.Field {
	case "title":
		predicate = "instr(lower(articles.title),lower(:term))>0"
	case "author":
		predicate = "instr(lower(articles.author_name),lower(:term))>0"
	case "body":
		predicate = "instr(lower(articles.body),lower(:term))>0"
	case "date":
		predicate = "date(articles.created_at,'unixepoch')=:term"
	}
	return reader.entriesPage(ctx, number, `SELECT articles.id,articles.title FROM articles JOIN boards ON boards.id=articles.board_id WHERE `+readableArticle+` AND `+predicate+` ORDER BY articles.id`, sql.Named("term", search.Query))
}

package main

import (
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/storage/sqlite"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

func TestCatalogPersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "看板 #1?.sqlite")
	first, err := sqlite.Open(t.Context(), path, fixtures, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := sqlite.Open(t.Context(), path, fixtures, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	guest := reopened.Reader(board.GuestAccess)
	boards, err := guest.Boards(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 2 || boards[0].Title != "站務公告" || boards[1].Title != "空看板" {
		t.Fatalf("重啟後的公開看板 %v", boards)
	}
	articles, err := guest.Articles(t.Context(), boards[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 2 || articles[0].Title != "雅典娜的第一篇公告" {
		t.Fatalf("重啟後的文章清單 %v", articles)
	}
	article, err := guest.Article(t.Context(), articles[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if article.Title != "雅典娜的第一篇公告" || article.Body == "" {
		t.Fatalf("重啟後的文章 %q，內文長度 %d", article.Title, len(article.Body))
	}
}

func TestCatalogReadAccess(t *testing.T) {
	demo := fstest.MapFS{
		"fixtures/boards.json": {Data: []byte(`[
			{"title":"公開板","public":true,"articles":[
				{"title":"公開文章","file":"content.txt","encoding":"UTF-8"},
				{"title":"隱藏文章","file":"content.txt","encoding":"UTF-8","hidden":true}
			]},
			{"title":"會員板","public":false,"articles":[
				{"title":"會員文章","file":"content.txt","encoding":"UTF-8"}
			]}
		]`)},
		"fixtures/content.txt": {Data: []byte("合成文章內容")},
	}
	catalog, err := sqlite.Open(t.Context(), "", demo, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer catalog.Close()

	for _, tc := range []struct {
		name           string
		access         board.ReadAccess
		boards         []article.Entry
		memberArticles []article.Entry
	}{
		{"guest", board.GuestAccess, []article.Entry{{ID: 1, Title: "公開板"}}, nil},
		{"member", board.MemberAccess, []article.Entry{{ID: 1, Title: "公開板"}, {ID: 2, Title: "會員板"}}, []article.Entry{{ID: 3, Title: "會員文章"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			reader := catalog.Reader(tc.access)
			boards, err := reader.Boards(ctx)
			if err != nil || !slices.Equal(boards, tc.boards) {
				t.Fatalf("看板清單 %v，錯誤 %v", boards, err)
			}
			public, err := reader.Articles(ctx, 1)
			if err != nil || !slices.Equal(public, []article.Entry{{ID: 1, Title: "公開文章"}}) {
				t.Fatalf("公開板文章清單 %v，錯誤 %v", public, err)
			}
			member, err := reader.Articles(ctx, 2)
			if err != nil || !slices.Equal(member, tc.memberArticles) {
				t.Fatalf("會員板文章清單 %v，錯誤 %v", member, err)
			}
			if _, err := reader.Article(ctx, 2); !errors.Is(err, board.ErrNotFound) {
				t.Fatalf("直接讀取隱藏文章 %v", err)
			}
			if _, err := reader.Article(ctx, 999); !errors.Is(err, board.ErrNotFound) {
				t.Fatalf("讀取不存在的文章 %v", err)
			}
			article, err := reader.Article(ctx, 3)
			if tc.access == board.GuestAccess {
				if !errors.Is(err, board.ErrNotFound) {
					t.Fatalf("訪客可直接讀取會員文章 %+v，錯誤 %v", article, err)
				}
			} else if err != nil || article.Title != "會員文章" {
				t.Fatalf("會員無法讀取文章 %+v，錯誤 %v", article, err)
			}
		})
	}
}

func TestCatalogMigrationRollsBackOnFailedSeed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "athena.sqlite")
	brokenDemo := fstest.MapFS{
		"fixtures/boards.json": {Data: []byte(`[{"title":"測試板","public":true,"articles":[{"title":"缺少內文","file":"missing.txt","encoding":"UTF-8"}]}]`)},
	}
	catalog, err := sqlite.Open(t.Context(), path, brokenDemo, t.Logf)
	if err == nil {
		catalog.Close()
		t.Fatal("缺少文章內文時，示範資料初始化應失敗")
	}
	catalog, err = sqlite.Open(t.Context(), path, fixtures, t.Logf)
	if err != nil {
		t.Fatalf("失敗的初始化應可從同一資料庫重新執行: %v", err)
	}
	defer catalog.Close()
	boards, err := catalog.Reader(board.GuestAccess).Boards(t.Context())
	if err != nil || len(boards) != 2 || boards[0].Title != "站務公告" {
		t.Fatalf("重跑後的公開看板 %v，錯誤 %v", boards, err)
	}
}

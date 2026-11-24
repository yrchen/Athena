package main

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

func TestCatalogPersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "看板 #1?.sqlite")
	first, err := openCatalog(t.Context(), path, fixtures, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := openCatalog(t.Context(), path, fixtures, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	guest := reopened.reader(guestAccess)
	boards, err := guest.boards(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 2 || boards[0].title != "站務公告" || boards[1].title != "空看板" {
		t.Fatalf("重啟後的公開看板 %v", boards)
	}
	articles, err := guest.articles(t.Context(), boards[0].id)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 2 || articles[0].title != "雅典娜的第一篇公告" {
		t.Fatalf("重啟後的文章清單 %v", articles)
	}
	article, err := guest.article(t.Context(), articles[0].id)
	if err != nil {
		t.Fatal(err)
	}
	if article.title != "雅典娜的第一篇公告" || article.body == "" {
		t.Fatalf("重啟後的文章 %q，內文長度 %d", article.title, len(article.body))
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
	catalog, err := openCatalog(t.Context(), "", demo, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer catalog.Close()

	for _, tc := range []struct {
		name           string
		access         readAccess
		boards         []catalogEntry
		memberArticles []catalogEntry
	}{
		{"guest", guestAccess, []catalogEntry{{1, "公開板"}}, nil},
		{"member", memberAccess, []catalogEntry{{1, "公開板"}, {2, "會員板"}}, []catalogEntry{{3, "會員文章"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			reader := catalog.reader(tc.access)
			boards, err := reader.boards(ctx)
			if err != nil || !slices.Equal(boards, tc.boards) {
				t.Fatalf("看板清單 %v，錯誤 %v", boards, err)
			}
			public, err := reader.articles(ctx, 1)
			if err != nil || !slices.Equal(public, []catalogEntry{{1, "公開文章"}}) {
				t.Fatalf("公開板文章清單 %v，錯誤 %v", public, err)
			}
			member, err := reader.articles(ctx, 2)
			if err != nil || !slices.Equal(member, tc.memberArticles) {
				t.Fatalf("會員板文章清單 %v，錯誤 %v", member, err)
			}
			if _, err := reader.article(ctx, 2); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("直接讀取隱藏文章 %v", err)
			}
			if _, err := reader.article(ctx, 999); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("讀取不存在的文章 %v", err)
			}
			article, err := reader.article(ctx, 3)
			if tc.access == guestAccess {
				if !errors.Is(err, sql.ErrNoRows) {
					t.Fatalf("訪客可直接讀取會員文章 %+v，錯誤 %v", article, err)
				}
			} else if err != nil || article.title != "會員文章" {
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
	catalog, err := openCatalog(t.Context(), path, brokenDemo, t.Logf)
	if err == nil {
		catalog.Close()
		t.Fatal("缺少文章內文時，示範資料初始化應失敗")
	}
	catalog, err = openCatalog(t.Context(), path, fixtures, t.Logf)
	if err != nil {
		t.Fatalf("失敗的初始化應可從同一資料庫重新執行: %v", err)
	}
	defer catalog.Close()
	boards, err := catalog.reader(guestAccess).boards(t.Context())
	if err != nil || len(boards) != 2 || boards[0].title != "站務公告" {
		t.Fatalf("重跑後的公開看板 %v，錯誤 %v", boards, err)
	}
}

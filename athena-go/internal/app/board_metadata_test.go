package app

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"athena-go/internal/board"
	"athena-go/internal/transport/web"
)

func TestBoardMetadataPreservesPermanentIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "athena.sqlite")
	ctx := t.Context()
	c, err := openStation(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	staff, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	id, err := c.CreateBoard(ctx, staff, "原始標題", true)
	if err != nil {
		t.Fatal(err)
	}
	post, err := c.Post(ctx, staff, id, 0, "合成文章", "合成內文")
	if err != nil {
		t.Fatal(err)
	}
	reader := c.Reader(board.GuestAccess)
	initial, err := reader.BoardDetails(ctx, id)
	if err != nil || initial.ID != id || initial.Name == "" || initial.Title != "原始標題" || initial.Status != board.Active {
		t.Fatalf("初始看板資料：%+v, %v", initial, err)
	}
	update := board.Metadata{Name: "Discussion", Title: "新標題", Category: "合成分類", Description: "合成說明", Status: board.Archived}
	if err := c.UpdateMetadata(ctx, staff, id, update); err != nil {
		t.Fatal(err)
	}
	got, err := reader.BoardDetails(ctx, id)
	update.ID = id
	if err != nil || got != update {
		t.Fatalf("更新後看板：%+v, %v", got, err)
	}
	list, err := reader.BoardsByCategory(ctx, "合成分類")
	if err != nil || len(list) != 1 || list[0] != update {
		t.Fatalf("分類查詢：%+v, %v", list, err)
	}
	article, err := reader.Article(ctx, post)
	if err != nil || article.BoardID != id || article.Title != "合成文章" {
		t.Fatalf("原文章：%+v, %v", article, err)
	}
	response := httptest.NewRecorder()
	web.Handler(reader).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/boards/1", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "新標題") || !strings.Contains(response.Body.String(), "合成文章") {
		t.Fatalf("既有看板連結：%d, %s", response.Code, response.Body.String())
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c, err = openStation(ctx, path, nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	got, err = c.Reader(board.GuestAccess).BoardDetails(ctx, id)
	if err != nil || got != update {
		t.Fatalf("重啟後看板：%+v, %v", got, err)
	}
}

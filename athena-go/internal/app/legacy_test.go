package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"athena-go/internal/legacy"

	"golang.org/x/text/encoding/traditionalchinese"
)

func TestLegacyPreflightAndIdempotentImport(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, data []byte) {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	encode := func(value string) []byte {
		t.Helper()
		wire, err := traditionalchinese.Big5.NewEncoder().String(value)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(wire)
	}
	boards := make([]byte, 1024)
	copy(boards[:13], "Public")
	copy(boards[13:62], encode("公開存檔"))
	copy(boards[512:525], "Private")
	binary.LittleEndian.PutUint32(boards[616:620], 0o20)
	put(".BOARDS", boards)
	index := make([]byte, 384)
	writeIndex := func(offset int, file, title string) {
		copy(index[offset:offset+32], file)
		copy(index[offset+34:offset+48], "reader")
		copy(index[offset+48:offset+54], "01/01")
		copy(index[offset+54:offset+127], encode(title))
	}
	writeIndex(0, "M.946684800.A", "測試第一篇")
	writeIndex(128, "M.946684801.A", "缺檔")
	writeIndex(256, "M.946684802.A", "測試第三篇")
	put("boards/Public/.LIST", index)
	put("boards/Public/M.946684800.A", encode("早期文章"))
	put("boards/Public/M.946684802.A", append(encode("後續文章"), 0x81))
	c, err := openStation(t.Context(), "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	report, err := legacy.Scan(dir, legacy.FormatI386, []string{"Public", "Private"}, nil, nil)
	if err != nil || report.Readable != 2 || report.Missing != 1 || report.DecodingErrors != 1 || report.Skipped != 1 {
		t.Fatalf("report %+v, err %v", report, err)
	}
	before, err := c.GuestReader().Boards(t.Context())
	if err != nil || len(before) != 0 {
		t.Fatalf("dry run modified the catalog: %v %v", before, err)
	}
	for i := 0; i < 2; i++ {
		report, err := c.ImportLegacy(t.Context(), dir, legacy.FormatI386, []string{"Public", "Private"})
		if err != nil || report.Imported != 2*(1-i) {
			t.Fatalf("attempt %d: %+v %v", i, report, err)
		}
	}
	put("boards/Public/M.946684801.A", encode("補回的舊文"))
	if _, err := c.ImportLegacy(t.Context(), dir, legacy.FormatI386, []string{"Public"}); err != nil {
		t.Fatal(err)
	}
	reader := c.GuestReader()
	got, err := reader.Boards(t.Context())
	if err != nil || len(got) != 1 || got[0].Title != "公開存檔" {
		t.Fatalf("public catalog %+v %v", got, err)
	}
	articles, err := reader.Articles(t.Context(), got[0].ID)
	if err != nil || len(articles) != 3 || articles[0].Title != "測試第一篇" || articles[1].Title != "缺檔" || articles[2].Title != "測試第三篇" {
		t.Fatalf("recovered order %+v %v", articles, err)
	}
	page, err := reader.ArticlesPage(t.Context(), got[0].ID, 1)
	if err != nil || page.HasNext || !slices.Equal(page.Entries, articles) {
		t.Fatalf("legacy page order %+v %v", page, err)
	}
	first, err := reader.Article(t.Context(), articles[0].ID)
	if err != nil || first.Author != "reader" || first.Body != "早期文章" || first.CreatedAt == nil || *first.CreatedAt != 946684800 {
		t.Fatalf("archived article %+v %v", first, err)
	}
}

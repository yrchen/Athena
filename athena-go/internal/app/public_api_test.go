package app

import (
	"encoding/json"
	"encoding/xml"
	"net/http/httptest"
	"strings"
	"testing"

	"athena-go/internal/transport/web"
)

func TestPublicAPI(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateBoard(ctx, op, "Synthetic public", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateBoard(ctx, op, "Synthetic members", false); err != nil {
		t.Fatal(err)
	}
	handler := web.Handler(c.GuestReader())
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "https://example.org/api/v1/boards", nil))
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	var response struct {
		Entries []struct {
			ID         int64
			Title, URL string
		}
		Page int64
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Page != 1 || len(response.Entries) != 1 || response.Entries[0].Title != "Synthetic public" || response.Entries[0].URL != "/boards/1" {
		t.Fatalf("list %+v", response)
	}
}

func TestPublicFeeds(t *testing.T) {
	ctx := t.Context()
	c, err := openStation(ctx, "", nil, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, err := c.Bootstrap(ctx, "operator", "synthetic administrator password")
	if err != nil {
		t.Fatal(err)
	}
	boardID, err := c.CreateBoard(ctx, op, "Synthetic public", true)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 21; i++ {
		if _, err := c.Post(ctx, op, boardID, 0, "Synthetic article", "Synthetic body"); err != nil {
			t.Fatal(err)
		}
	}
	handler := web.Handler(c.GuestReader())
	for _, format := range []string{"atom", "rss"} {
		for _, page := range []string{"1", "2"} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", "https://example.org/boards/1/"+format+".xml?page="+page, nil))
			if w.Code != 200 {
				t.Fatalf("%s page %s: %d", format, page, w.Code)
			}
			var document struct {
				Entries []struct {
					ID string `xml:"id"`
				} `xml:"entry"`
				Channel struct {
					Items []struct {
						Link string `xml:"link"`
					} `xml:"item"`
				} `xml:"channel"`
			}
			if err := xml.Unmarshal(w.Body.Bytes(), &document); err != nil {
				t.Fatal(err)
			}
			count := len(document.Entries) + len(document.Channel.Items)
			want := 20
			if page == "2" {
				want = 1
			}
			if count != want {
				t.Fatalf("%s page %s: %d", format, page, count)
			}
			if !strings.Contains(w.Body.String(), "https://example.org/articles/") {
				t.Fatal("missing stable article links")
			}
		}
	}
}

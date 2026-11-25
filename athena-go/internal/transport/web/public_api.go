package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/transport"
)

type publicEntry struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}
type publicPage struct {
	Entries []publicEntry `json:"entries"`
	Page    int64         `json:"page"`
	HasNext bool          `json:"has_next"`
}

func publicEntries(items board.Page, number int64, prefix string) publicPage {
	out := publicPage{Entries: make([]publicEntry, 0, len(items.Entries)), Page: number, HasNext: items.HasNext}
	for _, item := range items.Entries {
		out.Entries = append(out.Entries, publicEntry{item.ID, article.PlainText(item.Title), prefix + strconv.FormatInt(item.ID, 10)})
	}
	return out
}
func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(value)
}
func registerPublicAPI(routes *http.ServeMux, guest board.Reader) {
	routes.HandleFunc("GET /api/v1/boards", func(w http.ResponseWriter, r *http.Request) {
		n, ok := pageNumber(w, r)
		if !ok {
			return
		}
		items, err := guest.BoardsPage(r.Context(), n)
		if err != nil {
			writingError(w, r, err)
			return
		}
		if n > 1 && len(items.Entries) == 0 {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, publicEntries(items, n, "/boards/"))
	})
	routes.HandleFunc("GET /api/v1/boards/{id}/articles", func(w http.ResponseWriter, r *http.Request) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		n, ok := pageNumber(w, r)
		if !ok {
			return
		}
		if _, err := guest.Board(r.Context(), id); err != nil {
			writingError(w, r, err)
			return
		}
		items, err := guest.ArticlesPage(r.Context(), id, n)
		if err != nil {
			writingError(w, r, err)
			return
		}
		if n > 1 && len(items.Entries) == 0 {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, publicEntries(items, n, "/articles/"))
	})
	routes.HandleFunc("GET /api/v1/articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		item, err := guest.Article(r.Context(), id)
		if err != nil {
			writingError(w, r, err)
			return
		}
		writeJSON(w, struct {
			publicEntry
			BoardID   int64  `json:"board_id"`
			Author    string `json:"author"`
			Body      string `json:"body"`
			CreatedAt *int64 `json:"created_at"`
		}{publicEntry{id, article.PlainText(item.Title), "/articles/" + strconv.FormatInt(id, 10)}, item.BoardID, article.PlainText(item.Author), article.PlainText(item.Body), item.CreatedAt})
	})
}

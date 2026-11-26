package web

import (
	"net/http"
	"strconv"

	"athena-go/internal/article"
	"athena-go/internal/identity"
	"athena-go/internal/reading"
	"athena-go/internal/transport"
)

func savedLinks(entries []article.Entry, prefix string) []webLink {
	var links []webLink
	for _, entry := range entries {
		links = append(links, webLink{URL: prefix + strconv.FormatInt(entry.ID, 10), Title: article.PlainText(entry.Title)})
	}
	return links
}
func registerReading(routes *http.ServeMux, library reading.Library) {
	routes.HandleFunc("GET /reading", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		favorites, err := library.Saved(r.Context(), p, reading.Favorite)
		if err != nil {
			writingError(w, r, err)
			return
		}
		collections, err := library.Saved(r.Context(), p, reading.Collection)
		if err != nil {
			writingError(w, r, err)
			return
		}
		showPage(w, r, webPage{Title: "個人閱讀", Personal: true, Favorites: savedLinks(favorites, "/boards/"), Collections: savedLinks(collections, "/articles/")})
	}))
	routes.HandleFunc("POST /boards/{id}/favorite", savedAction(library, reading.Favorite, "/boards/"))
	routes.HandleFunc("POST /articles/{id}/collect", savedAction(library, reading.Collection, "/articles/"))
	routes.HandleFunc("POST /articles/{id}/reading", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		switch r.PostForm.Get("action") {
		case "read":
			err = library.SetRead(r.Context(), p, id, true)
		case "unread":
			err = library.SetRead(r.Context(), p, id, false)
		case "progress":
			value, parseErr := strconv.Atoi(r.PostForm.Get("progress"))
			if parseErr != nil {
				err = reading.ErrInvalidProgress
			} else {
				err = library.SetProgress(r.Context(), p, id, value)
			}
		default:
			http.Error(w, "操作不合法", http.StatusBadRequest)
			return
		}
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/articles/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	}))
}
func savedAction(library reading.Library, kind reading.Kind, prefix string) http.HandlerFunc {
	return memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		action := r.PostForm.Get("action")
		if action != "on" && action != "off" {
			http.Error(w, "操作不合法", http.StatusBadRequest)
			return
		}
		if err := library.SetSaved(r.Context(), p, kind, id, action == "on"); err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, prefix+strconv.FormatInt(id, 10), http.StatusSeeOther)
	})
}

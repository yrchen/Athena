package web

import (
	"net/http"
	"strconv"

	"athena-go/internal/archive"
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/identity"
	"athena-go/internal/transport"
)

func archiveURL(boardID, folder int64) string {
	path := "/boards/" + strconv.FormatInt(boardID, 10) + "/archive"
	if folder != 0 {
		path += "/" + strconv.FormatInt(folder, 10)
	}
	return path
}
func registerArchiveRead(routes *http.ServeMux, readerFor func(*http.Request) board.Reader) {
	show := func(w http.ResponseWriter, r *http.Request) {
		boardID, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		reader := readerFor(r)
		entry, err := reader.Board(r.Context(), boardID)
		if err != nil {
			writingError(w, r, err)
			return
		}
		page := webPage{Title: "精華區：" + article.PlainText(entry.Title), Board: boardID, Archive: true}
		folder := int64(0)
		if raw := r.PathValue("folder"); raw != "" {
			folder, err = transport.PositiveID(raw)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			f, err := reader.ArchiveFolder(r.Context(), boardID, folder)
			if err != nil {
				writingError(w, r, err)
				return
			}
			page.Title = article.PlainText(f.Title)
			page.ArchiveFolder = folder
			page.ArchiveParent = f.ParentID
			items, err := reader.ArchiveItems(r.Context(), boardID, folder)
			if err != nil {
				writingError(w, r, err)
				return
			}
			page.Links = savedLinks(items, "/articles/")
		}
		folders, err := reader.ArchiveFolders(r.Context(), boardID, folder)
		if err != nil {
			writingError(w, r, err)
			return
		}
		for _, f := range folders {
			page.ArchiveFolders = append(page.ArchiveFolders, webLink{URL: archiveURL(boardID, f.ID), Title: article.PlainText(f.Title)})
		}
		showPage(w, r, page)
	}
	routes.HandleFunc("GET /boards/{id}/archive", show)
	routes.HandleFunc("GET /boards/{id}/archive/{folder}", show)
}
func registerArchiveWrites(routes *http.ServeMux, manager archive.Manager) {
	routes.HandleFunc("POST /boards/{id}/archive/folder", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		boardID, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		parent, err := strconv.ParseInt(r.PostForm.Get("parent"), 10, 64)
		if err != nil || parent < 0 {
			http.Error(w, "分類編號不合法", http.StatusBadRequest)
			return
		}
		id, err := manager.CreateFolder(r.Context(), p, boardID, parent, r.PostForm.Get("title"))
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, archiveURL(boardID, id), http.StatusSeeOther)
	}))
	routes.HandleFunc("POST /boards/{id}/archive/{folder}/edit", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		boardID, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		folder, err := transport.PositiveID(r.PathValue("folder"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		next := folder
		switch r.PostForm.Get("action") {
		case "rename":
			err = manager.RenameFolder(r.Context(), p, boardID, folder, r.PostForm.Get("title"))
		case "remove":
			err = manager.RemoveFolder(r.Context(), p, boardID, folder)
			next = 0
		case "add", "detach":
			id, parseErr := transport.PositiveID(r.PostForm.Get("article"))
			if parseErr != nil {
				http.Error(w, "文章編號不合法", http.StatusBadRequest)
				return
			}
			err = manager.SetArchivedArticle(r.Context(), p, boardID, folder, id, r.PostForm.Get("action") == "add")
		default:
			http.Error(w, "精華區操作不合法", http.StatusBadRequest)
			return
		}
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, archiveURL(boardID, next), http.StatusSeeOther)
	}))
}

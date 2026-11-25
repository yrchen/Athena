package web

import (
	"athena-go/internal/administration"
	"net/http"
	"strconv"
	"time"

	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/identity"
	"athena-go/internal/transport"
)

func registerManagement(routes *http.ServeMux, backend MemberBackend) {
	routes.HandleFunc("GET /manage", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if !p.Staff && !p.SystemAdmin {
			writingError(w, r, identity.ErrDenied)
			return
		}
		showPage(w, r, webPage{Title: "站務管理", Manage: true})
	}))
	routes.HandleFunc("POST /manage/board", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if !parseWritingForm(w, r) {
			return
		}
		visibility := r.PostForm.Get("visibility")
		if visibility != "public" && visibility != "members" {
			http.Error(w, "看板範圍不合法", http.StatusBadRequest)
			return
		}
		id, err := backend.CreateBoard(r.Context(), p, r.PostForm.Get("title"), visibility == "public")
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/boards/"+strconv.FormatInt(id, 10)+"/manage", http.StatusSeeOther)
	}))
	routes.HandleFunc("POST /manage/staff", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if !parseWritingForm(w, r) {
			return
		}
		on, ok := managementToggle(w, r)
		if !ok {
			return
		}
		if err := backend.SetStaff(r.Context(), p, r.PostForm.Get("name"), on); err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/manage", http.StatusSeeOther)
	}))
	routes.HandleFunc("GET /boards/{id}/manage", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if !p.Staff {
			writingError(w, r, identity.ErrDenied)
			return
		}
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		m, err := backend.MemberReader(p).BoardDetails(r.Context(), id)
		if err != nil {
			writingError(w, r, err)
			return
		}
		showPage(w, r, webPage{Title: article.PlainText(m.Title), BoardManage: true, Metadata: m})
	}))
	routes.HandleFunc("POST /boards/{id}/manage/metadata", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		m := board.Metadata{ID: id, Name: r.PostForm.Get("name"), Title: r.PostForm.Get("title"), Category: r.PostForm.Get("category"), Description: r.PostForm.Get("description"), Status: board.Status(r.PostForm.Get("status"))}
		if err := backend.UpdateMetadata(r.Context(), p, id, m); err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/boards/"+strconv.FormatInt(id, 10)+"/manage", http.StatusSeeOther)
	}))
	routes.HandleFunc("POST /boards/{id}/manage/moderator", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		on, ok := managementToggle(w, r)
		if !ok {
			return
		}
		if on {
			err = backend.AssignModerator(r.Context(), p, id, r.PostForm.Get("name"))
		} else {
			err = backend.RemoveModerator(r.Context(), p, id, r.PostForm.Get("name"))
		}
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/boards/"+strconv.FormatInt(id, 10)+"/manage", http.StatusSeeOther)
	}))
	routes.HandleFunc("POST /articles/{id}/moderate", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		reason := r.PostForm.Get("reason")
		switch r.PostForm.Get("action") {
		case "hide":
			err = backend.Moderate(r.Context(), p, id, true, reason)
		case "restore":
			err = backend.Moderate(r.Context(), p, id, false, reason)
		case "delete":
			err = backend.DeleteArticle(r.Context(), p, id, true, reason)
		case "undelete":
			err = backend.DeleteArticle(r.Context(), p, id, false, reason)
		default:
			http.Error(w, "板務操作不合法", http.StatusBadRequest)
			return
		}
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/articles/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	}))
	routes.HandleFunc("GET /articles/{id}/audit", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		entry, err := backend.MemberReader(p).Article(r.Context(), id)
		if err != nil {
			writingError(w, r, err)
			return
		}
		can, err := backend.CanModerate(r.Context(), p, entry.BoardID)
		if err != nil {
			writingError(w, r, err)
			return
		}
		if !p.Staff && !can {
			writingError(w, r, identity.ErrDenied)
			return
		}
		events, err := backend.ModerationLog(r.Context(), p, id)
		if err != nil {
			writingError(w, r, err)
			return
		}
		showPage(w, r, webPage{Title: "板務稽核", Audit: true, ArticleID: id, Events: auditEvents(events)})
	}))
}

func managementToggle(w http.ResponseWriter, r *http.Request) (bool, bool) {
	switch r.PostForm.Get("action") {
	case "on":
		return true, true
	case "off":
		return false, true
	default:
		http.Error(w, "管理操作不合法", http.StatusBadRequest)
		return false, false
	}
}

type auditEvent struct{ Actor, Action, Reason, At string }

func auditEvents(events []administration.ModerationEvent) []auditEvent {
	var result []auditEvent
	labels := map[string]string{"hide": "隱藏", "restore": "恢復顯示", "delete": "邏輯刪除", "undelete": "復原刪除"}
	for _, event := range events {
		result = append(result, auditEvent{Actor: article.PlainText(event.Actor), Action: labels[event.Action], Reason: article.PlainText(event.Reason), At: time.Unix(event.At, 0).UTC().Format("2006-01-02 15:04 UTC")})
	}
	return result
}

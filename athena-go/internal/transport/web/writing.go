package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"athena-go/internal/archive"
	"athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/communication"
	"athena-go/internal/identity"
	"athena-go/internal/reading"
	"athena-go/internal/transport"
)

func memberOnly(next func(http.ResponseWriter, *http.Request, identity.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state, ok := r.Context().Value(memberContextKey{}).(memberContext)
		if !ok || state.principal.ID == 0 {
			http.Error(w, "請先登入會員", http.StatusUnauthorized)
			return
		}
		next(w, r, state.principal)
	}
}
func parseWritingForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 3*article.MaxBodyBytes+4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "表單資料不合法", http.StatusBadRequest)
		return false
	}
	return true
}
func writingError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, communication.ErrQueueFull):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, archive.ErrNotEmpty), errors.Is(err, article.ErrInvalidText), errors.Is(err, reading.ErrInvalidProgress):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, identity.ErrDenied), errors.Is(err, identity.ErrSessionExpired):
		http.Error(w, "權限不足或登入已失效", http.StatusForbidden)
	case errors.Is(err, identity.ErrUnavailable), errors.Is(err, board.ErrNotFound):
		http.NotFound(w, r)
	default:
		http.Error(w, "暫時無法完成操作", http.StatusInternalServerError)
	}
}
func registerWriting(routes *http.ServeMux, backend MemberBackend) {
	routes.HandleFunc("POST /boards/{id}/post", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		created, err := backend.Post(r.Context(), p, id, 0, r.PostForm.Get("title"), r.PostForm.Get("body"))
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/articles/"+strconv.FormatInt(created, 10), http.StatusSeeOther)
	}))
	routes.HandleFunc("POST /articles/{id}/reply", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		created, err := backend.Post(r.Context(), p, 0, id, "", r.PostForm.Get("body"))
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/articles/"+strconv.FormatInt(created, 10), http.StatusSeeOther)
	}))
	routes.HandleFunc("POST /articles/{id}/react", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !parseWritingForm(w, r) {
			return
		}
		_, err = backend.React(r.Context(), p, id, article.Evaluation(r.PostForm.Get("kind")), r.PostForm.Get("body"))
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/articles/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	}))
	routes.HandleFunc("GET /mail", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		entries, err := backend.Inbox(r.Context(), p)
		if err != nil {
			writingError(w, r, err)
			return
		}
		page := webPage{Title: "站內信", Inbox: true, MailSent: r.URL.Query().Get("sent") == "1"}
		for _, entry := range entries {
			page.Links = append(page.Links, webLink{URL: "/mail/" + strconv.FormatInt(entry.ID, 10), Title: article.PlainText(entry.Title)})
		}
		showPage(w, r, page)
	}))
	routes.HandleFunc("GET /mail/{id}", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		id, err := transport.PositiveID(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		message, err := backend.ReadMail(r.Context(), p, id)
		if err != nil {
			writingError(w, r, err)
			return
		}
		showPage(w, r, webPage{Title: article.PlainText(message.Title), MailView: true, MailBody: article.PlainText(message.Body), MailByline: article.PlainText(message.Author) + " · " + time.Unix(message.SentAt, 0).UTC().Format("2006-01-02 15:04 UTC")})
	}))
	routes.HandleFunc("POST /mail/send", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if !parseWritingForm(w, r) {
			return
		}
		_, err := backend.SendMail(r.Context(), p, r.PostForm.Get("recipient"), r.PostForm.Get("subject"), r.PostForm.Get("body"))
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/mail?sent=1", http.StatusSeeOther)
	}))
}

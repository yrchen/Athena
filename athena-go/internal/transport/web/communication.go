package web

import (
	"net/http"

	"athena-go/internal/communication"
	"athena-go/internal/identity"
)

func registerCommunication(routes *http.ServeMux, service communication.Messenger) {
	routes.HandleFunc("GET /communication", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		showPage(w, r, webPage{Title: "即時通訊", Communication: true})
	}))
	routes.HandleFunc("POST /communication", memberOnly(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if !parseWritingForm(w, r) {
			return
		}
		var err error
		recipient, text := r.PostForm.Get("recipient"), r.PostForm.Get("text")
		switch r.PostForm.Get("action") {
		case "waterball":
			err = service.Waterball(r.Context(), p, recipient, text)
		case "talk":
			err = service.Talk(r.Context(), p, recipient, text)
		case "join":
			err = service.JoinRoom(r.Context(), p, true)
		case "leave":
			err = service.JoinRoom(r.Context(), p, false)
		case "chat":
			err = service.Chat(r.Context(), p, text)
		case "mute":
			err = service.Mute(r.Context(), p, recipient, true)
		case "unmute":
			err = service.Mute(r.Context(), p, recipient, false)
		case "receive":
			var messages []communication.Message
			messages, err = service.Receive(r.Context(), p)
			if err == nil {
				showPage(w, r, webPage{Title: "即時通訊", Communication: true, Messages: messages})
				return
			}
		default:
			http.Error(w, "操作不合法", http.StatusBadRequest)
			return
		}
		if err != nil {
			writingError(w, r, err)
			return
		}
		http.Redirect(w, r, "/communication", http.StatusSeeOther)
	}))
}

package http

import (
	"net/http"
	"strings"

	intjwt "chatService/internal/infrastructure/jwt"
	"chatService/internal/log"
)

// context key type - used to store user id in request context by Auth middleware
type contextKey string

const ctxKeyUserID contextKey = "user_id"

// RegisterRoutes registers all HTTP routes into the provided ServeMux.
// It applies authentication middleware for routes that require it.
func RegisterRoutes(mux *http.ServeMux, uh *UserHandler, rh *RoomHandler, mh *MessageHandler, jwtSvc *intjwt.JWTService, logger *log.LoggerZap) {
	// public routes
	mux.HandleFunc("/v1/auth/register", uh.Register)
	mux.HandleFunc("/v1/auth/login", uh.Login)

	// room routes
	// list rooms (GET) and create room (POST) share same path /api/rooms
	mux.Handle("/v1/rooms", AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rh.List(w, r)
		case http.MethodPost:
			rh.Create(w, r)
		default:
			http.NotFound(w, r)
		}
	}), jwtSvc, logger))

	// join and leave and messages history use patterns under /api/rooms/
	// We register the prefix and route inside handlers by parsing path.
	// wrap with auth middleware because these require authentication
	mux.Handle("/v1/rooms/", AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// path examples:
		// POST /v1/rooms/{id}/join
		// POST /v1/rooms/{id}/leave
		// GET  /v1/rooms/{id}/messages
		p := r.URL.Path
		if strings.HasSuffix(p, "/join") && r.Method == http.MethodPost {
			rh.Join(w, r)
			return
		}
		if strings.HasSuffix(p, "/messages") && r.Method == http.MethodGet {
			mh.History(w, r)
			return
		}
		if strings.HasSuffix(p, "/leave") && r.Method == http.MethodDelete {
			rh.Leave(w, r)
			return
		}
		if strings.HasSuffix(p, "/message") && r.Method == http.MethodPost {
			mh.SendMessage(w, r)
			return
		}
		if strings.HasSuffix(p, "/listUser") && r.Method == http.MethodGet {
			rh.ListUser(w, r)
			return
		}
		http.NotFound(w, r)
	}), jwtSvc, logger))

	// health
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
}

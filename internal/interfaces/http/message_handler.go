package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"chatService/internal/app/message"
	"chatService/internal/log"

	"go.uber.org/zap"
)

type MessageHandler struct {
	msgSvc *message.Service
	logger *log.LoggerZap
}

func NewMessageHandler(m *message.Service, logger *log.LoggerZap) *MessageHandler {
	return &MessageHandler{msgSvc: m, logger: logger}
}

// History endpoint: GET /api/rooms/{id}/messages?limit=50&cursor=123
func (h *MessageHandler) History(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseRoomIDFromPath(r.URL.Path)
	if !ok {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	q := r.URL.Query()
	limit := 50
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	var cursorID int64
	if v := q.Get("cursor"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			cursorID = id
		}
	}

	rows, err := h.msgSvc.History(r.Context(), roomID, limit, cursorID)
	if err != nil {
		h.log().Error("history fetch failed", zap.Error(err), zap.Int64("room_id", roomID))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rows)
}

func (h *MessageHandler) SendMessage(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseRoomIDFromPath(r.URL.Path)
	if !ok {
		h.log().Warn("invalid roomID in send request", zap.String("path: ", r.URL.Path))
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	userID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		h.log().Warn("unauthorized send request", zap.Int64("RoomID", roomID))
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.log().Warn("invalid send request body", zap.Error(err))
		http.Error(w, "invalid Request body", http.StatusBadRequest)
		return
	}

	msg, err := h.msgSvc.SendMessage(r.Context(), roomID, userID, req.Content)
	if err != nil {
		switch err {
		case message.ErrEmptyMessage:
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		case message.ErrMessageTooLong:
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		case message.ErrRateLimited:
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		case message.ErrRoomNotFound:
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		default:
			h.log().Error("send message failed", zap.Int64("roomID", roomID), zap.Int64("userID", userID), zap.Error(err))
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}
	h.log().Info("message created")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(msg)

}

func (h *MessageHandler) log() *zap.Logger {
	if h.logger == nil {
		return zap.NewNop()
	}
	return h.logger.Logger
}

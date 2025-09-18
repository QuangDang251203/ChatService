package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"chatService/internal/app/room"
	"chatService/internal/log"

	"go.uber.org/zap"
)

type RoomHandler struct {
	roomSvc *room.Service
	logger  *log.LoggerZap
}

func NewRoomHandler(r *room.Service, logger *log.LoggerZap) *RoomHandler {
	return &RoomHandler{roomSvc: r, logger: logger}
}

// CreateRoomRequest body
type CreateRoomRequest struct {
	Name string `json:"name"`
}

// Create handles POST /api/rooms
func (h *RoomHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, _ := GetUserIDFromContext(r.Context())

	var req CreateRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.log().Warn("invalid request body for create room",
			zap.String("path", r.URL.Path),
			zap.Error(err))
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		h.log().Warn("missing room name in create request")
		http.Error(w, "name required", http.StatusBadRequest)
		return
	}

	roomObj, err := h.roomSvc.Create(r.Context(), req.Name, userID)
	if err != nil {
		h.log().Error("create room failed", zap.Error(err))
		http.Error(w, "failed to create room", http.StatusInternalServerError)
		return
	}

	h.log().Info("room created successfully")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(roomObj)
}

// List handles GET /api/rooms?limit=&offset=
func (h *RoomHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	offset := 0
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}

	rooms, err := h.roomSvc.List(r.Context(), limit, offset)
	if err != nil {
		h.log().Error("list rooms failed", zap.Error(err))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	h.log().Info("rooms listed successfully")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rooms)
}

func (h *RoomHandler) ListUser(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseRoomIDFromPath(r.URL.Path)
	if !ok {
		h.log().Warn("invalid room id in path",
			zap.String("path", r.URL.Path))
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	userID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		h.log().Warn("unauthorized list users request")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	users, err := h.roomSvc.ListUser(r.Context(), roomID, userID)
	if err != nil {
		switch err {
		case room.ErrRoomNotFound:
			h.log().Warn("room not found when listing users")
			http.Error(w, "Room not found", http.StatusBadRequest)
		case room.ErrNotMember:
			h.log().Warn("non-member tried to list users")
			http.Error(w, "You are not member of this room", http.StatusForbidden)
		default:
			h.log().Error("failed to list users", zap.Error(err))
			http.Error(w, "Internal error", http.StatusInternalServerError)
		}
		return
	}

	h.log().Info("users listed successfully")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(users); err != nil {
		h.log().Error("encode response failed", zap.Error(err))
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
	}
}

func (h *RoomHandler) Leave(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseRoomIDFromPath(r.URL.Path)
	if !ok {
		h.log().Warn("invalid room id in leave request",
			zap.String("path", r.URL.Path))
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	userID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		h.log().Warn("unauthorized leave request")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	if err := h.roomSvc.Leave(r.Context(), roomID, userID); err != nil {
		switch err {
		case room.ErrRoomNotFound:
			h.log().Warn("leave failed: room not found")
			http.Error(w, "Room not found", http.StatusNotFound)
		case room.ErrNotMember:
			h.log().Warn("leave failed: user not a member")
			http.Error(w, "Room not member", http.StatusBadRequest)
		default:
			h.log().Error("leave room failed", zap.Error(err))
			http.Error(w, "internal Error", http.StatusInternalServerError)
		}
		return
	}

	h.log().Info("user left room successfully",
		zap.Int64("roomID", roomID),
		zap.Int64("userID", userID))

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"left room successfully"}`))
}

// Join handles POST /api/rooms/{id}/join
func (h *RoomHandler) Join(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseRoomIDFromPath(r.URL.Path)
	if !ok {
		h.log().Warn("invalid room id in join request",
			zap.String("path", r.URL.Path))
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	userID, ok := GetUserIDFromContext(r.Context())
	if !ok {
		h.log().Warn("unauthorized join request",
			zap.Int64("roomID", roomID))
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	if err := h.roomSvc.Join(r.Context(), roomID, userID); err != nil {
		switch err {
		case room.ErrRoomNotFound:
			h.log().Warn("join failed: room not found")
			http.Error(w, "room not found", http.StatusNotFound)
		case room.ErrAlreadyMember:
			h.log().Warn("join failed: already a member")
			http.Error(w, "already a member", http.StatusBadRequest)
		default:
			h.log().Error("join room failed", zap.Error(err))
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
		return
	}

	h.log().Info("user joined room successfully",
		zap.Int64("roomID", roomID),
		zap.Int64("userID", userID))

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (h *RoomHandler) log() *zap.Logger {
	if h.logger == nil {
		return zap.NewNop()
	}
	return h.logger.Logger
}

// helper to extract room id from path like "/api/rooms/{id}/join" or "/api/rooms/{id}/messages"
func parseRoomIDFromPath(p string) (int64, bool) {
	p = strings.TrimSuffix(p, "/")
	parts := strings.Split(p, "/")
	if len(parts) < 4 {
		return 0, false
	}
	idStr := parts[3]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

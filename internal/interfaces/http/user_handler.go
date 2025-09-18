package http

import (
	"encoding/json"
	"net/http"

	"chatService/internal/app/user"
	"chatService/internal/infrastructure/jwt"
	"chatService/internal/log"

	"go.uber.org/zap"
)

type UserHandler struct {
	userSvc *user.Service
	jwtSvc  *jwt.JWTService
	logger  *log.LoggerZap
}

func NewUserHandler(u *user.Service, j *jwt.JWTService, logger *log.LoggerZap) *UserHandler {
	return &UserHandler{userSvc: u, jwtSvc: j, logger: logger}
}

type RegisterReq struct {
	Username    string  `json:"username"`
	Password    string  `json:"password"`
	DisplayName *string `json:"display_name,omitempty"`
}

func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	u, err := h.userSvc.Register(r.Context(), req.Username, req.Password, req.DisplayName)
	if err != nil {
		if err == user.ErrUserExists {
			http.Error(w, "username exists", http.StatusConflict)
			return
		}
		h.logger.Error("register failed", zap.Error(err))
		http.Error(w, "internal", http.StatusInternalServerError)
		return
	}
	// return user id
	json.NewEncoder(w).Encode(map[string]interface{}{"id": u.ID, "username": u.Username, "created_at": u.CreatedAt})
}

type LoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	u, err := h.userSvc.Authenticate(r.Context(), req.Username, req.Password)
	if err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	token, err := h.jwtSvc.Generate(u.ID)
	if err != nil {
		http.Error(w, "internal", http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"token": token})
}

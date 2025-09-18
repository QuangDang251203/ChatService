package http

import (
	"context"
	"net/http"
	"strings"

	intjwt "chatService/internal/infrastructure/jwt"
	"chatService/internal/log"

	"go.uber.org/zap"
)

func AuthMiddleware(next http.Handler, jwtSvc *intjwt.JWTService, logger *log.LoggerZap) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// extract Authorization header
		auth := r.Header.Get("Authorization")
		if auth == "" {
			http.Error(w, "authorization required", http.StatusUnauthorized)
			return
		}
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
			http.Error(w, "invalid authorization header", http.StatusUnauthorized)
			return
		}
		token := parts[1]
		uid, err := jwtSvc.Validate(token)
		if err != nil {
			if logger != nil {
				logger.Error("jwt validate failed", zap.Error(err))
			}
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}
		// inject user id into context
		ctx := context.WithValue(r.Context(), ctxKeyUserID, uid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetUserIDFromContext extracts the authenticated user id from the request context.
// Returns (0, false) if not present or of unexpected type.
func GetUserIDFromContext(ctx context.Context) (int64, bool) {
	v := ctx.Value(ctxKeyUserID)
	if v == nil {
		return 0, false
	}
	uid, ok := v.(int64)
	return uid, ok
}

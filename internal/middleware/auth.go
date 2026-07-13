package middleware

import (
	"context"
	"net/http"
	"strings"

	"go-auth/internal/domain/auth"
	"go-auth/internal/repository"
)

type contextKey string

const (
	UserIDKey contextKey = "uid"
	SIDKey    contextKey = "sid"
)

func Auth(jwt *auth.JWTManager, sessionRepo repository.SessionRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if header == "" {
				http.Error(w, "missing authorization header", http.StatusUnauthorized)
				return
			}

			tokenStr := strings.TrimPrefix(header, "Bearer ")
			if tokenStr == header {
				http.Error(w, "invalid authorization format", http.StatusUnauthorized)
				return
			}

			claims, err := jwt.Verify(tokenStr)
			if err != nil {
				http.Error(w, err.Error(), http.StatusUnauthorized)
				return
			}

			sess, err := sessionRepo.Find(r.Context(), claims.SID, claims.UID)
			if err != nil {
				http.Error(w, "session not found", http.StatusUnauthorized)
				return
			}

			if sess.RevokedAt != nil {
				http.Error(w, "session revoked", http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, claims.UID)
			ctx = context.WithValue(ctx, SIDKey, claims.SID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetUserID(ctx context.Context) string {
	if v, ok := ctx.Value(UserIDKey).(string); ok {
		return v
	}
	return ""
}

func GetSID(ctx context.Context) string {
	if v, ok := ctx.Value(SIDKey).(string); ok {
		return v
	}
	return ""
}

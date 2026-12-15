package middleware

import (
	"net/http"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	jwt "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
)

func Auth(verifier *jwt.Verifier, next http.Handler) http.Handler {
	return withIdentity(verifier, next, true)
}

func OptionalAuth(verifier *jwt.Verifier, next http.Handler) http.Handler {
	handler := withIdentity(verifier, next, false)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Add("Vary", "Cookie")
		handler.ServeHTTP(w, r)
	})
}

func withIdentity(verifier *jwt.Verifier, next http.Handler, required bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("access_token")
		if err == nil {
			if claims, err := verifier.Verify(cookie.Value); err == nil {
				ctx := authctx.WithUserID(r.Context(), claims.UserID)
				ctx = authctx.WithRole(ctx, claims.Role)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}
		if required {
			httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

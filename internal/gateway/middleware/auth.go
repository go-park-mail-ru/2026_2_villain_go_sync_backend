package middleware

import (
	"net/http"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	jwt "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
)

func Auth(verifier *jwt.Verifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("access_token")
		if err != nil {
			httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		claims, err := verifier.Verify(cookie.Value)
		if err != nil {
			httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		ctx := authctx.WithUserID(r.Context(), claims.UserID)
		ctx = authctx.WithRole(ctx, claims.Role)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

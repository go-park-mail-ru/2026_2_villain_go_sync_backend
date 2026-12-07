package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/requestid"
)

func RequestID(next http.Handler) http.Handler {
	return RequestIDWithTrustedSource(next, nil)
}

func RequestIDWithTrustedSource(next http.Handler, trusted func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id string
		if trusted != nil {
			id = trusted(r)
		}
		if id == "" {
			var b [16]byte
			if _, err := rand.Read(b[:]); err != nil {
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			id = hex.EncodeToString(b[:])
		}

		ctx := requestid.WithID(r.Context(), id)

		w.Header().Set(requestid.Header, id)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

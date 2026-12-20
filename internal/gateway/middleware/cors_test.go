package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORS_RegularRequest(t *testing.T) {
	called := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	handler := CORS(next)

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	req.Header.Set("Origin", "http://localhost:8000")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if !called {
		t.Fatal("next handler was not called")
	}

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8000" {
		t.Errorf("unexpected Access-Control-Allow-Origin: %q", got)
	}
	if rec.Header().Get("Access-Control-Allow-Credentials") != "true" || rec.Header().Get("Vary") != "Origin" {
		t.Errorf("unexpected CORS headers: %v", rec.Header())
	}

	if got := rec.Header().Get("Access-Control-Allow-Methods"); got == "" {
		t.Error("Access-Control-Allow-Methods is empty")
	}

	if got := rec.Header().Get("Access-Control-Allow-Headers"); got == "" {
		t.Error("Access-Control-Allow-Headers is empty")
	}
}

func TestCORS_Preflight(t *testing.T) {
	called := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	handler := CORS(next)

	req := httptest.NewRequest(http.MethodOptions, "/api/test", nil)
	req.Header.Set("Origin", "http://localhost:8000")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "X-CSRF-Token")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if called {
		t.Fatal("next handler must not be called for OPTIONS request")
	}

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, rec.Code)
	}

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8000" {
		t.Errorf("unexpected Access-Control-Allow-Origin: %q", got)
	}
}

func TestCORSWithoutLocalOrigin(t *testing.T) {
	handler := CORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, origin := range []string{"", "https://hirenoon.ru", "https://other.example", "null"} {
		for _, method := range []string{http.MethodGet, http.MethodOptions} {
			t.Run(method+" "+origin, func(t *testing.T) {
				req := httptest.NewRequest(method, "https://hirenoon.ru/api/health", nil)
				if origin != "" {
					req.Header.Set("Origin", origin)
				}
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				want := http.StatusOK
				if method == http.MethodOptions {
					want = http.StatusNoContent
				}
				if rec.Code != want || rec.Header().Get("Vary") != "Origin" {
					t.Fatalf("unexpected response: %d %v", rec.Code, rec.Header())
				}
				for _, name := range []string{"Origin", "Credentials", "Methods", "Headers"} {
					if rec.Header().Get("Access-Control-Allow-"+name) != "" {
						t.Errorf("unexpected Access-Control-Allow-%s", name)
					}
				}
			})
		}
	}
}

package delivery_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/onlineconf/usecase"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/requestid"
	auth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	productmodels "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
)

const admin = "/api/onlineconf/admin"
const snapshotPath = "/internal/onlineconf/snapshot"
const testSecret = "test-only-snapshot-secret"
const csrfToken = "csrf-for-test"

func newTestTokens(t *testing.T) (*rsa.PrivateKey, *security.Verifier, *auth.TokenManager) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := security.NewVerifier(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokenManager(key, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return key, verifier, tokens
}

func tokenFor(t *testing.T, tokens *auth.TokenManager, id int64, role productmodels.Role, typ auth.TokenType) string {
	t.Helper()
	token, err := tokens.Generate(id, role, typ)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func request(t *testing.T, handler http.Handler, method, path, body, token, csrfHeader, bearer string, want int) json.RawMessage {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		req.AddCookie(&http.Cookie{Name: "csrf_token", Value: csrfToken})
	}
	if csrfHeader != "" {
		req.Header.Set("X-CSRF-Token", csrfHeader)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s = %d, want %d; %s", method, path, rec.Code, want, rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s missing response headers", method, path)
	}
	if want == http.StatusNoContent {
		if rec.Body.Len() != 0 {
			t.Fatalf("%s %s: 204 returned a body", method, path)
		}
		return nil
	}
	var envelope struct {
		Data  json.RawMessage `json:"data"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if want >= 400 {
		if envelope.Error == "" || envelope.Data != nil {
			t.Fatalf("expected error envelope, got %s", rec.Body.String())
		}
		return json.RawMessage(envelope.Error)
	}
	if envelope.Data == nil || envelope.Error != "" {
		t.Fatalf("expected success envelope, got %s", rec.Body.String())
	}
	return envelope.Data
}

func TestJWTAndCSRF(t *testing.T) {
	key, verifier, tokens := newTestTokens(t)
	h := newHTTPHandler(usecase.Usecases{}, verifier, testSecret, func(context.Context) error { return nil })
	access := tokenFor(t, tokens, 1, productmodels.RoleSeeker, auth.TokenTypeAccess)
	refresh := tokenFor(t, tokens, 1, productmodels.RoleSeeker, auth.TokenTypeRefresh)
	expiredManager, err := auth.NewTokenManager(key, time.Nanosecond, 0)
	if err != nil {
		t.Fatal(err)
	}
	expired := tokenFor(t, expiredManager, 1, productmodels.RoleSeeker, auth.TokenTypeAccess)
	for _, token := range []string{"", "invalid.jwt", refresh, expired} {
		request(t, h, "GET", admin+"/me", "", token, "", "", 401)
	}
	request(t, h, "GET", admin+"/me", "", "", "", access, 401)
	request(t, h, "POST", admin+"/scopes", `{"name":"scope"}`, "", "", "", 401)
	request(t, h, "POST", admin+"/scopes", `{"name":"scope"}`, access, "", "", 403)
	request(t, h, "POST", admin+"/scopes", `{"name":"scope"}`, access, "wrong", "", 403)
	request(t, h, "GET", snapshotPath, "", access, "", "", 401)
	request(t, h, "GET", snapshotPath, "", "", "", access, 401)
	request(t, h, "GET", snapshotPath, "", "", "", "incorrect", 401)
}

func TestRequestValidationAndHealth(t *testing.T) {
	_, verifier, tokens := newTestTokens(t)
	ok := false
	h := newHTTPHandler(usecase.Usecases{}, verifier, testSecret, func(context.Context) error {
		if !ok {
			return errors.New("private connection details")
		}
		return nil
	})
	access := tokenFor(t, tokens, 1, productmodels.RoleEmployer, auth.TokenTypeAccess)
	err := request(t, h, "GET", "/health", "", "", "", "", 503)
	if strings.Contains(string(err), "private") {
		t.Fatal("dependency error leaked")
	}
	ok = true
	request(t, h, "GET", "/health", "", "", "", "", 200)
	for _, body := range []string{`null`, `{"name":"scope","id":5}`, `{"name":"scope","actor_user_id":4}`, `{} {}`, `{"name":`} {
		request(t, h, "POST", admin+"/scopes", body, access, csrfToken, "", 400)
	}
	request(t, h, "GET", admin+"/scopes/0", "", access, "", "", 400)
	request(t, h, "GET", admin+"/keys?cursor=bad", "", access, "", "", 400)
	request(t, h, "GET", admin+"/keys?limit=101", "", access, "", "", 400)
	request(t, h, "GET", admin+"/keys?type=wrong", "", access, "", "", 400)
	request(t, h, "GET", admin+"/history?resource_type=wrong", "", access, "", "", 400)
	request(t, h, "PUT", admin+"/scopes/1", `{"name":"scope"}`, access, csrfToken, "", 422)
	request(t, h, "POST", admin+"/configs", `{"scope_id":1,"name":"x","owner_user_id":1}`, access, csrfToken, "", 422)
	request(t, h, "PUT", admin+"/flags/1/rollout", `{"rollout_percentage":101}`, access, csrfToken, "", 422)
}

func TestReplacementValidationContract(t *testing.T) {
	_, verifier, tokens := newTestTokens(t)
	h := newHTTPHandler(usecase.Usecases{}, verifier, testSecret, func(context.Context) error { return nil })
	access := tokenFor(t, tokens, 1, productmodels.RoleEmployer, auth.TokenTypeAccess)
	for _, tc := range []struct {
		path string
		body string
		code int
	}{
		{"/configs/1", `{"scope_id":1,"name":"x","owner_user_id":1,"description":null}`, 422},
		{"/flags/1", `{"scope_id":1,"name":"x","owner_user_id":1,"description":null,"enabled":false}`, 422},
		{"/flags/1/rollout", `{"rollout_percentage":0,"actor_user_id":1}`, 400},
		{"/flags/1/enabled", `{"enabled":null}`, 422},
	} {
		request(t, h, "PUT", admin+tc.path, tc.body, access, csrfToken, "", tc.code)
	}
}

func TestMalformedAndRepeatedQueryFilters(t *testing.T) {
	_, verifier, tokens := newTestTokens(t)
	h := newHTTPHandler(usecase.Usecases{}, verifier, testSecret, func(context.Context) error { return nil })
	access := tokenFor(t, tokens, 1, productmodels.RoleEmployer, auth.TokenTypeAccess)
	for _, path := range []string{
		"/keys?limit=1&limit=2", "/keys?search=a&search=b", "/keys?search=%zz",
		"/history?resource_id=1&resource_id=2", "/flags/1/evaluate?user_id=1&user_id=2",
	} {
		request(t, h, "GET", admin+path, "", access, "", "", 400)
	}
}

func TestRequestIDAcceptsOnlyAuthenticatedForwarding(t *testing.T) {
	_, verifier, _ := newTestTokens(t)
	handler := newHTTPHandler(usecase.Usecases{}, verifier, testSecret, func(context.Context) error { return nil })
	const id = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name, secret string
		multiple     bool
		trusted      bool
	}{
		{name: "unsigned"},
		{name: "wrong proof", secret: "wrong"},
		{name: "multiple headers", secret: testSecret, multiple: true},
		{name: "trusted", secret: testSecret, trusted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			if tc.secret == "" {
				req.Header.Set(requestid.Header, id)
			} else {
				in := req.WithContext(requestid.WithID(req.Context(), id))
				requestid.Forward(req, in, tc.secret)
			}
			if tc.multiple {
				req.Header.Add(requestid.Header, id)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			got := rec.Header().Get(requestid.Header)
			if rec.Code != http.StatusOK || len(got) != 32 || (got == id) != tc.trusted {
				t.Fatalf("status = %d, request ID = %q", rec.Code, got)
			}
		})
	}
}

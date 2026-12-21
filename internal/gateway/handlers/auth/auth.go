package auth

import (
	"errors"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/jsoncodec"
	"net/http"
	"time"

	authv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
	authctx "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	csrf "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AuthHandler struct {
	auth authv1.AuthServiceClient
}

func NewAuthHandler(auth authv1.AuthServiceClient) *AuthHandler {
	return &AuthHandler{
		auth: auth,
	}
}

type RegisterRequest struct {
	Email    string      `json:"email"`
	Password string      `json:"password"`
	Role     models.Role `json:"role"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var request RegisterRequest

	if err := jsoncodec.Decode(r.Body, &request); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		return
	}

	resp, err := h.auth.Register(r.Context(), &authv1.RegisterRequest{
		Email:    request.Email,
		Password: request.Password,
		Role:     string(request.Role),
	})
	if err != nil {
		if httputil.WriteGRPCTransportError(w, err) {
			return
		}
		switch status.Code(err) {
		case codes.AlreadyExists:
			httputil.WriteError(w, http.StatusConflict, "email already taken")
		case codes.InvalidArgument:
			if status.Convert(err).Message() == "invalid role" {
				httputil.WriteError(w, http.StatusBadRequest, "invalid role")
			} else {
				httputil.WriteError(w, http.StatusUnprocessableEntity, "invalid request")
			}
		default:
			httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	tokens := resp.GetTokens()

	if err := h.setSessionCookies(w, tokens.GetAccessToken(), tokens.GetRefreshToken()); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httputil.WriteOK(w, http.StatusCreated, nil)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var request LoginRequest

	if err := jsoncodec.Decode(r.Body, &request); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		return
	}

	resp, err := h.auth.Login(r.Context(), &authv1.LoginRequest{
		Email:    request.Email,
		Password: request.Password,
	})
	if err != nil {
		if httputil.WriteGRPCTransportError(w, err) {
			return
		}
		switch status.Code(err) {
		case codes.Unauthenticated:
			httputil.WriteError(w, http.StatusUnauthorized, "invalid credentials")
		case codes.InvalidArgument:
			httputil.WriteError(w, http.StatusUnprocessableEntity, "invalid request")
		default:
			httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	tokens := resp.GetTokens()

	if err := h.setSessionCookies(w, tokens.GetAccessToken(), tokens.GetRefreshToken()); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httputil.WriteOK(w, http.StatusOK, nil)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, _ *http.Request) {
	for _, cookie := range []http.Cookie{
		{Name: "access_token", Path: "/", HttpOnly: true},
		{Name: "refresh_token", Path: "/api/refresh", HttpOnly: true},
		{Name: "csrf_token", Path: "/", HttpOnly: false},
	} {
		cookie.SameSite = http.SameSiteLaxMode
		cookie.MaxAge = -1
		cookie.Expires = time.Unix(1, 0)
		http.SetCookie(w, &cookie)
	}

	httputil.WriteOK(w, http.StatusOK, nil)
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("refresh_token")
	if err != nil {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	resp, err := h.auth.Refresh(r.Context(), &authv1.RefreshRequest{
		RefreshToken: cookie.Value,
	})
	if err != nil {
		if httputil.WriteGRPCTransportError(w, err) {
			return
		}
		switch status.Code(err) {
		case codes.Unauthenticated:
			httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		case codes.InvalidArgument:
			httputil.WriteError(w, http.StatusBadRequest, "invalid request")
		default:
			httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	tokens := resp.GetTokens()

	if err := h.setSessionCookies(w, tokens.GetAccessToken(), tokens.GetRefreshToken()); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httputil.WriteOK(w, http.StatusOK, nil)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := authctx.UserIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	role, ok := authctx.RoleFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	data := map[string]any{
		"id":   userID,
		"role": role,
	}

	httputil.WriteOK(w, http.StatusOK, data)
}

func (h *AuthHandler) setSessionCookies(
	w http.ResponseWriter,
	accessToken string,
	refreshToken string,
) error {
	if accessToken == "" || refreshToken == "" {
		return errors.New("missing session tokens")
	}
	csrfToken, err := csrf.GenerateCSRFToken()
	if err != nil {
		return err
	}

	setAuthCookies(w, accessToken, refreshToken)
	setCSRFCookie(w, csrfToken)
	return nil
}

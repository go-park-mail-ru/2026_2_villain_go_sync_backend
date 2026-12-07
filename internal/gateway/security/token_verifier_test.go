package security_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	gateway "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/security"
	auth "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/auth/security"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/golang-jwt/jwt/v5"
)

func TestAuthTokenVerification(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := auth.NewTokenManager(key, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []*rsa.PublicKey{nil, {}} {
		if _, err := gateway.NewVerifier(invalid); err == nil {
			t.Fatal("invalid public key was accepted")
		}
	}
	verifier, err := gateway.NewVerifier(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}

	for _, typ := range []auth.TokenType{auth.TokenTypeAccess, auth.TokenTypeRefresh} {
		token, err := manager.Generate(42, models.RoleSeeker, typ)
		if err != nil {
			t.Fatal(err)
		}
		claims, err := verifier.Verify(token)
		if typ == auth.TokenTypeAccess {
			if err != nil || claims.UserID != 42 || claims.Role != models.RoleSeeker {
				t.Fatalf("gateway rejected valid auth token: %v, %v", claims, err)
			}
		} else if err == nil {
			t.Fatal("gateway accepted a refresh token")
		}
	}

	for _, tt := range []struct {
		name    string
		userID  int64
		role    models.Role
		exp     *jwt.NumericDate
		alg     jwt.SigningMethod
		signKey any
	}{
		{"expired", 42, models.RoleSeeker, jwt.NewNumericDate(time.Now().Add(-time.Hour)), jwt.SigningMethodRS256, key},
		{"missing expiration", 42, models.RoleSeeker, nil, jwt.SigningMethodRS256, key},
		{"invalid user ID", 0, models.RoleSeeker, jwt.NewNumericDate(time.Now().Add(time.Hour)), jwt.SigningMethodRS256, key},
		{"invalid role", 42, "admin", jwt.NewNumericDate(time.Now().Add(time.Hour)), jwt.SigningMethodRS256, key},
		{"wrong signature", 42, models.RoleSeeker, jwt.NewNumericDate(time.Now().Add(time.Hour)), jwt.SigningMethodRS256, other},
		{"wrong algorithm", 42, models.RoleSeeker, jwt.NewNumericDate(time.Now().Add(time.Hour)), jwt.SigningMethodHS256, []byte("test-only-signing-key")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, typ := range []auth.TokenType{auth.TokenTypeAccess, auth.TokenTypeRefresh} {
				token, err := jwt.NewWithClaims(tt.alg, auth.Claims{
					UserID: tt.userID, Role: tt.role, TokenType: typ,
					RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: tt.exp},
				}).SignedString(tt.signKey)
				if err != nil {
					t.Fatal(err)
				}
				if typ == auth.TokenTypeAccess {
					if _, err := verifier.Verify(token); err == nil {
						t.Fatal("gateway accepted an invalid access token")
					}
				} else if _, err := manager.Parse(token, auth.TokenTypeRefresh); err == nil {
					t.Fatal("auth accepted an invalid refresh token")
				}
			}
		})
	}
}

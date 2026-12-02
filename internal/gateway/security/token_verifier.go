package security

import (
	"crypto/rsa"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	jwtlib "github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID    int64       `json:"uid"`
	TokenType string      `json:"typ"`
	Role      models.Role `json:"role"`
	jwtlib.RegisteredClaims
}

type Verifier struct {
	publicKey *rsa.PublicKey
}

func NewVerifier(publicKey *rsa.PublicKey) (*Verifier, error) {
	if publicKey == nil {
		return nil, errors.New("public key is required")
	}

	if publicKey.N == nil || publicKey.N.Sign() <= 0 || publicKey.E < 3 || publicKey.E%2 == 0 || publicKey.E > 1<<31-1 {
		return nil, errors.New("invalid RSA public key")
	}

	return &Verifier{
		publicKey: publicKey,
	}, nil
}

func (v *Verifier) Verify(tokenString string) (*Claims, error) {
	claims := &Claims{}

	token, err := jwtlib.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwtlib.Token) (any, error) {
			if t.Method != jwtlib.SigningMethodRS256 {
				return nil, errors.New("unexpected signing method")
			}
			return v.publicKey, nil
		},
		jwtlib.WithValidMethods([]string{"RS256"}),
		jwtlib.WithExpirationRequired(),
	)

	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}

	if !token.Valid || claims.UserID <= 0 || !claims.Role.IsValid() {
		return nil, errors.New("invalid token")
	}

	if claims.TokenType != "access" {
		return nil, errors.New("not an access token")
	}

	return claims, nil
}

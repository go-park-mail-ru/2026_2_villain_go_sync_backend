package security

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	jwtlib "github.com/golang-jwt/jwt/v5"
)

type TokenType string

const (
	TokenTypeAccess  TokenType = "access"
	TokenTypeRefresh TokenType = "refresh"

	defaultAccessTTL  = 15 * time.Minute
	defaultRefreshTTL = 168 * time.Hour
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

type Claims struct {
	UserID    int64       `json:"uid"`
	TokenType TokenType   `json:"typ"`
	Role      models.Role `json:"role"`
	jwtlib.RegisteredClaims
}

type TokenManager struct {
	privateKey *rsa.PrivateKey
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewTokenManager(
	privateKey *rsa.PrivateKey,
	accessTTL, refreshTTL time.Duration,
) (*TokenManager, error) {
	if privateKey == nil {
		return nil, errors.New("private key is required")
	}

	if err := privateKey.Validate(); err != nil {
		return nil, fmt.Errorf("invalid private key: %w", err)
	}

	if accessTTL <= 0 {
		accessTTL = defaultAccessTTL
	}

	if refreshTTL <= 0 {
		refreshTTL = defaultRefreshTTL
	}

	return &TokenManager{
		privateKey: privateKey,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}, nil
}

func (m *TokenManager) ttlFor(typ TokenType) (time.Duration, error) {
	switch typ {
	case TokenTypeAccess:
		return m.accessTTL, nil
	case TokenTypeRefresh:
		return m.refreshTTL, nil
	default:
		return 0, fmt.Errorf("unknown token type: %s", typ)
	}
}

func (m *TokenManager) Generate(
	userID int64,
	role models.Role,
	typ TokenType,
) (string, error) {
	ttl, err := m.ttlFor(typ)
	if err != nil {
		return "", err
	}

	if userID <= 0 || !role.IsValid() {
		return "", ErrInvalidToken
	}

	now := time.Now()

	claims := Claims{
		UserID:    userID,
		TokenType: typ,
		Role:      role,
		RegisteredClaims: jwtlib.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwtlib.NewNumericDate(now),
			ExpiresAt: jwtlib.NewNumericDate(now.Add(ttl)),
		},
	}

	token := jwtlib.NewWithClaims(
		jwtlib.SigningMethodRS256,
		claims,
	)

	return token.SignedString(m.privateKey)
}

func (m *TokenManager) Parse(
	tokenString string,
	expected TokenType,
) (*Claims, error) {
	claims := &Claims{}

	token, err := jwtlib.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwtlib.Token) (any, error) {
			if t.Method != jwtlib.SigningMethodRS256 {
				return nil, ErrInvalidToken
			}
			return &m.privateKey.PublicKey, nil
		},
		jwtlib.WithValidMethods([]string{"RS256"}),
		jwtlib.WithExpirationRequired(),
	)

	if err != nil {
		if errors.Is(err, jwtlib.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	if !token.Valid || claims.TokenType != expected || claims.UserID <= 0 || !claims.Role.IsValid() {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

func (m *TokenManager) AccessTTL() time.Duration {
	return m.accessTTL
}

func (m *TokenManager) RefreshTTL() time.Duration {
	return m.refreshTTL
}

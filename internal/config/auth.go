package config

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type AuthConfig struct {
	PostgresConfig
	JWTPrivateKey   *rsa.PrivateKey
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

func LoadAuth() (*AuthConfig, error) {
	keyPEM := os.Getenv("JWT_PRIVATE_KEY")
	if keyPEM == "" {
		return nil, errors.New("JWT_PRIVATE_KEY is not set")
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(keyPEM))
	if err != nil {
		return nil, fmt.Errorf("parse JWT_PRIVATE_KEY: %w", err)
	}

	accessTTL, err := loadTokenTTL("ACCESS_TOKEN_TTL")
	if err != nil {
		return nil, err
	}
	refreshTTL, err := loadTokenTTL("REFRESH_TOKEN_TTL")
	if err != nil {
		return nil, err
	}

	postgres, err := LoadPostgres()
	if err != nil {
		return nil, err
	}
	return &AuthConfig{
		PostgresConfig:  *postgres,
		JWTPrivateKey:   key,
		AccessTokenTTL:  accessTTL,
		RefreshTokenTTL: refreshTTL,
	}, nil
}

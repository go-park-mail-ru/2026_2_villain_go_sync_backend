package config

import (
	"crypto/rsa"
	"fmt"
	"os"

	"github.com/golang-jwt/jwt/v5"
)

type GatewayConfig struct {
	HTTPPort        string
	AuthGRPCAddr    string
	UserGRPCAddr    string
	VacancyGRPCAddr string
	JWTPublicKey    *rsa.PublicKey
}

func LoadGateway() (*GatewayConfig, error) {
	cfg := &GatewayConfig{
		HTTPPort:        os.Getenv("HTTP_PORT"),
		AuthGRPCAddr:    os.Getenv("AUTH_GRPC_ADDR"),
		UserGRPCAddr:    os.Getenv("USER_GRPC_ADDR"),
		VacancyGRPCAddr: os.Getenv("VACANCY_GRPC_ADDR"),
	}

	if cfg.HTTPPort == "" {
		cfg.HTTPPort = "8080"
	}

	if cfg.AuthGRPCAddr == "" {
		return nil, fmt.Errorf("AUTH_GRPC_ADDR is required")
	}
	if cfg.UserGRPCAddr == "" {
		return nil, fmt.Errorf("USER_GRPC_ADDR is required")
	}
	if cfg.VacancyGRPCAddr == "" {
		return nil, fmt.Errorf("VACANCY_GRPC_ADDR is required")
	}
	keyPEM := os.Getenv("JWT_PUBLIC_KEY")
	if keyPEM == "" {
		return nil, fmt.Errorf("JWT_PUBLIC_KEY is required")
	}

	key, err := jwt.ParseRSAPublicKeyFromPEM([]byte(keyPEM))
	if err != nil {
		return nil, fmt.Errorf("parse JWT_PUBLIC_KEY: %w", err)
	}
	cfg.JWTPublicKey = key

	return cfg, nil
}

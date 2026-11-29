package config

import (
	"fmt"
	"os"
)

type Config struct {
	HTTPPort        string
	AuthGRPCAddr    string
	UserGRPCAddr    string
	VacancyGRPCAddr string
	JWTPublicKey    string
}

func Load() (*Config, error) {
	cfg := &Config{
		HTTPPort:        os.Getenv("HTTP_PORT"),
		AuthGRPCAddr:    os.Getenv("AUTH_GRPC_ADDR"),
		UserGRPCAddr:    os.Getenv("USER_GRPC_ADDR"),
		VacancyGRPCAddr: os.Getenv("VACANCY_GRPC_ADDR"),
		JWTPublicKey:    os.Getenv("JWT_PUBLIC_KEY"),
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
	if cfg.JWTPublicKey == "" {
		return nil, fmt.Errorf("JWT_PUBLIC_KEY is required")
	}

	return cfg, nil
}

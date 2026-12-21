package config

import (
	"crypto/rsa"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type GatewayConfig struct {
	HTTPPort             string
	AuthGRPCAddr         string
	UserGRPCAddr         string
	VacancyGRPCAddr      string
	ApplicationGRPCAddr  string
	NotificationGRPCAddr string
	GRPCTimeout          time.Duration
	JWTPublicKey         *rsa.PublicKey
	OnlineConfURL        string
}

func LoadGateway() (*GatewayConfig, error) {
	cfg := &GatewayConfig{
		HTTPPort:      os.Getenv("HTTP_PORT"),
		GRPCTimeout:   10 * time.Second,
		OnlineConfURL: os.Getenv("ONLINECONF_URL"),
	}
	if cfg.HTTPPort == "" {
		cfg.HTTPPort = "8080"
	}
	if !validPort(cfg.HTTPPort) {
		return nil, fmt.Errorf("HTTP_PORT must be between 1 and 65535")
	}
	if value := os.Getenv("GATEWAY_GRPC_TIMEOUT"); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil || timeout <= 0 {
			return nil, fmt.Errorf("GATEWAY_GRPC_TIMEOUT must be a positive duration")
		}
		cfg.GRPCTimeout = timeout
	}

	for _, service := range []struct {
		env    string
		target *string
	}{
		{"AUTH_GRPC_ADDR", &cfg.AuthGRPCAddr},
		{"USER_GRPC_ADDR", &cfg.UserGRPCAddr},
		{"VACANCY_GRPC_ADDR", &cfg.VacancyGRPCAddr},
		{"APPLICATION_GRPC_ADDR", &cfg.ApplicationGRPCAddr},
	} {
		address := os.Getenv(service.env)
		host, port, err := net.SplitHostPort(address)
		if err != nil || host == "" || strings.ContainsAny(host, " /\t\r\n") || !validPort(port) {
			return nil, fmt.Errorf("%s must be a host:port address", service.env)
		}
		*service.target = address
	}

	notification, err := notificationAddress()
	if err != nil {
		return nil, err
	}
	cfg.NotificationGRPCAddr = notification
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

func validPort(value string) bool {
	port, err := strconv.ParseUint(value, 10, 16)
	return err == nil && port > 0
}

func notificationAddress() (string, error) {
	addr := os.Getenv("NOTIFICATION_GRPC_ADDR")
	if addr == "" {
		return "127.0.0.1:2009", nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" || strings.ContainsAny(host, " /\t\r\n") || !validPort(port) {
		return "", fmt.Errorf("NOTIFICATION_GRPC_ADDR must be a host:port address")
	}
	return addr, nil
}

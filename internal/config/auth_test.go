package config

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"
)

func TestLoadAuth(t *testing.T) {
	t.Setenv("S3_BUCKET", "")
	t.Setenv("ACCESS_TOKEN_TTL", "10m")
	t.Setenv("REFRESH_TOKEN_TTL", "72h")
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", "")
	t.Setenv("DB_USER", "test-user")
	t.Setenv("DB_PASSWORD", "test-password")
	t.Setenv("DB_NAME", "test-db")
	t.Setenv("JWT_PRIVATE_KEY", "")
	if _, err := LoadAuth(); err == nil {
		t.Fatal("missing RSA key was accepted")
	}
	t.Setenv("JWT_PRIVATE_KEY", "invalid PEM")
	if _, err := LoadAuth(); err == nil {
		t.Fatal("invalid RSA key was accepted")
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	t.Setenv("JWT_PRIVATE_KEY", string(keyPEM))

	cfg, err := LoadAuth()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.JWTPrivateKey.Equal(key) || cfg.AccessTokenTTL != 10*time.Minute || cfg.RefreshTokenTTL != 72*time.Hour || cfg.Port != "5432" {
		t.Fatal("auth configuration differs from the supplied key, TTLs, or default DB port")
	}
}

func TestLoadGatewayPublicKey(t *testing.T) {
	t.Setenv("AUTH_GRPC_ADDR", "auth:50051")
	t.Setenv("USER_GRPC_ADDR", "seeker:50052")
	t.Setenv("VACANCY_GRPC_ADDR", "vacancy:50053")
	t.Setenv("APPLICATION_GRPC_ADDR", "application:50054")
	t.Setenv("GATEWAY_GRPC_TIMEOUT", "")
	t.Setenv("HTTP_PORT", "")

	for _, invalid := range []string{"", "invalid PEM"} {
		t.Setenv("JWT_PUBLIC_KEY", invalid)
		if _, err := LoadGateway(); err == nil {
			t.Fatal("missing or invalid public key was accepted")
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&key.PublicKey)})
	t.Setenv("JWT_PUBLIC_KEY", string(keyPEM))
	cfg, err := LoadGateway()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPPort != "8080" || cfg.GRPCTimeout != 10*time.Second || cfg.ApplicationGRPCAddr != "application:50054" {
		t.Fatal("unexpected gateway defaults or application address")
	}
	if !cfg.JWTPublicKey.Equal(&key.PublicKey) {
		t.Fatal("gateway loaded a different public key")
	}
}

func TestLoadTokenTTL(t *testing.T) {
	for _, name := range []string{"ACCESS_TOKEN_TTL", "REFRESH_TOKEN_TTL"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "")
			if ttl, err := loadTokenTTL(name); ttl != 0 || err != nil {
				t.Fatalf("unset TTL = %v, %v", ttl, err)
			}
			t.Setenv(name, "invalid")
			if _, err := loadTokenTTL(name); err == nil {
				t.Fatal("expected an error for invalid TTL")
			}
		})
	}
}

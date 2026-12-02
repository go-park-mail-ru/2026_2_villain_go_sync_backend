package config

import (
	"net/url"
	"strings"
	"testing"
)

func TestPostgresDSNEscapesCredentials(t *testing.T) {
	cfg := PostgresConfig{Host: "::1", Port: "5432", User: "runtime@role", Password: "a:b@c/?#%", Name: "data/name"}
	dsn, err := url.Parse(cfg.DSN())
	if err != nil {
		t.Fatal(err)
	}
	password, _ := dsn.User.Password()
	if dsn.User.Username() != cfg.User || password != cfg.Password || dsn.Hostname() != cfg.Host ||
		dsn.Port() != cfg.Port || dsn.Path != "/"+cfg.Name || dsn.Query().Get("sslmode") != "disable" {
		t.Fatal("DSN did not round-trip the configured connection parameters")
	}
}

func TestLoadPostgresRequiredFields(t *testing.T) {
	for _, required := range []string{"DB_HOST", "DB_USER", "DB_PASSWORD", "DB_NAME"} {
		t.Run(required, func(t *testing.T) {
			t.Setenv("DB_HOST", "localhost")
			t.Setenv("DB_USER", "user")
			t.Setenv("DB_PASSWORD", "password")
			t.Setenv("DB_NAME", "database")
			t.Setenv(required, "")

			cfg, err := LoadPostgres()
			if cfg != nil || err == nil || !strings.Contains(err.Error(), required) {
				t.Fatalf("expected an error identifying %s, got %v", required, err)
			}
		})
	}
}

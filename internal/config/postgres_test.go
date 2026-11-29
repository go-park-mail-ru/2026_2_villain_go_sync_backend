package config

import (
	"net/url"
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

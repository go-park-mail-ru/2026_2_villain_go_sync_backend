package main

import (
	"crypto/rsa"
	"errors"
	"os"
	"strings"
	"unicode"

	"github.com/golang-jwt/jwt/v5"
)

type config struct {
	addr             string
	databaseURL      string
	productReaderURL string
	jwtPublicKey     *rsa.PublicKey
	snapshotSecret   string
}

func loadConfig() (config, error) {
	cfg := config{
		addr:             os.Getenv("ONLINECONF_ADDR"),
		databaseURL:      os.Getenv("ONLINECONF_DATABASE_URL"),
		productReaderURL: os.Getenv("ONLINECONF_PRODUCT_READER_DATABASE_URL"),
		snapshotSecret:   os.Getenv("ONLINECONF_SNAPSHOT_SECRET"),
	}
	if cfg.addr == "" {
		cfg.addr = ":8081"
	}
	keyPEM := os.Getenv("JWT_PUBLIC_KEY")
	switch {
	case cfg.databaseURL == "":
		return config{}, errors.New("ONLINECONF_DATABASE_URL is required")
	case cfg.productReaderURL == "":
		return config{}, errors.New("ONLINECONF_PRODUCT_READER_DATABASE_URL is required")
	case strings.TrimSpace(keyPEM) == "":
		return config{}, errors.New("JWT_PUBLIC_KEY is required")
	case cfg.snapshotSecret == "" || strings.ContainsFunc(cfg.snapshotSecret, unicode.IsSpace):
		return config{}, errors.New("ONLINECONF_SNAPSHOT_SECRET must be a nonempty token without whitespace")
	}
	key, err := jwt.ParseRSAPublicKeyFromPEM([]byte(keyPEM))
	if err != nil {
		return config{}, errors.New("invalid JWT_PUBLIC_KEY")
	}
	cfg.jwtPublicKey = key
	return cfg, nil
}

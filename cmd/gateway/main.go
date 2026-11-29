package main

import (
	"log"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	handler := buildGateway(cfg)

	server := &http.Server{
		Addr:    ":" + cfg.HTTPPort,
		Handler: handler,
	}

	log.Printf("gateway started on port %s", cfg.HTTPPort)

	if err := server.ListenAndServe(); err != nil &&
		err != http.ErrServerClosed {
		log.Fatalf("gateway server: %v", err)
	}
}

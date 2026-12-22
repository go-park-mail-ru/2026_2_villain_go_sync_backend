package config

import (
	"fmt"
	"os"
	"strconv"
)

type NotificationConfig struct {
	*PostgresConfig
	GRPCPort int
}

func LoadNotification() (*NotificationConfig, error) {
	postgres, err := LoadPostgres()
	if err != nil {
		return nil, err
	}
	rawPort := os.Getenv("NOTIFICATION_GRPC_PORT")
	if rawPort == "" {
		rawPort = "2009"
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port <= 0 || port > 65535 {
		return nil, fmt.Errorf("NOTIFICATION_GRPC_PORT must be between 1 and 65535")
	}
	return &NotificationConfig{PostgresConfig: postgres, GRPCPort: port}, nil
}

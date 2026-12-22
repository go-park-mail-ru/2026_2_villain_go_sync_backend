package config

import (
	"fmt"
	"os"
	"strconv"
)

type ApplicationConfig struct {
	*PostgresConfig
	GRPCPort             int
	SeekerGRPCAddr       string
	VacancyGRPCAddr      string
	NotificationGRPCAddr string
}

func LoadApplication() (*ApplicationConfig, error) {
	postgres, err := LoadPostgres()
	if err != nil {
		return nil, err
	}
	rawPort := os.Getenv("APPLICATION_GRPC_PORT")
	if rawPort == "" {
		rawPort = "2008"
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port <= 0 || port > 65535 {
		return nil, fmt.Errorf("APPLICATION_GRPC_PORT must be between 1 and 65535")
	}
	seekerAddr := os.Getenv("USER_GRPC_ADDR")
	if seekerAddr == "" {
		return nil, fmt.Errorf("USER_GRPC_ADDR is required")
	}
	vacancyAddr := os.Getenv("VACANCY_GRPC_ADDR")
	if vacancyAddr == "" {
		return nil, fmt.Errorf("VACANCY_GRPC_ADDR is required")
	}
	addr, err := notificationAddress()
	if err != nil {
		return nil, err
	}
	return &ApplicationConfig{NotificationGRPCAddr: addr,
		PostgresConfig: postgres, GRPCPort: port, SeekerGRPCAddr: seekerAddr, VacancyGRPCAddr: vacancyAddr,
	}, nil
}

package config

import "testing"

func TestNotificationConfig(t *testing.T) {
	t.Setenv("DB_NAME", "test")
	t.Setenv("DB_USER", "test")
	t.Setenv("DB_HOST", "postgres")
	t.Setenv("DB_PASSWORD", "test")
	t.Setenv("NOTIFICATION_GRPC_PORT", "")
	cfg, err := LoadNotification()
	if err != nil || cfg.GRPCPort != 2009 {
		t.Fatalf("default port: %v", err)
	}
	t.Setenv("NOTIFICATION_GRPC_PORT", "65536")
	if _, err = LoadNotification(); err == nil {
		t.Fatal("invalid port accepted")
	}
	t.Setenv("NOTIFICATION_GRPC_ADDR", "notification:2009")
	if addr, err := notificationAddress(); err != nil || addr != "notification:2009" {
		t.Fatal(addr, err)
	}
	t.Setenv("NOTIFICATION_GRPC_ADDR", "notification")
	if _, err = notificationAddress(); err == nil {
		t.Fatal("invalid address accepted")
	}
}

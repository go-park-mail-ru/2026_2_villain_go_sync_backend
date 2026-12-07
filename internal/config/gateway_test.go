package config

import (
	"strings"
	"testing"
)

func TestGatewayRejectsInvalidNetworkConfig(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"APPLICATION_GRPC_ADDR", ""},
		{"APPLICATION_GRPC_ADDR", "application"},
		{"USER_GRPC_ADDR", "seeker:0"},
		{"VACANCY_GRPC_ADDR", "vacancy:65536"},
		{"AUTH_GRPC_ADDR", ":50051"},
		{"HTTP_PORT", "0"},
		{"GATEWAY_GRPC_TIMEOUT", "0s"},
		{"GATEWAY_GRPC_TIMEOUT", "bad"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv("HTTP_PORT", "8080")
			t.Setenv("GATEWAY_GRPC_TIMEOUT", "2s")
			t.Setenv("AUTH_GRPC_ADDR", "auth:50051")
			t.Setenv("USER_GRPC_ADDR", "seeker:2007")
			t.Setenv("VACANCY_GRPC_ADDR", "vacancy:2903")
			t.Setenv("APPLICATION_GRPC_ADDR", "application:2008")
			t.Setenv(tc.key, tc.value)
			_, err := LoadGateway()
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("error = %v, want error for %s", err, tc.key)
			}
		})
	}
}

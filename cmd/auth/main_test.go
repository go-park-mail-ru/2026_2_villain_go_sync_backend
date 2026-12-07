package main

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

func TestServeStopsOnCancellation(t *testing.T) {
	listener := bufconn.Listen(1 << 20)
	defer listener.Close()

	server := grpc.NewServer()
	healthv1.RegisterHealthServer(server, health.NewServer())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- serve(ctx, server, listener)
	}()

	conn, err := grpc.NewClient("passthrough:///auth-shutdown",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	checkCtx, stopCheck := context.WithTimeout(t.Context(), 3*time.Second)
	defer stopCheck()
	if _, err := healthv1.NewHealthClient(conn).Check(checkCtx, &healthv1.HealthCheckRequest{}); err != nil {
		t.Fatal(err)
	}

	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("gRPC server did not stop")
	}
}

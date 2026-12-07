package auth

import (
	"context"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/auth/v1"
	"google.golang.org/grpc"
)

type stubAuthClient struct {
	registerFn func(context.Context, *pb.RegisterRequest) (*pb.RegisterResponse, error)
	loginFn    func(context.Context, *pb.LoginRequest) (*pb.LoginResponse, error)
	refreshFn  func(context.Context, *pb.RefreshRequest) (*pb.RefreshResponse, error)
}

func (c *stubAuthClient) Register(ctx context.Context, req *pb.RegisterRequest, _ ...grpc.CallOption) (*pb.RegisterResponse, error) {
	return c.registerFn(ctx, req)
}

func (c *stubAuthClient) Login(ctx context.Context, req *pb.LoginRequest, _ ...grpc.CallOption) (*pb.LoginResponse, error) {
	return c.loginFn(ctx, req)
}

func (c *stubAuthClient) Refresh(ctx context.Context, req *pb.RefreshRequest, _ ...grpc.CallOption) (*pb.RefreshResponse, error) {
	return c.refreshFn(ctx, req)
}

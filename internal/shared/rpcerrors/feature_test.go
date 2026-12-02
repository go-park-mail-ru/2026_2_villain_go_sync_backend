package rpcerrors

import (
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestFeatureDisabledUsesTypedReason(t *testing.T) {
	wire := status.Convert(FeatureDisabled())
	if !IsFeatureDisabled(status.FromProto(wire.Proto()).Err()) {
		t.Fatal("typed reason lost over gRPC")
	}
	if IsFeatureDisabled(status.Error(codes.PermissionDenied, wire.Message())) {
		t.Fatal("ordinary permission denial matched by message")
	}
	changed, err := status.New(codes.PermissionDenied, "different message").WithDetails(&errdetails.ErrorInfo{
		Reason: featureDisabledReason, Domain: errorDomain,
	})
	if err != nil || !IsFeatureDisabled(changed.Err()) {
		t.Fatalf("typed reason depends on message: %v", err)
	}
}

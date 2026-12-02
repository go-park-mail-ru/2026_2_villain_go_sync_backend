package rpcerrors

import (
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/apperrors"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const featureDisabledReason = "FEATURE_DISABLED"
const errorDomain = "hirenoon"

func FeatureDisabled() error {
	base := status.New(codes.PermissionDenied, apperrors.ErrFeatureDisabled.Error())
	withReason, err := base.WithDetails(&errdetails.ErrorInfo{Reason: featureDisabledReason, Domain: errorDomain})
	if err != nil {
		return base.Err()
	}
	return withReason.Err()
}

func IsFeatureDisabled(err error) bool {
	s := status.Convert(err)
	if s.Code() != codes.PermissionDenied {
		return false
	}
	for _, detail := range s.Details() {
		if info, ok := detail.(*errdetails.ErrorInfo); ok && info.Reason == featureDisabledReason && info.Domain == errorDomain {
			return true
		}
	}
	return false
}

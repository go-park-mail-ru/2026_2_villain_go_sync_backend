package httputil

import (
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func GRPCCodeToHTTP(err error) int {
	st, ok := status.FromError(err)
	if !ok {
		return http.StatusInternalServerError
	}
	switch st.Code() {
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.NotFound:
		return http.StatusNotFound
	case codes.AlreadyExists:
		return http.StatusConflict
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}

func WriteGRPCTransportError(w http.ResponseWriter, err error) bool {
	switch GRPCCodeToHTTP(err) {
	case http.StatusServiceUnavailable:
		WriteError(w, http.StatusServiceUnavailable, "service unavailable")
	case http.StatusGatewayTimeout:
		WriteError(w, http.StatusGatewayTimeout, "service timeout")
	default:
		return false
	}
	return true
}

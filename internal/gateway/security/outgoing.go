package security

import (
	"context"
	"strconv"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc/metadata"
)

func OutgoingIdentityContext(ctx context.Context) (context.Context, bool) {
	userID, hasUserID := UserIDFromContext(ctx)
	role, hasRole := RoleFromContext(ctx)
	if !hasUserID || userID <= 0 || !hasRole || !role.IsValid() {
		return nil, false
	}

	md, _ := metadata.FromOutgoingContext(ctx)
	if md == nil {
		md = metadata.MD{}
	}
	md.Set(rpcidentity.UserIDKey, strconv.FormatInt(userID, 10))
	md.Set(rpcidentity.RoleKey, string(role))
	return metadata.NewOutgoingContext(ctx, md), true
}

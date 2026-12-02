package rpcidentity

import (
	"context"
	"strconv"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/grpc/metadata"
)

const (
	UserIDKey = "x-user-id"
	RoleKey   = "x-user-role"
)

func FromIncomingContext(ctx context.Context) (int64, models.Role, bool) {
	md, _ := metadata.FromIncomingContext(ctx)
	ids, roles := md.Get(UserIDKey), md.Get(RoleKey)
	if len(ids) != 1 || len(roles) != 1 {
		return 0, "", false
	}
	id, err := strconv.ParseInt(ids[0], 10, 64)
	role := models.Role(roles[0])
	return id, role, err == nil && id > 0 && role.IsValid()
}

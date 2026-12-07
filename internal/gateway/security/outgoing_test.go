package security

import (
	"slices"
	"testing"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/rpcidentity"
	"google.golang.org/grpc/metadata"
)

func TestOutgoingIdentityContext(t *testing.T) {
	ctx := metadata.AppendToOutgoingContext(t.Context(),
		rpcidentity.UserIDKey, "999",
		rpcidentity.RoleKey, "seeker",
		"x-request-id", "request-1",
	)
	if _, ok := OutgoingIdentityContext(ctx); ok {
		t.Fatal("metadata alone supplied an identity")
	}

	ctx = WithUserID(ctx, 42)
	if _, ok := OutgoingIdentityContext(ctx); ok {
		t.Fatal("identity without a role was accepted")
	}

	ctx = WithRole(ctx, models.RoleEmployer)
	out, ok := OutgoingIdentityContext(ctx)
	if !ok {
		t.Fatal("verified identity was rejected")
	}
	md, _ := metadata.FromOutgoingContext(out)
	for key, want := range map[string]string{
		rpcidentity.UserIDKey: "42",
		rpcidentity.RoleKey:   "employer",
		"x-request-id":        "request-1",
	} {
		if got := md.Get(key); !slices.Equal(got, []string{want}) {
			t.Errorf("%s = %v, want only %q", key, got, want)
		}
	}
}

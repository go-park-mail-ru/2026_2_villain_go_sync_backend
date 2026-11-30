package runtimeconfigclient

import (
	"context"
	"os"

	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/usecase/runtimeconfig"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/pkg/onlineconf"
)

func Start(ctx context.Context, url string) (runtimeconfig.Settings, func(), error) {
	if url == "" {
		return runtimeconfig.New(nil), func() {}, nil
	}
	client, err := onlineconf.NewClient(url, os.Getenv("ONLINECONF_SNAPSHOT_SECRET"))
	if err != nil {
		return runtimeconfig.Settings{}, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	cache := onlineconf.StartCache(ctx, client)
	return runtimeconfig.New(cache), func() {
		cancel()
		<-cache.Done()
	}, nil
}

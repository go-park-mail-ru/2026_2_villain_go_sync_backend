package main

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"

	gatewayhttp "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/gateway/httputil"
)

func onlineConfAdmin(baseURL string) http.Handler {
	if baseURL == "" {
		return nil
	}
	target, _ := url.Parse(baseURL)
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Header.Del("Authorization")
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			gatewayhttp.WriteError(w, http.StatusServiceUnavailable, "dependency unavailable")
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(path.Clean(r.URL.Path)+"/", "/api/onlineconf/admin/") {
			http.NotFound(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

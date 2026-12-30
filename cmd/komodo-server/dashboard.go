package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/cosmind-rusu/komodo/web"
)

func (komodoP *httpProxy) komodoServeDashboard(komodoW http.ResponseWriter, komodoR *http.Request) {
	komodoW.Header().Set("Cache-Control", "no-store")
	komodoW.Header().Set("X-Content-Type-Options", "nosniff")
	komodoW.Header().Set("Referrer-Policy", "no-referrer")
	if komodoR.Method != http.MethodGet && komodoR.Method != http.MethodHead {
		komodoW.Header().Set("Allow", "GET, HEAD")
		http.Error(komodoW, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !komodoAuthorizedDashboardRequest(komodoR, komodoP.authToken, komodoP.allowLocalDashboard) {
		komodoW.Header().Set("WWW-Authenticate", `Basic realm="komodo", charset="UTF-8"`)
		http.Error(komodoW, "authentication required", http.StatusUnauthorized)
		return
	}
	if komodoR.URL.Path == "/_komodo/tunnels" {
		komodoW.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(komodoW).Encode(komodoP.registry.KomodoList())
		return
	}
	if komodoR.URL.Path != "/" && komodoR.URL.Path != "/_komodo" {
		komodoAsset, komodoErr := web.KomodoDashboardAssets.ReadFile(strings.TrimPrefix(komodoR.URL.Path, "/"))
		if komodoErr != nil {
			http.NotFound(komodoW, komodoR)
			return
		}
		switch path.Ext(komodoR.URL.Path) {
		case ".css":
			komodoW.Header().Set("Content-Type", "text/css; charset=utf-8")
		case ".svg":
			komodoW.Header().Set("Content-Type", "image/svg+xml")
		case ".woff2":
			komodoW.Header().Set("Content-Type", "font/woff2")
		default:
			http.NotFound(komodoW, komodoR)
			return
		}
		_, _ = komodoW.Write(komodoAsset)
		return
	}
	komodoW.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprint(komodoW, web.KomodoDashboardHTML)
}

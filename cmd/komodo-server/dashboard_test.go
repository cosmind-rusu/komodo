package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/cosmind-rusu/komodo/web"
)

func TestKomodoDashboardEmbeddedResources(komodoT *testing.T) {
	komodoProxy := komodoNewHTTPProxy("example.com", tunnel.KomodoNewRegistry())
	komodoProxy.authToken = "secret"
	for komodoPath, komodoType := range map[string]string{
		"/":                                    "text/html",
		"/_komodo":                             "text/html",
		"/dashboard.css":                       "text/css",
		"/logo.svg":                            "image/svg+xml",
		"/manglar.svg":                         "image/svg+xml",
		"/descanso.svg":                        "image/svg+xml",
		"/fonts/rubik-latin-wght-normal.woff2": "font/woff2",
		"/fonts/bowlby-one-sc-latin-400-normal.woff2": "font/woff2",
		"/index.html":             "",
		"/dashboard-preview.html": "",
		"/dashboard.go":           "",
		"/../logo.svg":            "",
	} {
		komodoReq := httptest.NewRequest(http.MethodGet, "http://example.com"+komodoPath, nil)
		komodoReq.Header.Set("Authorization", "Bearer secret")
		komodoRec := httptest.NewRecorder()
		komodoProxy.ServeHTTP(komodoRec, komodoReq)
		if komodoType == "" {
			if komodoRec.Code != http.StatusNotFound {
				komodoT.Errorf("%s: expected 404, got %d", komodoPath, komodoRec.Code)
			}
			continue
		}
		if komodoRec.Code != http.StatusOK || !strings.HasPrefix(komodoRec.Header().Get("Content-Type"), komodoType) || komodoRec.Body.Len() == 0 {
			komodoT.Errorf("%s: status %d, headers %v", komodoPath, komodoRec.Code, komodoRec.Header())
		}
		if komodoType == "text/html" && komodoRec.Body.String() != web.KomodoDashboardHTML {
			komodoT.Errorf("%s differs from the preview", komodoPath)
		}
		if komodoRec.Header().Get("Cache-Control") != "no-store" {
			komodoT.Errorf("%s can be cached", komodoPath)
		}
	}
}

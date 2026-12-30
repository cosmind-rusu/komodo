package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
)

func TestKomodoPublicTunnelURLDerivesPortFromListenAddress(komodoT *testing.T) {
	komodoCfg := serverConfig{
		domain:    "example.com",
		httpAddr:  "127.0.0.1:18080",
		httpPort:  "8080",
		httpsAddr: "127.0.0.1:1443",
		httpsPort: "443",
	}
	if komodoGot := komodoPublicTunnelURL("app", komodoCfg); komodoGot != "http://app.example.com:18080" {
		komodoT.Fatalf("HTTP public URL = %q, want listener port 18080", komodoGot)
	}
	komodoCfg.httpsEnabled = true
	if komodoGot := komodoPublicTunnelURL("app", komodoCfg); komodoGot != "https://app.example.com:1443" {
		komodoT.Fatalf("HTTPS public URL = %q, want listener port 1443", komodoGot)
	}
	komodoCfg.publicTLSPort = "4443"
	if komodoGot := komodoPublicTunnelURL("app", komodoCfg); komodoGot != "https://app.example.com:4443" {
		komodoT.Fatalf("HTTPS public URL = %q, want explicit public port 4443", komodoGot)
	}
}

func TestKomodoPublicTunnelURLKeepsLegacyPortFallback(komodoT *testing.T) {
	komodoCfg := serverConfig{domain: "example.com", httpPort: "8080"}
	if komodoGot := komodoPublicTunnelURL("app", komodoCfg); komodoGot != "http://app.example.com:8080" {
		komodoT.Fatalf("legacy HTTP public URL = %q", komodoGot)
	}
	komodoCfg.httpsEnabled = true
	komodoCfg.httpsPort = "443"
	if komodoGot := komodoPublicTunnelURL("app", komodoCfg); komodoGot != "https://app.example.com" {
		komodoT.Fatalf("legacy HTTPS public URL = %q", komodoGot)
	}
}

func TestKomodoRedirectUsesHTTPSListenAddressPort(komodoT *testing.T) {
	komodoCfg := serverConfig{domain: "example.com", httpsAddr: "127.0.0.1:1443", httpsPort: "443"}
	komodoReq := httptest.NewRequest(http.MethodGet, "http://example.com/path", nil)
	komodoReq.Host = "example.com"
	komodoRec := httptest.NewRecorder()
	komodoRedirectToHTTPS(komodoCfg, tunnel.KomodoNewRegistry()).ServeHTTP(komodoRec, komodoReq)
	if komodoGot := komodoRec.Header().Get("Location"); komodoGot != "https://example.com:1443/path" {
		komodoT.Fatalf("redirect Location = %q", komodoGot)
	}
}

func TestKomodoLoadServerConfigRejectsDomainWithPort(komodoT *testing.T) {
	komodoT.Setenv("KOMODO_CONTROL_TLS_MODE", "plaintext")
	komodoT.Setenv("KOMODO_INSECURE_MODE", "loopback")
	komodoT.Setenv("KOMODO_CONTROL_LISTEN_ADDR", "127.0.0.1:7000")
	komodoT.Setenv("KOMODO_HTTP_LISTEN_ADDR", "127.0.0.1:8080")
	komodoT.Setenv("KOMODO_HTTPS", "false")
	komodoT.Setenv("KOMODO_AUTH_TOKEN", "")
	komodoT.Setenv("KOMODO_CONTROL_TLS_CERT", "")
	komodoT.Setenv("KOMODO_CONTROL_TLS_KEY", "")
	komodoT.Setenv("KOMODO_HTTPS_TLS_CERT", "")
	komodoT.Setenv("KOMODO_HTTPS_TLS_KEY", "")
	for _, komodoDomain := range []string{"example.com:7000", "https://example.com", "example.com/path", "127.0.0.1", "[::1]"} {
		komodoT.Setenv("KOMODO_DOMAIN", komodoDomain)
		_, komodoErr := komodoLoadServerConfig()
		if komodoErr == nil || !strings.Contains(komodoErr.Error(), "KOMODO_DOMAIN") {
			komodoT.Fatalf("KOMODO_DOMAIN=%q was accepted: %v", komodoDomain, komodoErr)
		}
	}
	komodoT.Setenv("KOMODO_DOMAIN", "Example.COM.")
	komodoCfg, komodoErr := komodoLoadServerConfig()
	if komodoErr != nil {
		komodoT.Fatalf("valid hostname rejected: %v", komodoErr)
	}
	if komodoCfg.domain != "example.com" {
		komodoT.Fatalf("normalized domain = %q", komodoCfg.domain)
	}
}

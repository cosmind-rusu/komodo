package main

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"golang.org/x/crypto/acme/autocert"
)

func komodoNormalizeHost(komodoHost string) string {
	if komodoH, _, komodoErr := net.SplitHostPort(komodoHost); komodoErr == nil {
		komodoHost = komodoH
	}
	komodoHost = strings.Trim(komodoHost, "[]")
	return strings.TrimSuffix(strings.ToLower(komodoHost), ".")
}

func komodoValidHTTPHost(komodoValue string) (string, bool) {
	if komodoValue == "" || strings.TrimSpace(komodoValue) != komodoValue || strings.ContainsAny(komodoValue, "/\\@\r\n\t ") {
		return "", false
	}
	komodoHost := komodoValue
	if komodoH, komodoPort, komodoErr := net.SplitHostPort(komodoValue); komodoErr == nil {
		if !komodoValidPort(komodoPort) {
			return "", false
		}
		komodoHost = komodoH
	} else if strings.Contains(komodoValue, ":") && net.ParseIP(strings.Trim(komodoValue, "[]")) == nil {
		return "", false
	}
	komodoHost = komodoNormalizeHost(komodoHost)
	if komodoHost == "" {
		return "", false
	}
	return komodoHost, true
}

func komodoAllowedTunnelHost(komodoHost, komodoDomain string, komodoRegistry *tunnel.Registry) bool {
	komodoHost = komodoNormalizeHost(komodoHost)
	komodoDomain = komodoNormalizeHost(komodoDomain)
	if komodoHost == komodoDomain {
		return true
	}
	komodoSuffix := "." + komodoDomain
	if !strings.HasSuffix(komodoHost, komodoSuffix) {
		return false
	}
	komodoId := strings.TrimSuffix(komodoHost, komodoSuffix)
	if !komodoIsValidSubdomain(komodoId) {
		return false
	}
	komodoEntry, komodoOk := komodoRegistry.KomodoGet(komodoId)
	return komodoOk && komodoEntry.Type == tunnel.KomodoTunnelHTTP
}

func komodoTunnelHostPolicy(komodoDomain string, komodoRegistry *tunnel.Registry) autocert.HostPolicy {
	return func(_ context.Context, komodoHost string) error {
		komodoNormalized, komodoOk := komodoValidHTTPHost(komodoHost)
		if !komodoOk || !komodoAllowedTunnelHost(komodoNormalized, komodoDomain, komodoRegistry) {
			return fmt.Errorf("acme host is not the base domain or an active HTTP tunnel")
		}
		return nil
	}
}

func komodoRedirectToHTTPS(komodoCfg serverConfig, komodoRegistry *tunnel.Registry) http.Handler {
	return http.HandlerFunc(func(komodoW http.ResponseWriter, komodoR *http.Request) {
		komodoHost, komodoOk := komodoValidHTTPHost(komodoR.Host)
		if !komodoOk || !komodoAllowedTunnelHost(komodoHost, komodoCfg.domain, komodoRegistry) {
			http.Error(komodoW, "invalid Host header", http.StatusBadRequest)
			return
		}
		komodoTarget := url.URL{
			Scheme:   "https",
			Host:     komodoWithPort(komodoHost, komodoPublicPort(komodoCfg.publicTLSPort, komodoListenAddressPort(komodoCfg.httpsAddr, komodoCfg.httpsPort)), "443"),
			Path:     komodoR.URL.Path,
			RawPath:  komodoR.URL.RawPath,
			RawQuery: komodoR.URL.RawQuery,
		}
		http.Redirect(komodoW, komodoR, komodoTarget.String(), http.StatusMovedPermanently)
	})
}

func komodoAuthorizedDashboardRequest(komodoR *http.Request, komodoToken string, komodoAllowLocal bool) bool {
	if komodoToken == "" {
		return komodoAllowLocal && komodoIsLoopbackHost(komodoAddressHost(komodoR.RemoteAddr))
	}
	if komodoUsername, komodoPassword, komodoOk := komodoR.BasicAuth(); komodoOk {
		if subtle.ConstantTimeCompare([]byte(komodoUsername), []byte("komodo")) == 1 &&
			subtle.ConstantTimeCompare([]byte(komodoPassword), []byte(komodoToken)) == 1 {
			return true
		}
	}
	komodoAuth := komodoR.Header.Get("Authorization")
	if len(komodoAuth) > 7 && strings.EqualFold(komodoAuth[:7], "Bearer ") {
		komodoProvided := strings.TrimSpace(komodoAuth[7:])
		return subtle.ConstantTimeCompare([]byte(komodoProvided), []byte(komodoToken)) == 1
	}
	return false
}

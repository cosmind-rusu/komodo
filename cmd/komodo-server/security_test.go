package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/hashicorp/yamux"
)

func TestKomodoTunnelHostPolicyRequiresActiveTunnel(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoPolicy := komodoTunnelHostPolicy("Example.COM.", komodoRegistry)
	komodoCtx := context.Background()
	if komodoErr := komodoPolicy(komodoCtx, "example.com:443"); komodoErr != nil {
		komodoT.Fatalf("base domain rejected: %v", komodoErr)
	}
	for _, komodoHost := range []string{"app.example.com", "nested.app.example.com", "evilexample.com", "example.com.evil.test", "evil.test@example.com"} {
		if komodoErr := komodoPolicy(komodoCtx, komodoHost); komodoErr == nil {
			komodoT.Fatalf("host %q allowed without an active HTTP tunnel", komodoHost)
		}
	}

	komodoRegistry.KomodoAdd("app", &tunnel.TunnelEntry{Type: tunnel.KomodoTunnelHTTP})
	if komodoErr := komodoPolicy(komodoCtx, "APP.EXAMPLE.COM."); komodoErr != nil {
		komodoT.Fatalf("active tunnel rejected after registry update: %v", komodoErr)
	}
	komodoRegistry.KomodoRemove("app")
	if komodoErr := komodoPolicy(komodoCtx, "app.example.com"); komodoErr == nil {
		komodoT.Fatal("closure did not observe tunnel removal")
	}
	komodoRegistry.KomodoAdd("tcp", &tunnel.TunnelEntry{Type: tunnel.KomodoTunnelTCP})
	if komodoErr := komodoPolicy(komodoCtx, "tcp.example.com"); komodoErr == nil {
		komodoT.Fatal("TCP tunnel must not authorize an HTTP certificate")
	}
}

func TestKomodoRedirectToHTTPSRejectsOpenRedirectHosts(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoRegistry.KomodoAdd("app", &tunnel.TunnelEntry{Type: tunnel.KomodoTunnelHTTP})
	komodoCfg := serverConfig{domain: "example.com", httpsPort: "443"}
	komodoHandler := komodoRedirectToHTTPS(komodoCfg, komodoRegistry)

	for _, komodoHost := range []string{"evil.test", "unknown.example.com", "example.com@evil.test", "example.com:bad", "//evil.test"} {
		komodoReq := httptest.NewRequest(http.MethodGet, "http://example.com/path", nil)
		komodoReq.Host = komodoHost
		komodoRec := httptest.NewRecorder()
		komodoHandler.ServeHTTP(komodoRec, komodoReq)
		if komodoRec.Code != http.StatusBadRequest {
			komodoT.Fatalf("Host %q: status = %d, want 400", komodoHost, komodoRec.Code)
		}
		if komodoLocation := komodoRec.Header().Get("Location"); komodoLocation != "" {
			komodoT.Fatalf("Host %q produced redirect %q", komodoHost, komodoLocation)
		}
	}

	komodoReq := httptest.NewRequest(http.MethodGet, "http://app.example.com/login?next=%2Fhome", nil)
	komodoReq.Host = "app.example.com:80"
	komodoRec := httptest.NewRecorder()
	komodoHandler.ServeHTTP(komodoRec, komodoReq)
	if komodoRec.Code != http.StatusMovedPermanently {
		komodoT.Fatalf("status = %d, want 301", komodoRec.Code)
	}
	komodoLocation, komodoErr := url.Parse(komodoRec.Header().Get("Location"))
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if komodoLocation.Scheme != "https" || komodoLocation.Host != "app.example.com" || komodoLocation.RequestURI() != "/login?next=%2Fhome" {
		komodoT.Fatalf("unexpected redirect target: %s", komodoLocation)
	}
}

func TestKomodoDashboardRequiresAuthentication(komodoT *testing.T) {
	komodoProxy := komodoNewHTTPProxy("example.com", tunnel.KomodoNewRegistry())
	komodoProxy.authToken = "secret"
	for _, komodoPath := range []string{"/", "/_komodo", "/_komodo/tunnels", "/logo.svg", "/dashboard.css", "/fonts/rubik-latin-wght-normal.woff2"} {
		komodoReq := httptest.NewRequest(http.MethodGet, "http://example.com"+komodoPath, nil)
		komodoReq.Host = "example.com"
		komodoRec := httptest.NewRecorder()
		komodoProxy.ServeHTTP(komodoRec, komodoReq)
		if komodoRec.Code != http.StatusUnauthorized {
			komodoT.Fatalf("%s without credentials: status = %d, want 401", komodoPath, komodoRec.Code)
		}
		if komodoRec.Header().Get("Access-Control-Allow-Origin") != "" {
			komodoT.Fatal("unauthenticated response enables CORS")
		}
	}

	komodoReq := httptest.NewRequest(http.MethodGet, "http://example.com/_komodo/tunnels", nil)
	komodoReq.Host = "example.com"
	komodoReq.Header.Set("Authorization", "Bearer wrong")
	komodoRec := httptest.NewRecorder()
	komodoProxy.ServeHTTP(komodoRec, komodoReq)
	if komodoRec.Code != http.StatusUnauthorized {
		komodoT.Fatalf("wrong token: status = %d, want 401", komodoRec.Code)
	}

	komodoReq = httptest.NewRequest(http.MethodOptions, "http://example.com/_komodo/tunnels", nil)
	komodoReq.Host = "example.com"
	komodoReq.Header.Set("Authorization", "Bearer secret")
	komodoRec = httptest.NewRecorder()
	komodoProxy.ServeHTTP(komodoRec, komodoReq)
	if komodoRec.Code != http.StatusMethodNotAllowed {
		komodoT.Fatalf("CORS preflight: status = %d, want 405", komodoRec.Code)
	}
}

func TestKomodoDashboardLocalDevelopmentRequiresLoopback(komodoT *testing.T) {
	komodoProxy := komodoNewHTTPProxy("localhost", tunnel.KomodoNewRegistry())
	komodoProxy.allowLocalDashboard = true
	for _, komodoTest := range []struct {
		remote string
		want   int
	}{
		{remote: "127.0.0.1:1234", want: http.StatusOK},
		{remote: "203.0.113.5:1234", want: http.StatusUnauthorized},
	} {
		komodoReq := httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
		komodoReq.Host = "localhost"
		komodoReq.RemoteAddr = komodoTest.remote
		komodoRec := httptest.NewRecorder()
		komodoProxy.ServeHTTP(komodoRec, komodoReq)
		if komodoRec.Code != komodoTest.want {
			komodoT.Fatalf("RemoteAddr %s: status = %d, want %d", komodoTest.remote, komodoRec.Code, komodoTest.want)
		}
	}
}

func komodoValidTestServerConfig() serverConfig {
	return serverConfig{
		controlAddr:      "127.0.0.1:7000",
		httpAddr:         "127.0.0.1:8080",
		httpsAddr:        "127.0.0.1:443",
		domain:           "localhost",
		controlTLSMode:   "plaintext",
		insecureMode:     komodoInsecureLoopback,
		maxConnsPerIP:    5,
		connRatePerMin:   30,
		maxControlConns:  10,
		maxHTTPConns:     10,
		maxTCPConns:      10,
		maxStreams:       10,
		maxStreamsGlobal: 10,
		handshakeTimeout: time.Second,
		shutdownTimeout:  time.Second,
		tcpListenHost:    "127.0.0.1",
	}
}

func TestKomodoServerConfigAuthenticationPolicy(komodoT *testing.T) {
	komodoCfg := komodoValidTestServerConfig()
	if komodoErr := komodoCfg.komodoValidate(); komodoErr != nil {
		komodoT.Fatalf("explicit loopback development rejected: %v", komodoErr)
	}

	komodoCfg.controlAddr = "0.0.0.0:7000"
	if komodoErr := komodoCfg.komodoValidate(); komodoErr == nil || !strings.Contains(komodoErr.Error(), "plaintext") {
		komodoT.Fatalf("public plaintext accepted: %v", komodoErr)
	}

	komodoCfg = komodoValidTestServerConfig()
	komodoCfg.domain = "example.com"
	komodoCfg.controlTLSMode = "tls"
	komodoCfg.controlTLSCert = "cert.pem"
	komodoCfg.controlTLSKey = "key.pem"
	komodoCfg.insecureMode = komodoInsecureNone
	if komodoErr := komodoCfg.komodoValidate(); komodoErr == nil || !strings.Contains(komodoErr.Error(), "KOMODO_AUTH_TOKEN") {
		komodoT.Fatalf("missing token accepted: %v", komodoErr)
	}
	komodoCfg.authToken = "secret"
	if komodoErr := komodoCfg.komodoValidate(); komodoErr != nil {
		komodoT.Fatalf("valid TLS configuration rejected: %v", komodoErr)
	}

	komodoCfg.controlTLSMode = "plaintext"
	komodoCfg.insecureMode = komodoInsecureProtected
	if komodoErr := komodoCfg.komodoValidate(); komodoErr != nil {
		komodoT.Fatalf("protected-network plaintext with token rejected: %v", komodoErr)
	}

	komodoCfg.controlTLSMode = "tls"
	komodoCfg.insecureMode = komodoInsecureNone
	komodoCfg.httpAddr = "0.0.0.0:8080"
	if komodoErr := komodoCfg.komodoValidate(); komodoErr == nil || !strings.Contains(komodoErr.Error(), "requires HTTPS") {
		komodoT.Fatalf("public plaintext dashboard accepted: %v", komodoErr)
	}
	komodoCfg.httpAddr = "127.0.0.1:8080"
	komodoCfg.domain = `example.com\"onclick=alert`
	if komodoErr := komodoCfg.komodoValidate(); komodoErr == nil {
		komodoT.Fatal("invalid domain syntax was accepted")
	}
}

func TestKomodoControlHandshakeDeadline(komodoT *testing.T) {
	komodoServer, komodoClient := net.Pipe()
	defer komodoClient.Close()
	komodoCfg := komodoValidTestServerConfig()
	komodoCfg.handshakeTimeout = 50 * time.Millisecond
	komodoDone := make(chan struct{})
	go func() {
		komodoHandleTunnel(komodoServer, komodoCfg, tunnel.KomodoNewRegistry(), nil)
		close(komodoDone)
	}()
	select {
	case <-komodoDone:
	case <-time.After(time.Second):
		komodoT.Fatal("handshake did not respect its deadline")
	}
}

func TestKomodoTCPTunnelListenerIsReadyBeforeOK(komodoT *testing.T) {
	komodoProbe, komodoErr := net.Listen("tcp", "127.0.0.1:0")
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoPort := komodoProbe.Addr().(*net.TCPAddr).Port
	_ = komodoProbe.Close()

	komodoControl, komodoErr := net.Listen("tcp", "127.0.0.1:0")
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoControl.Close()
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoAllocator := komodoNewTCPPortAllocator(komodoPort, komodoPort, 2)
	komodoCfg := komodoValidTestServerConfig()
	komodoCfg.domain = "example.com"
	komodoCfg.tcpEnabled = true
	komodoCfg.tcpPortStart = komodoPort
	komodoCfg.tcpPortEnd = komodoPort
	komodoCfg.handshakeTimeout = 2 * time.Second
	go func() {
		komodoConn, komodoErr := komodoControl.Accept()
		if komodoErr == nil {
			komodoHandleTunnel(komodoConn, komodoCfg, komodoRegistry, komodoAllocator)
		}
	}()

	komodoConn, komodoErr := net.DialTimeout("tcp", komodoControl.Addr().String(), time.Second)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoReader := bufio.NewReader(komodoConn)
	_, _ = fmt.Fprintf(komodoConn, "TCP 22\n")
	komodoLine, komodoErr := komodoReader.ReadString('\n')
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if !strings.HasPrefix(komodoLine, "OK ") {
		komodoT.Fatalf("handshake rejected: %s", komodoLine)
	}
	komodoYamuxConfig := yamux.DefaultConfig()
	komodoYamuxConfig.StreamOpenTimeout = time.Second
	komodoSession, komodoErr := yamux.Client(tunnel.KomodoNewBufConn(komodoConn, komodoReader), komodoYamuxConfig)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoSession.Close()
	go func() {
		for {
			komodoStream, komodoErr := komodoSession.Accept()
			if komodoErr != nil {
				return
			}
			_ = komodoStream.Close()
		}
	}()

	komodoPublic, komodoErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", komodoPort), 200*time.Millisecond)
	if komodoErr != nil {
		komodoT.Fatalf("public listener was not ready after OK: %v", komodoErr)
	}
	_ = komodoPublic.Close()
}

func TestKomodoLimitListenerRejectsAndReleases(komodoT *testing.T) {
	komodoRaw, komodoErr := net.Listen("tcp", "127.0.0.1:0")
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoLimiter := komodoNewConnectionLimiter(1)
	komodoListener := komodoNewLimitListener(komodoRaw, komodoLimiter)
	defer komodoListener.Close()

	komodoFirstClient, komodoErr := net.Dial("tcp", komodoRaw.Addr().String())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoFirstClient.Close()
	komodoFirstServer, komodoErr := komodoListener.Accept()
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}

	komodoSecondClient, komodoErr := net.Dial("tcp", komodoRaw.Addr().String())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoSecondClient.Close()
	komodoAcceptDone := make(chan error, 1)
	go func() {
		komodoConn, komodoErr := komodoListener.Accept()
		if komodoErr == nil {
			_ = komodoConn.Close()
		}
		komodoAcceptDone <- komodoErr
	}()
	_ = komodoSecondClient.SetReadDeadline(time.Now().Add(time.Second))
	komodoBuffer := make([]byte, 1)
	if _, komodoErr := komodoSecondClient.Read(komodoBuffer); komodoErr == nil {
		komodoT.Fatal("over-limit connection remained open")
	}
	if len(komodoLimiter.slots) != 1 {
		komodoT.Fatalf("limiter slot leaked after rejection: %d", len(komodoLimiter.slots))
	}
	_ = komodoFirstServer.Close()
	_ = komodoFirstServer.Close()
	if len(komodoLimiter.slots) != 0 {
		komodoT.Fatalf("limiter slot was not released exactly once: %d", len(komodoLimiter.slots))
	}
	_ = komodoRaw.Close()
	select {
	case <-komodoAcceptDone:
	case <-time.After(time.Second):
		komodoT.Fatal("Accept did not unblock on listener close")
	}
}

func TestKomodoRunServerGracefulShutdown(komodoT *testing.T) {
	komodoCfg := komodoValidTestServerConfig()
	komodoCfg.controlAddr = "127.0.0.1:0"
	komodoCfg.httpAddr = "127.0.0.1:0"
	komodoCtx, komodoCancel := context.WithCancel(context.Background())
	komodoDone := make(chan error, 1)
	go func() { komodoDone <- komodoRunServer(komodoCtx, komodoCfg) }()
	time.Sleep(50 * time.Millisecond)
	komodoCancel()
	select {
	case komodoErr := <-komodoDone:
		if komodoErr != nil {
			komodoT.Fatalf("graceful shutdown failed: %v", komodoErr)
		}
	case <-time.After(2 * time.Second):
		komodoT.Fatal("server did not stop within its shutdown deadline")
	}
}

func TestKomodoLoadServerConfigSecureDefaults(komodoT *testing.T) {
	komodoKeys := []string{
		"KOMODO_CONTROL_PORT", "KOMODO_HTTP_PORT", "KOMODO_HTTPS_PORT",
		"KOMODO_CONTROL_LISTEN_ADDR", "KOMODO_HTTP_LISTEN_ADDR", "KOMODO_HTTPS_LISTEN_ADDR",
		"KOMODO_CONTROL_LISTEN_HOST", "KOMODO_HTTP_LISTEN_HOST", "KOMODO_HTTPS_LISTEN_HOST",
		"KOMODO_DOMAIN", "KOMODO_CONTROL_TLS_MODE", "KOMODO_CONTROL_TLS_CERT", "KOMODO_CONTROL_TLS_KEY",
		"KOMODO_HTTPS_TLS_CERT", "KOMODO_HTTPS_TLS_KEY", "KOMODO_HTTPS", "KOMODO_AUTH_TOKEN",
		"KOMODO_INSECURE_MODE", "KOMODO_ACME_CACHE", "KOMODO_ACME_EMAIL",
		"KOMODO_PUBLIC_HTTP_PORT", "KOMODO_PUBLIC_HTTPS_PORT", "KOMODO_TCP_PORT_RANGE",
		"KOMODO_TCP_LISTEN_HOST", "KOMODO_MAX_CONNS_PER_IP", "KOMODO_CONN_RATE_PER_MIN",
		"KOMODO_MAX_CONTROL_CONNS", "KOMODO_MAX_PUBLIC_HTTP_CONNS", "KOMODO_MAX_PUBLIC_TCP_CONNS",
		"KOMODO_MAX_STREAMS", "KOMODO_MAX_STREAMS_PER_TUNNEL", "KOMODO_HANDSHAKE_TIMEOUT", "KOMODO_SHUTDOWN_TIMEOUT",
	}
	for _, komodoKey := range komodoKeys {
		komodoT.Setenv(komodoKey, "")
	}
	komodoCfg, komodoErr := komodoLoadServerConfig()
	if komodoErr == nil {
		komodoT.Fatal("default configuration started without an explicit local development policy")
	}
	if komodoCfg.controlAddr != "127.0.0.1:7000" || komodoCfg.httpAddr != "127.0.0.1:8080" {
		komodoT.Fatalf("listeners are not loopback by default: control=%s http=%s", komodoCfg.controlAddr, komodoCfg.httpAddr)
	}
	if komodoCfg.controlTLSMode != "tls" {
		komodoT.Fatalf("control TLS mode = %q, want tls", komodoCfg.controlTLSMode)
	}
	if komodoCfg.maxStreamsGlobal != 1024 {
		komodoT.Fatalf("global stream default = %d, want 1024", komodoCfg.maxStreamsGlobal)
	}
	komodoT.Setenv("KOMODO_INSECURE_MODE", "loopback")
	komodoT.Setenv("KOMODO_CONTROL_TLS_MODE", "plaintext")
	if _, komodoErr := komodoLoadServerConfig(); komodoErr != nil {
		komodoT.Fatalf("explicit local development configuration rejected: %v", komodoErr)
	}
}

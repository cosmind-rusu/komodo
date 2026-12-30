package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
)

type clientConfig struct {
	serverAddr       string
	authToken        string
	controlTLSMode   string
	tlsServerName    string
	tlsCAFile        string
	insecureMode     string
	handshakeTimeout time.Duration
}

func komodoLoadClientConfig(komodoServerAddr, komodoAuthToken string) (clientConfig, error) {
	komodoCfg := clientConfig{
		serverAddr:       komodoServerAddr,
		authToken:        komodoAuthToken,
		controlTLSMode:   strings.ToLower(komodoEnvOr("KOMODO_CONTROL_TLS_MODE", "tls")),
		tlsServerName:    strings.TrimSpace(os.Getenv("KOMODO_TLS_SERVER_NAME")),
		tlsCAFile:        os.Getenv("KOMODO_TLS_CA_FILE"),
		insecureMode:     strings.ToLower(strings.TrimSpace(os.Getenv("KOMODO_INSECURE_MODE"))),
		handshakeTimeout: 10 * time.Second,
	}
	var komodoErr error
	if komodoCfg.handshakeTimeout, komodoErr = komodoEnvClientDuration("KOMODO_HANDSHAKE_TIMEOUT", komodoCfg.handshakeTimeout); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	komodoHost, _, komodoErr := net.SplitHostPort(komodoCfg.serverAddr)
	if komodoErr != nil {
		return komodoCfg, fmt.Errorf("KOMODO_SERVER must be a host:port address: %w", komodoErr)
	}
	if !komodoValidClientPort(komodoCfg.serverAddr) {
		return komodoCfg, fmt.Errorf("KOMODO_SERVER must use a port between 1 and 65535")
	}
	if komodoCfg.controlTLSMode != "tls" && komodoCfg.controlTLSMode != "plaintext" {
		return komodoCfg, fmt.Errorf("KOMODO_CONTROL_TLS_MODE must be tls or plaintext")
	}
	if komodoCfg.tlsServerName == "" {
		komodoCfg.tlsServerName = strings.Trim(komodoHost, "[]")
	}
	if strings.ContainsAny(komodoCfg.tlsServerName, "/\\\r\n\t ") {
		return komodoCfg, fmt.Errorf("KOMODO_TLS_SERVER_NAME must be a DNS name or IP address")
	}
	if komodoCfg.insecureMode != "" && komodoCfg.insecureMode != "loopback" && komodoCfg.insecureMode != "protected" {
		return komodoCfg, fmt.Errorf("KOMODO_INSECURE_MODE must be empty, loopback, or protected")
	}
	if strings.ContainsAny(komodoCfg.authToken, " \t\r\n") {
		return komodoCfg, fmt.Errorf("KOMODO_AUTH_TOKEN cannot contain whitespace")
	}
	komodoLocal := komodoClientLoopbackHost(komodoHost)
	if komodoCfg.authToken == "" && !(komodoCfg.insecureMode == "loopback" && komodoLocal) {
		return komodoCfg, fmt.Errorf("KOMODO_AUTH_TOKEN is required unless connecting to explicit loopback development")
	}
	if komodoCfg.controlTLSMode == "plaintext" {
		switch {
		case komodoCfg.insecureMode == "protected":
		case komodoCfg.insecureMode == "loopback" && komodoLocal:
		default:
			return komodoCfg, fmt.Errorf("plaintext requires KOMODO_INSECURE_MODE=loopback for a local server or KOMODO_INSECURE_MODE=protected for a protected network")
		}
	}
	if komodoCfg.handshakeTimeout <= 0 {
		return komodoCfg, fmt.Errorf("KOMODO_HANDSHAKE_TIMEOUT must be greater than zero")
	}
	return komodoCfg, nil
}

func komodoValidClientPort(komodoAddr string) bool {
	_, komodoPort, komodoErr := net.SplitHostPort(komodoAddr)
	if komodoErr != nil {
		return false
	}
	komodoN, komodoErr := strconv.Atoi(komodoPort)
	return komodoErr == nil && komodoN >= 1 && komodoN <= 65535
}

func komodoClientLoopbackHost(komodoHost string) bool {
	komodoHost = strings.TrimSuffix(strings.ToLower(strings.Trim(komodoHost, "[]")), ".")
	if komodoHost == "localhost" || strings.HasSuffix(komodoHost, ".localhost") {
		return true
	}
	komodoIp := net.ParseIP(komodoHost)
	return komodoIp != nil && komodoIp.IsLoopback()
}

func (komodoCfg clientConfig) komodoTlsConfig() (*tls.Config, error) {
	komodoConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: komodoCfg.tlsServerName,
		NextProtos: []string{tunnel.KomodoControlALPN},
	}
	if komodoCfg.tlsCAFile != "" {
		komodoPem, komodoErr := os.ReadFile(komodoCfg.tlsCAFile)
		if komodoErr != nil {
			return nil, fmt.Errorf("read KOMODO_TLS_CA_FILE: %w", komodoErr)
		}
		komodoPool, komodoErr := x509.SystemCertPool()
		if komodoErr != nil || komodoPool == nil {
			komodoPool = x509.NewCertPool()
		}
		if !komodoPool.AppendCertsFromPEM(komodoPem) {
			return nil, fmt.Errorf("KOMODO_TLS_CA_FILE does not contain a valid PEM CA certificate")
		}
		komodoConfig.RootCAs = komodoPool
	}
	return komodoConfig, nil
}

func komodoDialControl(komodoCtx context.Context, komodoCfg clientConfig) (net.Conn, error) {
	komodoDialer := &net.Dialer{Timeout: 5 * time.Second}
	var komodoRaw net.Conn
	var komodoErr error
	for komodoAttempt := 1; komodoAttempt <= 5; komodoAttempt++ {
		komodoRaw, komodoErr = komodoDialer.DialContext(komodoCtx, "tcp", komodoCfg.serverAddr)
		if komodoErr == nil {
			break
		}
		if komodoAttempt == 5 {
			return nil, fmt.Errorf("cannot reach komodo-server at %s: %w", komodoCfg.serverAddr, komodoErr)
		}
		fmt.Printf("  Connecting... (attempt %d/5)\n", komodoAttempt)
		komodoTimer := time.NewTimer(2 * time.Second)
		select {
		case <-komodoCtx.Done():
			komodoTimer.Stop()
			return nil, komodoCtx.Err()
		case <-komodoTimer.C:
		}
	}
	if komodoDeadline, komodoOk := komodoCtx.Deadline(); komodoOk {
		_ = komodoRaw.SetDeadline(komodoDeadline)
	}
	if komodoCfg.controlTLSMode == "plaintext" {
		return komodoRaw, nil
	}
	komodoTlsConfig, komodoErr := komodoCfg.komodoTlsConfig()
	if komodoErr != nil {
		_ = komodoRaw.Close()
		return nil, komodoErr
	}
	komodoConn := tls.Client(komodoRaw, komodoTlsConfig)
	if komodoErr := komodoConn.HandshakeContext(komodoCtx); komodoErr != nil {
		_ = komodoRaw.Close()
		return nil, fmt.Errorf("TLS handshake failed: %w", komodoErr)
	}
	return komodoConn, nil
}

func komodoEnvClientDuration(komodoKey string, komodoFallback time.Duration) (time.Duration, error) {
	komodoValue := strings.TrimSpace(os.Getenv(komodoKey))
	if komodoValue == "" {
		return komodoFallback, nil
	}
	komodoD, komodoErr := time.ParseDuration(komodoValue)
	if komodoErr != nil {
		return 0, fmt.Errorf("%s must be a duration: %w", komodoKey, komodoErr)
	}
	return komodoD, nil
}

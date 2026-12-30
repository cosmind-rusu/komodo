package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
)

const (
	komodoInsecureNone      = ""
	komodoInsecureLoopback  = "loopback"
	komodoInsecureProtected = "protected"
)

type serverConfig struct {
	controlAddr       string
	httpAddr          string
	httpsAddr         string
	controlPort       string
	httpPort          string
	httpsPort         string
	domain            string
	controlTLSMode    string
	controlTLSCert    string
	controlTLSKey     string
	httpsTLSCert      string
	httpsTLSKey       string
	httpsEnabled      bool
	acmeCacheDir      string
	acmeEmail         string
	publicHTTPPort    string
	publicTLSPort     string
	authToken         string
	insecureMode      string
	maxConnsPerIP     int
	connRatePerMin    int
	maxControlConns   int
	maxHTTPConns      int
	maxTCPConns       int
	maxStreams        int
	maxStreamsGlobal  int
	globalStreamLimit *tunnel.StreamLimiter
	handshakeTimeout  time.Duration
	shutdownTimeout   time.Duration
	tcpEnabled        bool
	tcpListenHost     string
	tcpPortStart      int
	tcpPortEnd        int
}

func komodoLoadServerConfig() (serverConfig, error) {
	komodoControlPort := komodoEnvOr("KOMODO_CONTROL_PORT", "7000")
	komodoHttpPort := komodoEnvOr("KOMODO_HTTP_PORT", "8080")
	komodoHttpsPort := komodoEnvOr("KOMODO_HTTPS_PORT", "443")
	komodoCfg := serverConfig{
		controlAddr:      komodoListenAddress("KOMODO_CONTROL_LISTEN_ADDR", "KOMODO_CONTROL_LISTEN_HOST", komodoControlPort),
		httpAddr:         komodoListenAddress("KOMODO_HTTP_LISTEN_ADDR", "KOMODO_HTTP_LISTEN_HOST", komodoHttpPort),
		httpsAddr:        komodoListenAddress("KOMODO_HTTPS_LISTEN_ADDR", "KOMODO_HTTPS_LISTEN_HOST", komodoHttpsPort),
		controlPort:      komodoControlPort,
		httpPort:         komodoHttpPort,
		httpsPort:        komodoHttpsPort,
		domain:           komodoNormalizeDomain(komodoEnvOr("KOMODO_DOMAIN", "localhost")),
		controlTLSMode:   strings.ToLower(komodoEnvOr("KOMODO_CONTROL_TLS_MODE", "tls")),
		controlTLSCert:   os.Getenv("KOMODO_CONTROL_TLS_CERT"),
		controlTLSKey:    os.Getenv("KOMODO_CONTROL_TLS_KEY"),
		httpsTLSCert:     os.Getenv("KOMODO_HTTPS_TLS_CERT"),
		httpsTLSKey:      os.Getenv("KOMODO_HTTPS_TLS_KEY"),
		acmeCacheDir:     komodoEnvOr("KOMODO_ACME_CACHE", "certs"),
		acmeEmail:        os.Getenv("KOMODO_ACME_EMAIL"),
		publicHTTPPort:   os.Getenv("KOMODO_PUBLIC_HTTP_PORT"),
		publicTLSPort:    os.Getenv("KOMODO_PUBLIC_HTTPS_PORT"),
		authToken:        os.Getenv("KOMODO_AUTH_TOKEN"),
		insecureMode:     strings.ToLower(strings.TrimSpace(os.Getenv("KOMODO_INSECURE_MODE"))),
		handshakeTimeout: 10 * time.Second,
		shutdownTimeout:  5 * time.Second,
		tcpListenHost:    komodoEnvOr("KOMODO_TCP_LISTEN_HOST", "127.0.0.1"),
	}

	var komodoErr error
	if komodoCfg.httpsEnabled, komodoErr = komodoEnvBoolStrict("KOMODO_HTTPS", false); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.maxConnsPerIP, komodoErr = komodoEnvIntStrict("KOMODO_MAX_CONNS_PER_IP", 5); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.connRatePerMin, komodoErr = komodoEnvIntStrict("KOMODO_CONN_RATE_PER_MIN", 30); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.maxControlConns, komodoErr = komodoEnvIntStrict("KOMODO_MAX_CONTROL_CONNS", 100); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.maxHTTPConns, komodoErr = komodoEnvIntStrict("KOMODO_MAX_PUBLIC_HTTP_CONNS", 1000); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.maxTCPConns, komodoErr = komodoEnvIntStrict("KOMODO_MAX_PUBLIC_TCP_CONNS", 1000); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.maxStreams, komodoErr = komodoEnvIntStrict("KOMODO_MAX_STREAMS_PER_TUNNEL", 256); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.maxStreamsGlobal, komodoErr = komodoEnvIntStrict("KOMODO_MAX_STREAMS", 1024); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.handshakeTimeout, komodoErr = komodoEnvDurationStrict("KOMODO_HANDSHAKE_TIMEOUT", komodoCfg.handshakeTimeout); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoCfg.shutdownTimeout, komodoErr = komodoEnvDurationStrict("KOMODO_SHUTDOWN_TIMEOUT", komodoCfg.shutdownTimeout); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	if komodoTcpRange := strings.TrimSpace(os.Getenv("KOMODO_TCP_PORT_RANGE")); komodoTcpRange != "" {
		komodoCfg.tcpEnabled = true
		komodoCfg.tcpPortStart, komodoCfg.tcpPortEnd, komodoErr = komodoParseTCPRange(komodoTcpRange)
		if komodoErr != nil {
			return komodoCfg, komodoErr
		}
	}
	if komodoErr := komodoCfg.komodoValidate(); komodoErr != nil {
		return komodoCfg, komodoErr
	}
	return komodoCfg, nil
}

func komodoListenAddress(komodoAddrKey, komodoHostKey, komodoPort string) string {
	if komodoAddr := strings.TrimSpace(os.Getenv(komodoAddrKey)); komodoAddr != "" {
		return komodoAddr
	}
	return net.JoinHostPort(komodoEnvOr(komodoHostKey, "127.0.0.1"), komodoPort)
}

func komodoParseTCPRange(komodoValue string) (int, int, error) {
	komodoParts := strings.Split(komodoValue, "-")
	if len(komodoParts) != 2 {
		return 0, 0, fmt.Errorf("KOMODO_TCP_PORT_RANGE must have the form START-END")
	}
	komodoStart, komodoErr := strconv.Atoi(strings.TrimSpace(komodoParts[0]))
	if komodoErr != nil {
		return 0, 0, fmt.Errorf("KOMODO_TCP_PORT_RANGE start is invalid: %w", komodoErr)
	}
	komodoEnd, komodoErr := strconv.Atoi(strings.TrimSpace(komodoParts[1]))
	if komodoErr != nil {
		return 0, 0, fmt.Errorf("KOMODO_TCP_PORT_RANGE end is invalid: %w", komodoErr)
	}
	if komodoStart < 1 || komodoEnd > 65535 || komodoEnd < komodoStart {
		return 0, 0, fmt.Errorf("KOMODO_TCP_PORT_RANGE must be within 1-65535 and END must be >= START")
	}
	return komodoStart, komodoEnd, nil
}

func (komodoCfg serverConfig) komodoValidate() error {
	for komodoName, komodoAddr := range map[string]string{
		"KOMODO_CONTROL_LISTEN_ADDR": komodoCfg.controlAddr,
		"KOMODO_HTTP_LISTEN_ADDR":    komodoCfg.httpAddr,
	} {
		if komodoErr := komodoValidateListenAddress(komodoName, komodoAddr); komodoErr != nil {
			return komodoErr
		}
	}
	if komodoCfg.httpsEnabled {
		if komodoErr := komodoValidateListenAddress("KOMODO_HTTPS_LISTEN_ADDR", komodoCfg.httpsAddr); komodoErr != nil {
			return komodoErr
		}
	}
	if !komodoValidDomainName(komodoCfg.domain) {
		return fmt.Errorf("KOMODO_DOMAIN must be a valid hostname without scheme, port, or path")
	}
	if komodoCfg.controlTLSMode != "tls" && komodoCfg.controlTLSMode != "plaintext" {
		return fmt.Errorf("KOMODO_CONTROL_TLS_MODE must be tls or plaintext")
	}
	if (komodoCfg.controlTLSCert == "") != (komodoCfg.controlTLSKey == "") {
		return fmt.Errorf("KOMODO_CONTROL_TLS_CERT and KOMODO_CONTROL_TLS_KEY must be configured together")
	}
	if (komodoCfg.httpsTLSCert == "") != (komodoCfg.httpsTLSKey == "") {
		return fmt.Errorf("KOMODO_HTTPS_TLS_CERT and KOMODO_HTTPS_TLS_KEY must be configured together")
	}
	if !komodoCfg.httpsEnabled && komodoCfg.httpsTLSCert != "" {
		return fmt.Errorf("KOMODO_HTTPS_TLS_CERT requires KOMODO_HTTPS=true")
	}
	if komodoCfg.insecureMode != komodoInsecureNone && komodoCfg.insecureMode != komodoInsecureLoopback && komodoCfg.insecureMode != komodoInsecureProtected {
		return fmt.Errorf("KOMODO_INSECURE_MODE must be empty, loopback, or protected")
	}
	komodoControlLocal := komodoIsLoopbackHost(komodoAddressHost(komodoCfg.controlAddr))
	if komodoCfg.controlTLSMode == "plaintext" {
		switch {
		case komodoCfg.insecureMode == komodoInsecureProtected:
		case komodoCfg.insecureMode == komodoInsecureLoopback && komodoControlLocal:
		default:
			return fmt.Errorf("plaintext control requires KOMODO_INSECURE_MODE=loopback on loopback or KOMODO_INSECURE_MODE=protected on a protected network")
		}
	}
	if komodoCfg.controlTLSMode == "tls" && komodoCfg.controlTLSCert == "" && (!komodoCfg.httpsEnabled || komodoCfg.httpsTLSCert != "") {
		return fmt.Errorf("TLS control requires KOMODO_CONTROL_TLS_CERT/KOMODO_CONTROL_TLS_KEY or HTTPS with ACME enabled")
	}
	komodoAllLocal := komodoControlLocal && komodoIsLoopbackHost(komodoAddressHost(komodoCfg.httpAddr))
	if komodoCfg.httpsEnabled {
		komodoAllLocal = komodoAllLocal && komodoIsLoopbackHost(komodoAddressHost(komodoCfg.httpsAddr))
	}
	if komodoCfg.tcpEnabled {
		komodoAllLocal = komodoAllLocal && komodoIsLoopbackHost(komodoCfg.tcpListenHost)
	}
	if komodoCfg.authToken == "" && !(komodoCfg.insecureMode == komodoInsecureLoopback && komodoAllLocal) {
		return fmt.Errorf("KOMODO_AUTH_TOKEN is required outside explicit loopback development")
	}
	if strings.ContainsAny(komodoCfg.authToken, " \t\r\n") {
		return fmt.Errorf("KOMODO_AUTH_TOKEN cannot contain whitespace")
	}
	if !komodoAllLocal && (komodoCfg.domain == "localhost" || net.ParseIP(komodoCfg.domain) != nil && net.ParseIP(komodoCfg.domain).IsLoopback()) {
		return fmt.Errorf("KOMODO_DOMAIN must be a public hostname when a listener is not loopback")
	}
	if komodoCfg.httpsEnabled && komodoCfg.httpsTLSCert == "" && (komodoIsLoopbackHost(komodoCfg.domain) || net.ParseIP(komodoCfg.domain) != nil) {
		return fmt.Errorf("HTTPS ACME requires a non-loopback DNS name in KOMODO_DOMAIN")
	}
	if !komodoCfg.httpsEnabled && !komodoIsLoopbackHost(komodoAddressHost(komodoCfg.httpAddr)) && komodoCfg.insecureMode != komodoInsecureProtected {
		return fmt.Errorf("a non-loopback HTTP listener requires HTTPS or KOMODO_INSECURE_MODE=protected")
	}
	for komodoName, komodoValue := range map[string]int{
		"KOMODO_MAX_CONNS_PER_IP":       komodoCfg.maxConnsPerIP,
		"KOMODO_CONN_RATE_PER_MIN":      komodoCfg.connRatePerMin,
		"KOMODO_MAX_CONTROL_CONNS":      komodoCfg.maxControlConns,
		"KOMODO_MAX_PUBLIC_HTTP_CONNS":  komodoCfg.maxHTTPConns,
		"KOMODO_MAX_PUBLIC_TCP_CONNS":   komodoCfg.maxTCPConns,
		"KOMODO_MAX_STREAMS_PER_TUNNEL": komodoCfg.maxStreams,
		"KOMODO_MAX_STREAMS":            komodoCfg.maxStreamsGlobal,
	} {
		if komodoValue <= 0 {
			return fmt.Errorf("%s must be greater than zero", komodoName)
		}
	}
	if komodoCfg.handshakeTimeout <= 0 || komodoCfg.shutdownTimeout <= 0 {
		return fmt.Errorf("handshake and shutdown timeouts must be greater than zero")
	}
	for komodoName, komodoValue := range map[string]string{
		"KOMODO_PUBLIC_HTTP_PORT":  komodoCfg.publicHTTPPort,
		"KOMODO_PUBLIC_HTTPS_PORT": komodoCfg.publicTLSPort,
	} {
		if komodoValue != "" && !komodoValidPort(komodoValue) {
			return fmt.Errorf("%s must be a port between 1 and 65535", komodoName)
		}
	}
	return nil
}

func komodoNormalizeDomain(komodoDomain string) string {
	return strings.TrimSuffix(strings.ToLower(komodoDomain), ".")
}

func komodoValidDomainName(komodoDomain string) bool {
	if komodoDomain == "" || len(komodoDomain) > 253 || net.ParseIP(komodoDomain) != nil {
		return false
	}
	for _, komodoLabel := range strings.Split(komodoDomain, ".") {
		if len(komodoLabel) == 0 || len(komodoLabel) > 63 || komodoLabel[0] == '-' || komodoLabel[len(komodoLabel)-1] == '-' {
			return false
		}
		for _, komodoChar := range komodoLabel {
			if (komodoChar < 'a' || komodoChar > 'z') && (komodoChar < '0' || komodoChar > '9') && komodoChar != '-' {
				return false
			}
		}
	}
	return true
}

func komodoValidateListenAddress(komodoName, komodoAddr string) error {
	komodoHost, komodoPort, komodoErr := net.SplitHostPort(komodoAddr)
	if komodoErr != nil {
		return fmt.Errorf("%s must be a host:port address: %w", komodoName, komodoErr)
	}
	_ = komodoHost
	if !komodoValidPort(komodoPort) {
		return fmt.Errorf("%s must use a port between 1 and 65535", komodoName)
	}
	return nil
}

func komodoValidPort(komodoPort string) bool {
	komodoN, komodoErr := strconv.Atoi(komodoPort)
	return komodoErr == nil && komodoN >= 1 && komodoN <= 65535
}

func komodoAddressHost(komodoAddr string) string {
	komodoHost, _, komodoErr := net.SplitHostPort(komodoAddr)
	if komodoErr != nil {
		return ""
	}
	return strings.Trim(komodoHost, "[]")
}

func komodoIsLoopbackHost(komodoHost string) bool {
	komodoHost = strings.TrimSuffix(strings.ToLower(strings.Trim(komodoHost, "[]")), ".")
	if komodoHost == "localhost" || strings.HasSuffix(komodoHost, ".localhost") {
		return true
	}
	komodoIp := net.ParseIP(komodoHost)
	return komodoIp != nil && komodoIp.IsLoopback()
}

func komodoEnvBoolStrict(komodoKey string, komodoFallback bool) (bool, error) {
	komodoValue := strings.ToLower(strings.TrimSpace(os.Getenv(komodoKey)))
	if komodoValue == "" {
		return komodoFallback, nil
	}
	switch komodoValue {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", komodoKey)
	}
}

func komodoEnvIntStrict(komodoKey string, komodoFallback int) (int, error) {
	komodoValue := strings.TrimSpace(os.Getenv(komodoKey))
	if komodoValue == "" {
		return komodoFallback, nil
	}
	komodoN, komodoErr := strconv.Atoi(komodoValue)
	if komodoErr != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", komodoKey, komodoErr)
	}
	return komodoN, nil
}

func komodoEnvDurationStrict(komodoKey string, komodoFallback time.Duration) (time.Duration, error) {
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

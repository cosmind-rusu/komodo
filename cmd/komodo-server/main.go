package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cosmind-rusu/komodo/internal/logger"
	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/cosmind-rusu/komodo/internal/wizard"
	"github.com/hashicorp/yamux"
)

var (
	komodoVersion = "dev"
	komodoCommit  = "none"
	komodoDate    = "unknown"
)

func main() {
	komodoShowHelp := flag.Bool("h", false, "Mostrar ayuda")
	komodoShowVersion := flag.Bool("v", false, "Mostrar versión")
	komodoSetupMode := flag.Bool("setup", false, "Ejecutar wizard de configuración")
	flag.Parse()

	if *komodoShowHelp {
		komodoPrintServerHelp()
		return
	}
	if *komodoShowVersion {
		fmt.Println("komodo-server " + komodoVersion)
		return
	}

	wizard.KomodoLoadServerEnvFile()
	komodoNeedsSetup := *komodoSetupMode || (os.Getenv("KOMODO_DOMAIN") == "" && komodoIsInteractive())
	if komodoNeedsSetup {
		komodoWizCfg, komodoErr := wizard.KomodoRunServerWizard()
		if komodoErr != nil {
			fmt.Fprintf(os.Stderr, "\nError: %v\n", komodoErr)
			os.Exit(1)
		}
		komodoApplyServerWizardConfig(komodoWizCfg)
		fmt.Println()
	}

	komodoCfg, komodoErr := komodoLoadServerConfig()
	if komodoErr != nil {
		logger.KomodoError("invalid configuration: %v", komodoErr)
		os.Exit(1)
	}
	komodoCtx, komodoStop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer komodoStop()
	if komodoErr := komodoRunServer(komodoCtx, komodoCfg); komodoErr != nil {
		logger.KomodoError("server stopped: %v", komodoErr)
		os.Exit(1)
	}
	logger.KomodoInfo("goodbye")
}

func komodoApplyServerWizardConfig(komodoCfg *wizard.ServerConfig) {
	komodoSetEnv := func(komodoKey, komodoValue string) {
		if komodoValue != "" {
			_ = os.Setenv(komodoKey, komodoValue)
		}
	}
	komodoSetEnv("KOMODO_DOMAIN", komodoCfg.Domain)
	komodoSetEnv("KOMODO_AUTH_TOKEN", komodoCfg.AuthToken)
	komodoSetEnv("KOMODO_CONTROL_PORT", komodoCfg.ControlPort)
	komodoSetEnv("KOMODO_HTTP_PORT", komodoCfg.HTTPPort)
	komodoSetEnv("KOMODO_CONTROL_LISTEN_ADDR", komodoCfg.ControlListenAddr)
	komodoSetEnv("KOMODO_HTTP_LISTEN_ADDR", komodoCfg.HTTPListenAddr)
	komodoSetEnv("KOMODO_HTTPS_LISTEN_ADDR", komodoCfg.HTTPSListenAddr)
	komodoSetEnv("KOMODO_CONTROL_TLS_MODE", komodoCfg.ControlTLSMode)
	komodoSetEnv("KOMODO_CONTROL_TLS_CERT", komodoCfg.ControlTLSCert)
	komodoSetEnv("KOMODO_CONTROL_TLS_KEY", komodoCfg.ControlTLSKey)
	komodoSetEnv("KOMODO_HTTPS_TLS_CERT", komodoCfg.HTTPSTLSCert)
	komodoSetEnv("KOMODO_HTTPS_TLS_KEY", komodoCfg.HTTPSTLSKey)
	komodoSetEnv("KOMODO_INSECURE_MODE", komodoCfg.InsecureMode)
	komodoSetEnv("KOMODO_MAX_CONNS_PER_IP", komodoCfg.MaxConnsPerIP)
	_ = os.Setenv("KOMODO_HTTPS", strconv.FormatBool(komodoCfg.HTTPSEnabled))
	if komodoCfg.HTTPSEnabled {
		komodoSetEnv("KOMODO_HTTPS_PORT", komodoCfg.HTTPSPort)
		komodoSetEnv("KOMODO_ACME_EMAIL", komodoCfg.ACMEEmail)
	}
}

func komodoPrintServerHelp() {
	fmt.Println(`komodo-server - Komodo Tunnel · Servidor HTTP y TCP

Uso:
  komodo-server              Inicia el servidor (wizard si no hay config)
  komodo-server --setup      Forzar wizard de configuración
  komodo-server -h           Mostrar esta ayuda

Variables de entorno:
  KOMODO_DOMAIN                    Dominio base (default: localhost)
  KOMODO_AUTH_TOKEN                Token obligatorio fuera de desarrollo loopback explícito
  KOMODO_CONTROL_LISTEN_ADDR       Dirección de control (default: 127.0.0.1:7000)
  KOMODO_HTTP_LISTEN_ADDR          Dirección HTTP (default: 127.0.0.1:8080)
  KOMODO_HTTPS_LISTEN_ADDR         Dirección HTTPS (default: 127.0.0.1:443)
  KOMODO_CONTROL_TLS_MODE          tls (default) o plaintext explícito
  KOMODO_CONTROL_TLS_CERT/KEY      Certificado firmado del canal de control
  KOMODO_HTTPS_TLS_CERT/KEY        Certificado HTTPS alternativo a ACME
  KOMODO_HTTPS                     Activa HTTPS; usa ACME si no hay certificado
  KOMODO_ACME_EMAIL/CACHE          Contacto y caché de certificados
  KOMODO_INSECURE_MODE             loopback o protected; vacío es el modo seguro
  KOMODO_MAX_CONTROL_CONNS         Conexiones de control globales (default: 100)
  KOMODO_MAX_PUBLIC_HTTP_CONNS     Conexiones HTTP/HTTPS globales (default: 1000)
  KOMODO_MAX_PUBLIC_TCP_CONNS      Conexiones TCP públicas globales (default: 1000)
  KOMODO_MAX_STREAMS               Streams globales del proceso (default: 1024)
  KOMODO_MAX_STREAMS_PER_TUNNEL    Streams abiertos por túnel (default: 256)
  KOMODO_MAX_CONNS_PER_IP          Túneles concurrentes por IP (default: 5)
  KOMODO_CONN_RATE_PER_MIN         Intentos por IP y minuto (default: 30)
  KOMODO_TCP_PORT_RANGE            Rango TCP opcional, por ejemplo 20000-20099
  KOMODO_HANDSHAKE_TIMEOUT         Deadline TLS y handshake (default: 10s)
  KOMODO_SHUTDOWN_TIMEOUT          Apagado ordenado (default: 5s)

El wizard guarda server.json y client.json por separado en el perfil de usuario.`)
}

func komodoIsInteractive() bool {
	komodoFi, komodoErr := os.Stdin.Stat()
	if komodoErr != nil {
		return false
	}
	return komodoFi.Mode()&os.ModeCharDevice != 0
}

// ipRateLimiter controla el número de conexiones activas por IP
type ipRateLimiter struct {
	mu       sync.Mutex
	conns    map[string]int
	maxConns int
}

func komodoNewIPRateLimiter(komodoMaxConns int) *ipRateLimiter {
	return &ipRateLimiter{
		conns:    make(map[string]int),
		maxConns: komodoMaxConns,
	}
}

func (komodoR *ipRateLimiter) komodoAcquire(komodoIp string) bool {
	komodoR.mu.Lock()
	defer komodoR.mu.Unlock()
	if komodoR.conns[komodoIp] >= komodoR.maxConns {
		return false
	}
	komodoR.conns[komodoIp]++
	return true
}

// connRateAttemptLimiter limita cuántos *intentos* de conexión nuevos acepta
// por IP en una ventana de tiempo, independientemente de cuántas estén
// activas a la vez. ipRateLimiter (arriba) sólo limita conexiones
// concurrentes, así que no frena a un cliente que abre y cierra conexiones
// rápidamente en ráfaga.
type connRateAttemptLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	limit    int
	window   time.Duration
}

func komodoNewConnRateAttemptLimiter(komodoLimit int, komodoWindow time.Duration) *connRateAttemptLimiter {
	return &connRateAttemptLimiter{
		attempts: make(map[string][]time.Time),
		limit:    komodoLimit,
		window:   komodoWindow,
	}
}

func (komodoR *connRateAttemptLimiter) komodoAllow(komodoIp string) bool {
	komodoR.mu.Lock()
	defer komodoR.mu.Unlock()

	komodoNow := time.Now()
	komodoCutoff := komodoNow.Add(-komodoR.window)

	komodoKept := komodoR.attempts[komodoIp][:0]
	for _, komodoT := range komodoR.attempts[komodoIp] {
		if komodoT.After(komodoCutoff) {
			komodoKept = append(komodoKept, komodoT)
		}
	}
	if len(komodoKept) >= komodoR.limit {
		komodoR.attempts[komodoIp] = komodoKept
		return false
	}
	komodoR.attempts[komodoIp] = append(komodoKept, komodoNow)
	return true
}

// komodoSweep elimina IPs sin intentos recientes para no crecer sin límite en
// despliegues de larga duración con muchas IPs distintas.
func (komodoR *connRateAttemptLimiter) komodoSweep() {
	komodoR.mu.Lock()
	defer komodoR.mu.Unlock()
	komodoCutoff := time.Now().Add(-komodoR.window)
	for komodoIp, komodoTimes := range komodoR.attempts {
		if len(komodoTimes) == 0 || komodoTimes[len(komodoTimes)-1].Before(komodoCutoff) {
			delete(komodoR.attempts, komodoIp)
		}
	}
}

// tcpPortAllocator reserves the actual public listener, eliminating the gap
// between port selection and Listen where another process could take the port.
type tcpPortAllocator struct {
	mu       sync.Mutex
	start    int
	end      int
	assigned map[string]int
	inUse    map[int]string
	limiter  *connectionLimiter
}

func komodoNewTCPPortAllocator(komodoStart, komodoEnd int, komodoMaxConns ...int) *tcpPortAllocator {
	komodoMaxPublicTCP := 1000
	if len(komodoMaxConns) == 1 {
		komodoMaxPublicTCP = komodoMaxConns[0]
	}
	return &tcpPortAllocator{
		start:    komodoStart,
		end:      komodoEnd,
		assigned: make(map[string]int),
		inUse:    make(map[int]string),
		limiter:  komodoNewConnectionLimiter(komodoMaxPublicTCP),
	}
}

func (komodoA *tcpPortAllocator) komodoAllocateListener(komodoId, komodoHost string) (int, net.Listener, bool) {
	komodoA.mu.Lock()
	defer komodoA.mu.Unlock()
	if _, komodoOk := komodoA.assigned[komodoId]; komodoOk {
		return 0, nil, false
	}
	for komodoPort := komodoA.start; komodoPort <= komodoA.end; komodoPort++ {
		if _, komodoUsed := komodoA.inUse[komodoPort]; komodoUsed {
			continue
		}
		komodoListener, komodoErr := net.Listen("tcp", net.JoinHostPort(komodoHost, strconv.Itoa(komodoPort)))
		if komodoErr != nil {
			continue
		}
		komodoA.assigned[komodoId] = komodoPort
		komodoA.inUse[komodoPort] = komodoId
		return komodoPort, komodoListener, true
	}
	return 0, nil, false
}

func (komodoA *tcpPortAllocator) komodoRelease(komodoId string) {
	komodoA.mu.Lock()
	defer komodoA.mu.Unlock()
	if komodoP, komodoOk := komodoA.assigned[komodoId]; komodoOk {
		delete(komodoA.inUse, komodoP)
		delete(komodoA.assigned, komodoId)
	}
}

func (komodoR *ipRateLimiter) komodoRelease(komodoIp string) {
	komodoR.mu.Lock()
	defer komodoR.mu.Unlock()
	if komodoR.conns[komodoIp] > 0 {
		komodoR.conns[komodoIp]--
	}
	if komodoR.conns[komodoIp] == 0 {
		delete(komodoR.conns, komodoIp)
	}
}

// komodoStartControl accepts control connections until its listener is closed.
func komodoStartControl(komodoLn net.Listener, komodoCfg serverConfig, komodoTlsConfig *tls.Config, komodoRegistry *tunnel.Registry, komodoRateLimiter *ipRateLimiter, komodoConnRateLimiter *connRateAttemptLimiter, komodoTcpAllocator *tcpPortAllocator, komodoTracked *trackedConnections, komodoWg *sync.WaitGroup) {
	defer komodoLn.Close()

	komodoAuthStatus := "enabled"
	if komodoCfg.authToken == "" {
		komodoAuthStatus = "explicit-loopback-development"
	}
	logger.KomodoInfo("komodo-server ready | control %s (%s) | http %s | domain %s | auth %s", komodoLn.Addr(), komodoCfg.controlTLSMode, komodoCfg.httpAddr, komodoCfg.domain, komodoAuthStatus)
	if komodoCfg.httpsEnabled {
		logger.KomodoInfo("https listener %s | acme cache %s", komodoCfg.httpsAddr, komodoCfg.acmeCacheDir)
	}
	if komodoCfg.tcpEnabled {
		logger.KomodoInfo("tcp tunnel range %s:%d-%d", komodoCfg.tcpListenHost, komodoCfg.tcpPortStart, komodoCfg.tcpPortEnd)
	}

	for {
		komodoConn, komodoErr := komodoLn.Accept()
		if komodoErr != nil {
			if errors.Is(komodoErr, net.ErrClosed) {
				return
			}
			logger.KomodoError("accept control: %v", komodoErr)
			return
		}
		if !komodoTracked.komodoAdd(komodoConn) {
			_ = komodoConn.Close()
			return
		}
		komodoIp := komodoExtractIP(komodoConn.RemoteAddr().String())
		if !komodoConnRateLimiter.komodoAllow(komodoIp) {
			logger.KomodoError("connection rate limit exceeded for IP %s", komodoIp)
			_ = komodoConn.Close()
			komodoTracked.komodoRemove(komodoConn)
			continue
		}
		if !komodoRateLimiter.komodoAcquire(komodoIp) {
			logger.KomodoError("per-IP control limit exceeded for IP %s", komodoIp)
			_ = komodoConn.Close()
			komodoTracked.komodoRemove(komodoConn)
			continue
		}

		komodoWg.Add(1)
		go func(komodoC net.Conn, komodoClientIP string) {
			defer komodoWg.Done()
			defer komodoRateLimiter.komodoRelease(komodoClientIP)
			defer komodoTracked.komodoRemove(komodoC)
			komodoHandleTunnelWithTLS(komodoC, komodoCfg, komodoTlsConfig, komodoRegistry, komodoTcpAllocator)
		}(komodoConn, komodoIp)
	}
}

func komodoExtractIP(komodoAddr string) string {
	komodoHost, _, komodoErr := net.SplitHostPort(komodoAddr)
	if komodoErr != nil {
		return komodoAddr
	}
	return komodoHost
}

func komodoHandleTunnel(komodoConn net.Conn, komodoCfg serverConfig, komodoRegistry *tunnel.Registry, komodoTcpAllocator *tcpPortAllocator) {
	komodoHandleTunnelWithTLS(komodoConn, komodoCfg, nil, komodoRegistry, komodoTcpAllocator)
}

// komodoHandleTunnelWithTLS completes TLS, authentication and protocol negotiation
// under one deadline before clearing it for long-lived yamux traffic.
func komodoHandleTunnelWithTLS(komodoConn net.Conn, komodoCfg serverConfig, komodoTlsConfig *tls.Config, komodoRegistry *tunnel.Registry, komodoTcpAllocator *tcpPortAllocator) {
	defer komodoConn.Close()
	komodoTimeout := komodoCfg.handshakeTimeout
	if komodoTimeout <= 0 {
		komodoTimeout = 10 * time.Second
	}
	_ = komodoConn.SetDeadline(time.Now().Add(komodoTimeout))
	komodoRemoteAddr := komodoConn.RemoteAddr()
	if komodoTlsConfig != nil {
		komodoTlsConn := tls.Server(komodoConn, komodoTlsConfig)
		komodoCtx, komodoCancel := context.WithTimeout(context.Background(), komodoTimeout)
		komodoErr := komodoTlsConn.HandshakeContext(komodoCtx)
		komodoCancel()
		if komodoErr != nil {
			logger.KomodoError("TLS handshake from %s: %v", komodoRemoteAddr, komodoErr)
			return
		}
		komodoConn = komodoTlsConn
	}

	komodoLimitedReader := io.LimitReader(komodoConn, 1024)
	komodoBufReader := bufio.NewReader(komodoLimitedReader)
	komodoLine, komodoErr := komodoBufReader.ReadString('\n')
	if komodoErr != nil {
		logger.KomodoError("handshake from %s: %v", komodoRemoteAddr, komodoErr)
		return
	}

	komodoParts := strings.Fields(strings.TrimSpace(komodoLine))

	// Autenticación requerida si KOMODO_AUTH_TOKEN está configurado
	komodoCmdIdx := 0
	if komodoCfg.authToken != "" {
		if len(komodoParts) < 4 || komodoParts[0] != "AUTH" {
			fmt.Fprintf(komodoConn, "ERR authentication required\n")
			komodoConn.Close()
			return
		}
		komodoClientToken := komodoParts[1]
		if subtle.ConstantTimeCompare([]byte(komodoClientToken), []byte(komodoCfg.authToken)) != 1 {
			logger.KomodoError("invalid auth token from %s", komodoConn.RemoteAddr())
			fmt.Fprintf(komodoConn, "ERR invalid token\n")
			komodoConn.Close()
			return
		}
		komodoCmdIdx = 2
	}

	if len(komodoParts) < komodoCmdIdx+2 {
		fmt.Fprintf(komodoConn, "ERR invalid handshake\n")
		komodoConn.Close()
		return
	}

	komodoCmd := komodoParts[komodoCmdIdx]
	komodoLocalPort := komodoParts[komodoCmdIdx+1]
	komodoPortNum, komodoErr := strconv.Atoi(komodoLocalPort)
	if komodoErr != nil || komodoPortNum < 1 || komodoPortNum > 65535 {
		fmt.Fprintf(komodoConn, "ERR invalid port\n")
		komodoConn.Close()
		return
	}

	komodoIsTCP := komodoCmd == "TCP"
	komodoIsHTTP := komodoCmd == "PORT"
	if !komodoIsTCP && !komodoIsHTTP {
		fmt.Fprintf(komodoConn, "ERR invalid handshake\n")
		komodoConn.Close()
		return
	}
	komodoExpectedFields := komodoCmdIdx + 2
	if komodoIsHTTP && len(komodoParts) == komodoCmdIdx+4 && komodoParts[komodoCmdIdx+2] == "SUB" {
		komodoExpectedFields = komodoCmdIdx + 4
	}
	if len(komodoParts) != komodoExpectedFields {
		fmt.Fprintf(komodoConn, "ERR invalid handshake\n")
		komodoConn.Close()
		return
	}

	// Subdominio personalizado solo para HTTP
	komodoRequestedSub := ""
	if komodoIsHTTP && len(komodoParts) == komodoCmdIdx+4 && komodoParts[komodoCmdIdx+2] == "SUB" {
		komodoRequestedSub = strings.ToLower(komodoParts[komodoCmdIdx+3])
		if !komodoIsValidSubdomain(komodoRequestedSub) {
			fmt.Fprintf(komodoConn, "ERR invalid subdomain: solo letras, números y guiones (1-63 chars)\n")
			komodoConn.Close()
			return
		}
		if komodoRegistry.KomodoHas(komodoRequestedSub) {
			fmt.Fprintf(komodoConn, "ERR subdomain in use\n")
			komodoConn.Close()
			return
		}
	}

	var komodoId string
	if komodoRequestedSub != "" {
		komodoId = komodoRequestedSub
	} else {
		komodoId, komodoErr = komodoNewUniqueID(komodoRegistry)
		if komodoErr != nil {
			logger.KomodoError("failed to generate tunnel ID: %v", komodoErr)
			fmt.Fprintf(komodoConn, "ERR internal error\n")
			return
		}
	}

	var komodoPublicURL string
	var komodoPublicTCPPort int
	var komodoTcpListener net.Listener
	if komodoIsTCP {
		if !komodoCfg.tcpEnabled || komodoTcpAllocator == nil {
			fmt.Fprintf(komodoConn, "ERR tcp tunnels disabled\n")
			return
		}
		var komodoOk bool
		komodoPublicTCPPort, komodoTcpListener, komodoOk = komodoTcpAllocator.komodoAllocateListener(komodoId, komodoCfg.tcpListenHost)
		if !komodoOk {
			fmt.Fprintf(komodoConn, "ERR no tcp ports available\n")
			return
		}
		komodoPublicURL = fmt.Sprintf("tcp://%s:%d", komodoCfg.domain, komodoPublicTCPPort)
	} else {
		komodoPublicURL = komodoPublicTunnelURL(komodoId, komodoCfg)
	}

	komodoYamuxConfig := yamux.DefaultConfig()
	komodoYamuxConfig.StreamOpenTimeout = komodoTimeout
	komodoSession, komodoErr := yamux.Server(tunnel.KomodoNewBufConn(komodoConn, io.MultiReader(komodoBufReader, komodoConn)), komodoYamuxConfig)
	if komodoErr != nil {
		logger.KomodoError("[%s] yamux init: %v", komodoId, komodoErr)
		if komodoTcpListener != nil {
			_ = komodoTcpListener.Close()
			komodoTcpAllocator.komodoRelease(komodoId)
		}
		return
	}

	komodoEntry := &tunnel.TunnelEntry{
		Session:           komodoSession,
		Type:              tunnel.KomodoTunnelHTTP,
		Port:              komodoLocalPort,
		PublicURL:         komodoPublicURL,
		ClientIP:          komodoExtractIP(komodoRemoteAddr.String()),
		CreatedAt:         time.Now(),
		StreamLimit:       tunnel.KomodoNewStreamLimiter(komodoCfg.maxStreams),
		GlobalStreamLimit: komodoCfg.globalStreamLimit,
	}
	if komodoIsTCP {
		komodoEntry.Type = tunnel.KomodoTunnelTCP
		komodoEntry.PublicTCPPort = strconv.Itoa(komodoPublicTCPPort)
	}
	if !komodoRegistry.KomodoAddIfAbsent(komodoId, komodoEntry) {
		logger.KomodoError("[%s] tunnel ID conflict (race) from %s", komodoId, komodoRemoteAddr)
		fmt.Fprintf(komodoConn, "ERR subdomain in use\n")
		_ = komodoSession.Close()
		if komodoTcpListener != nil {
			_ = komodoTcpListener.Close()
			komodoTcpAllocator.komodoRelease(komodoId)
		}
		return
	}

	defer func() {
		if komodoTcpListener != nil {
			_ = komodoTcpListener.Close()
			komodoTcpAllocator.komodoRelease(komodoId)
		}
		_ = komodoSession.Close()
		komodoRegistry.KomodoRemove(komodoId)
		logger.KomodoInfo("[%s] tunnel closed", komodoId)
	}()
	if komodoIsTCP {
		go komodoServeTCPListener(komodoId, komodoTcpListener, komodoEntry, komodoTcpAllocator.limiter)
	}
	if _, komodoErr := fmt.Fprintf(komodoConn, "OK %s %s\n", komodoId, komodoPublicURL); komodoErr != nil {
		return
	}
	_ = komodoConn.SetDeadline(time.Time{})
	logger.KomodoInfo("[%s] tunnel open → type=%s local port %s | public %s", komodoId, komodoEntry.Type, komodoLocalPort, komodoPublicURL)
	<-komodoSession.CloseChan()
}

// komodoServeTCPListener applies the allocator's process-wide public TCP limit.
func komodoServeTCPListener(komodoTunnelID string, komodoLn net.Listener, komodoEntry *tunnel.TunnelEntry, komodoLimiter *connectionLimiter) {
	if komodoLimiter != nil {
		komodoLn = komodoNewLimitListener(komodoLn, komodoLimiter)
	}
	logger.KomodoInfo("[%s] tcp listener started on %s", komodoTunnelID, komodoLn.Addr())
	for {
		komodoConn, komodoErr := komodoLn.Accept()
		if komodoErr != nil {
			return
		}
		go func(komodoC net.Conn) {
			komodoStream, komodoErr := komodoEntry.KomodoOpenStream()
			if komodoErr != nil {
				logger.KomodoError("[%s] open yamux stream: %v", komodoTunnelID, komodoErr)
				_ = komodoC.Close()
				return
			}
			tunnel.KomodoProxy(komodoC, komodoStream)
		}(komodoConn)
	}
}

// tunnelCtxKey identifica el túnel resuelto para una petición. ServeHTTP lo
// deja en el contexto y el RoundTripper lo recupera, de modo que el
// ReverseProxy (que sólo ve la petición) sabe por qué sesión yamux enviarla.
type tunnelCtxKey struct{}

type tunnelTarget struct {
	id    string
	entry *tunnel.TunnelEntry
}

type httpProxy struct {
	domain              string
	registry            *tunnel.Registry
	rp                  *httputil.ReverseProxy
	authToken           string
	allowLocalDashboard bool

	mu sync.Mutex
	// Un http.Transport por sesión yamux: así el pool de conexiones nunca
	// mezcla streams de una sesión vieja con un túnel reconectado que
	// reutiliza el mismo subdominio.
	transports map[*yamux.Session]*http.Transport
}

func komodoNewHTTPProxy(komodoDomain string, komodoRegistry *tunnel.Registry) *httpProxy {
	komodoP := &httpProxy{
		domain:     komodoDomain,
		registry:   komodoRegistry,
		transports: make(map[*yamux.Session]*http.Transport),
	}
	komodoP.rp = &httputil.ReverseProxy{
		Rewrite: func(komodoPr *httputil.ProxyRequest) {
			komodoPr.Out.URL.Scheme = "http"
			// Mantenemos el Host público (abc123.tudominio.com) para que la
			// app local vea exactamente lo mismo que antes de este cambio.
			komodoPr.Out.URL.Host = komodoPr.In.Host
			// Limpia las X-Forwarded-* que llegasen de fuera y pone las
			// nuestras: sin X-Forwarded-Proto, una app detrás de HTTPS
			// genera redirects a http:// y rompe cualquier login.
			komodoPr.SetXForwarded()
		},
		Transport: komodoP,
		ErrorHandler: func(komodoW http.ResponseWriter, komodoR *http.Request, komodoErr error) {
			komodoId := ""
			if komodoT, komodoOk := komodoR.Context().Value(tunnelCtxKey{}).(tunnelTarget); komodoOk {
				komodoId = komodoT.id
			}
			logger.KomodoError("[%s] proxy %s %s: %v", komodoId, komodoR.Method, komodoR.URL.Path, komodoErr)
			http.Error(komodoW, "tunnel unavailable", http.StatusBadGateway)
		},
		// El ErrorHandler ya registra el fallo; evitamos el log duplicado.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	return komodoP
}

// RoundTrip envía la petición por la sesión yamux del túnel que ServeHTTP
// dejó en el contexto.
func (komodoP *httpProxy) RoundTrip(komodoR *http.Request) (*http.Response, error) {
	komodoTarget, komodoOk := komodoR.Context().Value(tunnelCtxKey{}).(tunnelTarget)
	if !komodoOk {
		return nil, fmt.Errorf("no tunnel in request context")
	}
	return komodoP.komodoTransportFor(komodoTarget.entry).RoundTrip(komodoR)
}

// komodoTransportFor keeps connection pools isolated by tunnel session and enforces
// that tunnel's stream limit whenever the transport opens a new stream.
func (komodoP *httpProxy) komodoTransportFor(komodoEntry *tunnel.TunnelEntry) *http.Transport {
	komodoSess := komodoEntry.Session
	komodoP.mu.Lock()
	if komodoT, komodoOk := komodoP.transports[komodoSess]; komodoOk {
		komodoP.mu.Unlock()
		return komodoT
	}
	komodoT := &http.Transport{
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return komodoEntry.KomodoOpenStream()
		},
		// El cliente final decide su Accept-Encoding; no comprimimos ni
		// descomprimimos por nuestra cuenta.
		DisableCompression:    true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       60 * time.Second,
		ExpectContinueTimeout: time.Second,
		// Sin ResponseHeaderTimeout a propósito: una app local legítimamente
		// lenta no debe ver su respuesta cortada.
	}
	komodoP.transports[komodoSess] = komodoT
	komodoP.mu.Unlock()

	go func() {
		<-komodoSess.CloseChan()
		komodoP.mu.Lock()
		delete(komodoP.transports, komodoSess)
		komodoP.mu.Unlock()
		komodoT.CloseIdleConnections()
	}()
	return komodoT
}

func (komodoP *httpProxy) ServeHTTP(komodoW http.ResponseWriter, komodoR *http.Request) {
	komodoHost, komodoOk := komodoValidHTTPHost(komodoR.Host)
	if !komodoOk {
		http.Error(komodoW, "invalid Host header", http.StatusBadRequest)
		return
	}
	if komodoHost == komodoNormalizeHost(komodoP.domain) {
		komodoP.komodoServeDashboard(komodoW, komodoR)
		return
	}

	komodoSuffix := "." + komodoNormalizeHost(komodoP.domain)
	if !strings.HasSuffix(komodoHost, komodoSuffix) {
		http.Error(komodoW, "bad request: missing tunnel subdomain", http.StatusBadRequest)
		return
	}
	komodoId := strings.TrimSuffix(komodoHost, komodoSuffix)
	if !komodoIsValidSubdomain(komodoId) {
		http.Error(komodoW, "bad request: invalid tunnel subdomain", http.StatusBadRequest)
		return
	}
	komodoEntry, komodoOk := komodoP.registry.KomodoGet(komodoId)
	if !komodoOk || komodoEntry.Type != tunnel.KomodoTunnelHTTP {
		http.Error(komodoW, "tunnel unavailable", http.StatusNotFound)
		return
	}

	if komodoR.Method == http.MethodConnect {
		komodoStream, komodoErr := komodoEntry.KomodoOpenStream()
		if komodoErr != nil {
			logger.KomodoError("[%s] open stream: %v", komodoId, komodoErr)
			komodoStatus := http.StatusBadGateway
			if errors.Is(komodoErr, tunnel.KomodoErrStreamLimit) {
				komodoStatus = http.StatusServiceUnavailable
			}
			http.Error(komodoW, "tunnel unavailable", komodoStatus)
			return
		}
		komodoHandleUpgrade(komodoW, komodoR, komodoStream)
		return
	}

	komodoCtx := context.WithValue(komodoR.Context(), tunnelCtxKey{}, tunnelTarget{id: komodoId, entry: komodoEntry})
	komodoP.rp.ServeHTTP(komodoW, komodoR.WithContext(komodoCtx))
}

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
		http.NotFound(komodoW, komodoR)
		return
	}
	komodoW.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprint(komodoW, komodoDashboardHTML)
}

const komodoDashboardHTML = `<!DOCTYPE html>
<html lang="es">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Komodo Tunnel · Panel</title>
<style>
  :root{
    --bg-deep:#061f19;
    --bg-surface:#082f25;
    --bg-card:#103f33;
    --border:#286e56;
    --text-primary:#fff8f1;
    --text-secondary:#c3ead5;
    --text-muted:#addac5;
    --text-faint:#629e87;
    --accent:#69f6ae;
    --accent-hover:#c3ead5;
    --accent-danger:#e53e3e;
    --success:#69f6ae;
    --shadow:rgba(97,104,117,0.05) 0px 1px 1px, rgba(97,104,117,0.05) 0px 2px 2px;
  }
  *{box-sizing:border-box;margin:0;padding:0}
  body{
    background:var(--bg-deep);
    color:var(--text-primary);
    font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",Helvetica,Arial,sans-serif;
    font-size:16px;
    line-height:1.63;
    min-height:100vh;
    -webkit-font-smoothing:antialiased;
  }
  .wrap{max-width:1152px;margin:0 auto;padding:64px 24px}
  /* Header */
  .header{display:flex;align-items:baseline;gap:16px;margin-bottom:56px}
  .logo{
    font-family:ui-sans-serif,system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;
    font-size:28px;font-weight:700;line-height:1.19;letter-spacing:-0.02em;
    color:var(--text-primary);
  }
  .sub{
    font-size:13px;font-weight:600;line-height:1.69;
    text-transform:uppercase;letter-spacing:1.3px;
    color:var(--text-muted);
  }
  /* Section label */
  .section-label{
    display:flex;align-items:center;justify-content:space-between;
    margin-bottom:16px;
  }
  .section-label span{
    font-size:13px;font-weight:600;line-height:1.69;
    text-transform:uppercase;letter-spacing:1.3px;
    color:var(--text-muted);
  }
  .count{font-size:13px;color:var(--text-faint);font-weight:500}
  /* Cards */
  .card-grid{display:flex;flex-direction:column;gap:12px}
  .card{
    background:var(--bg-card);
    border:1px solid var(--border);
    border-radius:8px;
    box-shadow:var(--shadow);
    padding:20px 24px;
    display:flex;align-items:flex-start;justify-content:space-between;gap:24px;
    transition:border-color .2s ease;
  }
  .card:hover{border-color:rgba(97,104,117,0.25)}
  .card-main{flex:1;min-width:0}
  .card-meta{display:flex;align-items:center;gap:10px;margin-bottom:10px;flex-wrap:wrap}
  .dot{width:8px;height:8px;border-radius:50%;background:var(--success);display:inline-block;flex-shrink:0}
  .badge{
    font-size:11px;font-weight:600;text-transform:uppercase;letter-spacing:0.8px;
    padding:2px 7px;border-radius:5px;
    background:rgba(16,96,255,0.12);color:var(--accent-hover);
    border:1px solid rgba(16,96,255,0.25);
  }
  .badge.tcp{background:rgba(123,66,188,0.12);color:#b388ff;border-color:rgba(123,66,188,0.25)}
  .idcode{font-size:12px;color:var(--text-muted);font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace}
  .ago{font-size:12px;color:var(--text-faint)}
  .url{
    font-size:15px;color:var(--accent);text-decoration:none;
    word-break:break-all;font-weight:500;
  }
  .url:hover{color:var(--accent-hover);text-decoration:underline}
  .side{text-align:right;font-size:13px;color:var(--text-muted);flex-shrink:0;line-height:1.6}
  .side strong{color:var(--text-secondary);font-weight:600}
  /* Empty / error */
  .empty{color:var(--text-faint);font-size:15px;padding:24px 0}
  .error{color:var(--accent-danger);font-size:15px;padding:24px 0}
  /* Footer */
  .footer{margin-top:56px;display:flex;align-items:center;gap:16px;font-size:13px;color:var(--text-faint)}
  .footer a{color:var(--text-muted);text-decoration:none;font-weight:500}
  .footer a:hover{color:var(--text-secondary);text-decoration:underline}
  /* Responsive */
  @media (max-width:600px){
    .wrap{padding:40px 16px}
    .header{margin-bottom:36px}
    .logo{font-size:22px}
    .card{padding:16px;gap:16px;flex-direction:column}
    .side{text-align:left}
  }
</style>
</head>
<body>
<div class="wrap">
  <div class="header">
    <span class="logo">Komodo Tunnel</span>
    <span class="sub">dashboard</span>
  </div>
  <div class="section-label">
    <span>Túneles activos</span>
    <span class="count" id="count"></span>
  </div>
  <div id="tunnels" class="card-grid">
    <p class="empty">Cargando...</p>
  </div>
  <div class="footer">
    <span>Actualiza cada 5 s</span>
    <span>·</span>
    <a href="/_komodo/tunnels">JSON API</a>
  </div>
</div>
<script>
function komodoAgo(komodoIso){
  var komodoS=Math.floor((Date.now()-new Date(komodoIso))/1000);
  if(komodoS<60)return komodoS+'s';
  if(komodoS<3600)return Math.floor(komodoS/60)+'m';
  var komodoH=Math.floor(komodoS/3600);
  return komodoH+'h '+Math.floor((komodoS%3600)/60)+'m';
}
function komodoElement(komodoTag,komodoClassName,komodoText){
  var komodoNode=document.createElement(komodoTag);
  komodoNode.className=komodoClassName;
  if(arguments.length===3)komodoNode.textContent=komodoText;
  return komodoNode;
}
function komodoShowMessage(komodoClassName,komodoText){
  var komodoContainer=document.getElementById('tunnels');
  komodoContainer.replaceChildren(komodoElement('p',komodoClassName,komodoText));
}
function komodoPublicURLElement(komodoValue){
  try{
    var komodoParsed=new URL(komodoValue);
    if(komodoParsed.protocol==='http:'||komodoParsed.protocol==='https:'||komodoParsed.protocol==='tcp:'){
      var komodoLink=komodoElement('a','url',komodoValue);
      komodoLink.href=komodoParsed.href;
      komodoLink.target='_blank';
      komodoLink.rel='noopener';
      return komodoLink;
    }
  }catch(komodo_){}
  return komodoElement('span','url',komodoValue);
}
function komodoRender(komodoTunnels){
  var komodoCount=document.getElementById('count');
  var komodoContainer=document.getElementById('tunnels');
  if(!komodoTunnels||komodoTunnels.length===0){
    komodoCount.textContent='';
    komodoShowMessage('empty','No hay túneles activos.');
    return;
  }
  komodoCount.textContent=komodoTunnels.length+' activo'+(komodoTunnels.length===1?'':'s');
  komodoContainer.replaceChildren();
  for(var komodoI=0;komodoI<komodoTunnels.length;komodoI++){
    var komodoT=komodoTunnels[komodoI];
    var komodoIsTCP=komodoT.type==='tcp';
    var komodoCard=komodoElement('div','card');
    var komodoMain=komodoElement('div','card-main');
    var komodoMeta=komodoElement('div','card-meta');
    komodoMeta.appendChild(komodoElement('span','dot'));
    komodoMeta.appendChild(komodoElement('span',komodoIsTCP?'badge tcp':'badge',komodoIsTCP?'TCP':'HTTP'));
    komodoMeta.appendChild(komodoElement('span','idcode',komodoT.id));
    komodoMeta.appendChild(komodoElement('span','ago','hace '+komodoAgo(komodoT.created_at)));
    komodoMain.appendChild(komodoMeta);
    komodoMain.appendChild(komodoPublicURLElement(komodoT.public_url));
    komodoCard.appendChild(komodoMain);
    var komodoSide=komodoElement('div','side');
    if(komodoT.public_tcp_port){
      var komodoTcpPort=komodoElement('div','','tcp ');
      komodoTcpPort.appendChild(komodoElement('strong','',':'+komodoT.public_tcp_port));
      komodoSide.appendChild(komodoTcpPort);
    }
    komodoCard.appendChild(komodoSide);
    komodoContainer.appendChild(komodoCard);
  }
}
function komodoRefresh(){
  fetch('/_komodo/tunnels')
    .then(function(komodoR){
      if(!komodoR.ok)throw new Error('dashboard request failed');
      return komodoR.json();
    })
    .then(komodoRender)
    .catch(function(){komodoShowMessage('error','Error al contactar el servidor.');});
}
komodoRefresh();
setInterval(komodoRefresh,5000);
</script>
</body>
</html>`

func komodoIsValidSubdomain(komodoS string) bool {
	if len(komodoS) < 1 || len(komodoS) > 63 {
		return false
	}
	if komodoS[0] == '-' || komodoS[len(komodoS)-1] == '-' {
		return false
	}
	for _, komodoC := range komodoS {
		if !((komodoC >= 'a' && komodoC <= 'z') || (komodoC >= '0' && komodoC <= '9') || komodoC == '-') {
			return false
		}
	}
	return true
}

func komodoNewID() (string, error) {
	komodoB := make([]byte, 6) // 48 bits = 12 hex chars: colisión insignificante incluso con miles de túneles activos
	if _, komodoErr := rand.Read(komodoB); komodoErr != nil {
		return "", komodoErr
	}
	return hex.EncodeToString(komodoB), nil
}

// komodoNewUniqueID genera un ID y lo verifica contra el registry para descartar
// la (muy improbable) colisión, evitando que un ID nuevo pise silenciosamente
// una entrada existente en el registry.
func komodoNewUniqueID(komodoRegistry *tunnel.Registry) (string, error) {
	const komodoMaxAttempts = 5
	for komodoI := 0; komodoI < komodoMaxAttempts; komodoI++ {
		komodoId, komodoErr := komodoNewID()
		if komodoErr != nil {
			return "", komodoErr
		}
		if !komodoRegistry.KomodoHas(komodoId) {
			return komodoId, nil
		}
	}
	return "", fmt.Errorf("no se pudo generar un ID único tras %d intentos", komodoMaxAttempts)
}

func komodoEnvOr(komodoKey, komodoFallback string) string {
	if komodoV := os.Getenv(komodoKey); komodoV != "" {
		return komodoV
	}
	return komodoFallback
}

func komodoPublicTunnelURL(komodoId string, komodoCfg serverConfig) string {
	komodoHost := komodoId + "." + komodoCfg.domain
	if komodoCfg.httpsEnabled {
		komodoPort := komodoPublicPort(komodoCfg.publicTLSPort, komodoListenAddressPort(komodoCfg.httpsAddr, komodoCfg.httpsPort))
		return "https://" + komodoWithPort(komodoHost, komodoPort, "443")
	}
	komodoPort := komodoPublicPort(komodoCfg.publicHTTPPort, komodoListenAddressPort(komodoCfg.httpAddr, komodoCfg.httpPort))
	return "http://" + komodoWithPort(komodoHost, komodoPort, "80")
}

func komodoListenAddressPort(komodoAddr, komodoLegacyPort string) string {
	if _, komodoPort, komodoErr := net.SplitHostPort(komodoAddr); komodoErr == nil && komodoPort != "" {
		return komodoPort
	}
	return komodoLegacyPort
}

func komodoPublicPort(komodoPublicPort, komodoListenPort string) string {
	if komodoPublicPort != "" {
		return komodoPublicPort
	}
	return komodoListenPort
}

func komodoWithPort(komodoHost, komodoPort, komodoDefaultPort string) string {
	if komodoPort == "" || komodoPort == komodoDefaultPort {
		return komodoHost
	}
	return net.JoinHostPort(komodoHost, komodoPort)
}

// komodoHandleUpgrade toma el control de la conexión TCP del cliente (hijack)
// y pasa a modo túnel de bytes entre el cliente y el stream yamux.
// Sólo se usa para CONNECT: los upgrades HTTP normales (WebSocket) los
// gestiona ReverseProxy.
func komodoHandleUpgrade(komodoW http.ResponseWriter, komodoR *http.Request, komodoStream net.Conn) {
	defer komodoStream.Close()
	komodoHj, komodoOk := komodoW.(http.Hijacker)
	if !komodoOk {
		http.Error(komodoW, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	komodoConn, komodoBufrw, komodoErr := komodoHj.Hijack()
	if komodoErr != nil {
		http.Error(komodoW, komodoErr.Error(), http.StatusInternalServerError)
		return
	}
	defer komodoConn.Close()

	// Reconstruir y enviar la petición HTTP original por el stream yamux
	if komodoErr := komodoR.Write(komodoStream); komodoErr != nil {
		logger.KomodoError("upgrade forward: %v", komodoErr)
		return
	}

	// Si el bufio.Reader del hijack tiene bytes ya leídos (por ejemplo,
	// el inicio de un frame WebSocket enviado inmediatamente tras la petición),
	// los enviamos primero para no perderlos.
	if komodoBufrw.Reader.Buffered() > 0 {
		komodoData, _ := komodoBufrw.Reader.Peek(komodoBufrw.Reader.Buffered())
		if _, komodoErr := komodoStream.Write(komodoData); komodoErr != nil {
			logger.KomodoError("upgrade buffered write: %v", komodoErr)
			return
		}
	}

	tunnel.KomodoProxy(komodoConn, komodoStream)
}

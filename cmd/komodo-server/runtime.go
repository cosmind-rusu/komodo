package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/cosmind-rusu/komodo/internal/logger"
	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"golang.org/x/crypto/acme/autocert"
)

type trackedConnections struct {
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
}

func komodoNewTrackedConnections() *trackedConnections {
	return &trackedConnections{conns: make(map[net.Conn]struct{})}
}

func (komodoT *trackedConnections) komodoAdd(komodoConn net.Conn) bool {
	komodoT.mu.Lock()
	defer komodoT.mu.Unlock()
	if komodoT.closed {
		return false
	}
	komodoT.conns[komodoConn] = struct{}{}
	return true
}

func (komodoT *trackedConnections) komodoRemove(komodoConn net.Conn) {
	komodoT.mu.Lock()
	delete(komodoT.conns, komodoConn)
	komodoT.mu.Unlock()
}

func (komodoT *trackedConnections) komodoCloseAll() {
	komodoT.mu.Lock()
	komodoT.closed = true
	komodoConnections := make([]net.Conn, 0, len(komodoT.conns))
	for komodoConn := range komodoT.conns {
		komodoConnections = append(komodoConnections, komodoConn)
	}
	komodoT.mu.Unlock()
	for _, komodoConn := range komodoConnections {
		_ = komodoConn.Close()
	}
}

type runningHTTPServer struct {
	server   *http.Server
	listener net.Listener
}

func komodoRunServer(komodoCtx context.Context, komodoCfg serverConfig) error {
	komodoCfg.globalStreamLimit = tunnel.KomodoNewStreamLimiter(komodoCfg.maxStreamsGlobal)
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoProxy := komodoNewHTTPProxy(komodoCfg.domain, komodoRegistry)
	komodoProxy.authToken = komodoCfg.authToken
	komodoProxy.allowLocalDashboard = komodoCfg.insecureMode == komodoInsecureLoopback

	komodoAcmeManager := komodoNewACMEManagerIfNeeded(komodoCfg, komodoRegistry)
	komodoControlTLS, komodoErr := komodoControlTLSConfigForMode(komodoCfg, komodoAcmeManager)
	if komodoErr != nil {
		return komodoErr
	}

	komodoControlListener, komodoErr := net.Listen("tcp", komodoCfg.controlAddr)
	if komodoErr != nil {
		return fmt.Errorf("bind control listener %s: %w", komodoCfg.controlAddr, komodoErr)
	}
	defer komodoControlListener.Close()
	komodoControlLimit := komodoNewConnectionLimiter(komodoCfg.maxControlConns)
	komodoLimitedControl := komodoNewLimitListener(komodoControlListener, komodoControlLimit)

	komodoHttpLimiter := komodoNewConnectionLimiter(komodoCfg.maxHTTPConns)
	komodoHttpServers, komodoErr := komodoListenPublicHTTP(komodoCfg, komodoRegistry, komodoProxy, komodoAcmeManager, komodoHttpLimiter)
	if komodoErr != nil {
		return komodoErr
	}
	defer func() {
		for _, komodoRunning := range komodoHttpServers {
			_ = komodoRunning.listener.Close()
		}
	}()

	komodoRunCtx, komodoCancel := context.WithCancel(komodoCtx)
	defer komodoCancel()
	komodoRateLimiter := komodoNewIPRateLimiter(komodoCfg.maxConnsPerIP)
	komodoConnRateLimiter := komodoNewConnRateAttemptLimiter(komodoCfg.connRatePerMin, time.Minute)
	go komodoSweepConnectionRates(komodoRunCtx, komodoConnRateLimiter)

	var komodoTcpAllocator *tcpPortAllocator
	if komodoCfg.tcpEnabled {
		komodoTcpAllocator = komodoNewTCPPortAllocator(komodoCfg.tcpPortStart, komodoCfg.tcpPortEnd, komodoCfg.maxTCPConns)
	}
	komodoTracked := komodoNewTrackedConnections()
	var komodoTunnels sync.WaitGroup
	komodoErrCh := make(chan error, len(komodoHttpServers)+1)
	komodoControlDone := make(chan struct{})
	go func() {
		komodoStartControl(komodoLimitedControl, komodoCfg, komodoControlTLS, komodoRegistry, komodoRateLimiter, komodoConnRateLimiter, komodoTcpAllocator, komodoTracked, &komodoTunnels)
		close(komodoControlDone)
		komodoErrCh <- nil
	}()
	for _, komodoRunning := range komodoHttpServers {
		go func(komodoRunning runningHTTPServer) {
			logger.KomodoInfo("public HTTP listener ready on %s", komodoRunning.listener.Addr())
			if komodoErr := komodoRunning.server.Serve(komodoRunning.listener); komodoErr != nil && !errors.Is(komodoErr, http.ErrServerClosed) {
				komodoErrCh <- fmt.Errorf("public HTTP server %s: %w", komodoRunning.listener.Addr(), komodoErr)
				return
			}
			komodoErrCh <- nil
		}(komodoRunning)
	}

	var komodoRunErr error
	select {
	case <-komodoCtx.Done():
	case komodoErr := <-komodoErrCh:
		if komodoErr != nil {
			komodoRunErr = komodoErr
		}
		komodoCancel()
	}

	logger.KomodoInfo("shutting down listeners and tunnels")
	_ = komodoControlListener.Close()
	komodoTracked.komodoCloseAll()
	<-komodoControlDone
	komodoRegistry.KomodoCloseAll()

	komodoShutdownCtx, komodoShutdownCancel := context.WithTimeout(context.Background(), komodoCfg.shutdownTimeout)
	defer komodoShutdownCancel()
	var komodoHttpWG sync.WaitGroup
	komodoShutdownErrs := make(chan error, len(komodoHttpServers))
	for _, komodoRunning := range komodoHttpServers {
		komodoHttpWG.Add(1)
		go func(komodoServer *http.Server) {
			defer komodoHttpWG.Done()
			komodoShutdownErrs <- komodoServer.Shutdown(komodoShutdownCtx)
		}(komodoRunning.server)
	}
	komodoHttpWG.Wait()
	close(komodoShutdownErrs)
	for komodoErr := range komodoShutdownErrs {
		if komodoErr != nil && komodoRunErr == nil {
			komodoRunErr = fmt.Errorf("HTTP shutdown: %w", komodoErr)
		}
	}

	komodoWaitDone := make(chan struct{})
	go func() {
		komodoTunnels.Wait()
		close(komodoWaitDone)
	}()
	select {
	case <-komodoWaitDone:
	case <-komodoShutdownCtx.Done():
		if komodoRunErr == nil {
			komodoRunErr = fmt.Errorf("shutdown timed out with active tunnels")
		}
	}
	komodoCancel()
	return komodoRunErr
}

func komodoSweepConnectionRates(komodoCtx context.Context, komodoLimiter *connRateAttemptLimiter) {
	komodoTicker := time.NewTicker(5 * time.Minute)
	defer komodoTicker.Stop()
	for {
		select {
		case <-komodoTicker.C:
			komodoLimiter.komodoSweep()
		case <-komodoCtx.Done():
			return
		}
	}
}

func komodoListenPublicHTTP(komodoCfg serverConfig, komodoRegistry *tunnel.Registry, komodoProxy *httpProxy, komodoManager *autocert.Manager, komodoLimiter *connectionLimiter) ([]runningHTTPServer, error) {
	var komodoRunning []runningHTTPServer
	komodoCleanup := func() {
		for _, komodoServer := range komodoRunning {
			_ = komodoServer.listener.Close()
		}
	}

	komodoHttpListener, komodoErr := net.Listen("tcp", komodoCfg.httpAddr)
	if komodoErr != nil {
		return nil, fmt.Errorf("bind public HTTP listener %s: %w", komodoCfg.httpAddr, komodoErr)
	}
	komodoHttpHandler := http.Handler(komodoProxy)
	if komodoCfg.httpsEnabled {
		komodoHttpHandler = komodoRedirectToHTTPS(komodoCfg, komodoRegistry)
		if komodoManager != nil {
			komodoHttpHandler = komodoManager.HTTPHandler(komodoHttpHandler)
		}
	}
	komodoHttpServer := &http.Server{
		Handler:           komodoHttpHandler,
		ReadHeaderTimeout: 30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	komodoRunning = append(komodoRunning, runningHTTPServer{server: komodoHttpServer, listener: komodoNewLimitListener(komodoHttpListener, komodoLimiter)})

	if komodoCfg.httpsEnabled {
		komodoHttpsListener, komodoErr := net.Listen("tcp", komodoCfg.httpsAddr)
		if komodoErr != nil {
			komodoCleanup()
			return nil, fmt.Errorf("bind public HTTPS listener %s: %w", komodoCfg.httpsAddr, komodoErr)
		}
		komodoTlsConfig := &tls.Config{
			MinVersion: tls.VersionTLS12,
			NextProtos: []string{"h2", "http/1.1"},
		}
		if komodoCfg.httpsTLSCert != "" {
			komodoCertificate, komodoErr := tls.LoadX509KeyPair(komodoCfg.httpsTLSCert, komodoCfg.httpsTLSKey)
			if komodoErr != nil {
				_ = komodoHttpsListener.Close()
				komodoCleanup()
				return nil, fmt.Errorf("load public HTTPS certificate: %w", komodoErr)
			}
			komodoTlsConfig.Certificates = []tls.Certificate{komodoCertificate}
		} else {
			komodoTlsConfig.GetCertificate = komodoManager.GetCertificate
			komodoTlsConfig.NextProtos = append(komodoTlsConfig.NextProtos, komodoAcmeALPNProto)
		}
		komodoHttpsServer := &http.Server{
			Handler:           komodoProxy,
			TLSConfig:         komodoTlsConfig,
			ReadHeaderTimeout: 30 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		komodoRunning = append(komodoRunning, runningHTTPServer{server: komodoHttpsServer, listener: tls.NewListener(komodoNewLimitListener(komodoHttpsListener, komodoLimiter), komodoTlsConfig)})
	}
	return komodoRunning, nil
}

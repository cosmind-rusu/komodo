package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/hashicorp/yamux"
)

func komodoServerTestCertificate(komodoT *testing.T) (tls.Certificate, []byte, []byte) {
	komodoT.Helper()
	komodoKey, komodoErr := rsa.GenerateKey(rand.Reader, 2048)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "example.com"},
		DNSNames:     []string{"example.com"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	komodoDer, komodoErr := x509.CreateCertificate(rand.Reader, komodoTemplate, komodoTemplate, &komodoKey.PublicKey, komodoKey)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoCertPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: komodoDer})
	komodoKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(komodoKey)})
	komodoCertificate, komodoErr := tls.X509KeyPair(komodoCertPEM, komodoKeyPEM)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	return komodoCertificate, komodoCertPEM, komodoKeyPEM
}

func komodoStartTLSTestControl(komodoT *testing.T, komodoCfg serverConfig, komodoTlsConfig *tls.Config, komodoRegistry *tunnel.Registry) string {
	komodoT.Helper()
	komodoListener, komodoErr := net.Listen("tcp", "127.0.0.1:0")
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoT.Cleanup(func() { _ = komodoListener.Close() })
	go func() {
		for {
			komodoConn, komodoErr := komodoListener.Accept()
			if komodoErr != nil {
				return
			}
			go komodoHandleTunnelWithTLS(komodoConn, komodoCfg, komodoTlsConfig, komodoRegistry, nil)
		}
	}()
	return komodoListener.Addr().String()
}

func TestKomodoControlTLSAuthenticatesAndCarriesYamux(komodoT *testing.T) {
	komodoCertificate, komodoCertPEM, _ := komodoServerTestCertificate(komodoT)
	komodoRoots := x509.NewCertPool()
	if !komodoRoots.AppendCertsFromPEM(komodoCertPEM) {
		komodoT.Fatal("cannot add test CA")
	}
	komodoCfg := komodoValidTestServerConfig()
	komodoCfg.domain = "example.com"
	komodoCfg.authToken = "secret"
	komodoCfg.controlTLSMode = "tls"
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoTlsConfig := &tls.Config{Certificates: []tls.Certificate{komodoCertificate}, MinVersion: tls.VersionTLS12, NextProtos: []string{tunnel.KomodoControlALPN}}
	komodoAddr := komodoStartTLSTestControl(komodoT, komodoCfg, komodoTlsConfig, komodoRegistry)

	komodoConn, komodoErr := tls.Dial("tcp", komodoAddr, &tls.Config{RootCAs: komodoRoots, ServerName: "example.com", MinVersion: tls.VersionTLS12, NextProtos: []string{"komodo/1"}})
	if komodoErr != nil {
		komodoT.Fatalf("validated TLS connection failed: %v", komodoErr)
	}
	if komodoProtocol := komodoConn.ConnectionState().NegotiatedProtocol; komodoProtocol != "komodo/1" {
		komodoT.Fatalf("unexpected control ALPN: %q", komodoProtocol)
	}
	komodoReader := bufio.NewReader(komodoConn)
	_, _ = fmt.Fprintf(komodoConn, "AUTH secret PORT 3000\n")
	komodoLine, komodoErr := komodoReader.ReadString('\n')
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if !strings.HasPrefix(komodoLine, "OK ") {
		komodoT.Fatalf("handshake rejected: %s", komodoLine)
	}
	komodoSession, komodoErr := yamux.Client(tunnel.KomodoNewBufConn(komodoConn, komodoReader), yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoT.Cleanup(func() { _ = komodoSession.Close() })
	komodoEntry := komodoWaitForEntry(komodoT, komodoRegistry)
	if komodoEntry.ClientIP != "127.0.0.1" {
		komodoT.Fatalf("unexpected client IP: %s", komodoEntry.ClientIP)
	}
}

func TestKomodoControlTLSRejectsUntrustedCertificate(komodoT *testing.T) {
	komodoCertificate, _, _ := komodoServerTestCertificate(komodoT)
	komodoCfg := komodoValidTestServerConfig()
	komodoCfg.domain = "example.com"
	komodoCfg.authToken = "secret"
	komodoCfg.controlTLSMode = "tls"
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoTlsConfig := &tls.Config{Certificates: []tls.Certificate{komodoCertificate}, MinVersion: tls.VersionTLS12}
	komodoAddr := komodoStartTLSTestControl(komodoT, komodoCfg, komodoTlsConfig, komodoRegistry)

	komodoConn, komodoErr := tls.Dial("tcp", komodoAddr, &tls.Config{RootCAs: x509.NewCertPool(), ServerName: "example.com", MinVersion: tls.VersionTLS12})
	if komodoErr == nil {
		_ = komodoConn.Close()
		komodoT.Fatal("untrusted certificate was accepted")
	}
	if komodoEntries := komodoRegistry.KomodoList(); len(komodoEntries) != 0 {
		komodoT.Fatalf("untrusted client registered a tunnel: %+v", komodoEntries)
	}
}

func TestKomodoManualHTTPSAndControlCertificateLifecycle(komodoT *testing.T) {
	_, komodoCertPEM, komodoKeyPEM := komodoServerTestCertificate(komodoT)
	komodoDir := komodoT.TempDir()
	komodoCertFile := filepath.Join(komodoDir, "tls.crt")
	komodoKeyFile := filepath.Join(komodoDir, "tls.key")
	if komodoErr := os.WriteFile(komodoCertFile, komodoCertPEM, 0600); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if komodoErr := os.WriteFile(komodoKeyFile, komodoKeyPEM, 0600); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoCfg := komodoValidTestServerConfig()
	komodoCfg.domain = "example.com"
	komodoCfg.authToken = "secret"
	komodoCfg.insecureMode = komodoInsecureNone
	komodoCfg.controlTLSMode = "tls"
	komodoCfg.controlTLSCert = komodoCertFile
	komodoCfg.controlTLSKey = komodoKeyFile
	komodoCfg.httpsEnabled = true
	komodoCfg.httpsTLSCert = komodoCertFile
	komodoCfg.httpsTLSKey = komodoKeyFile
	komodoCfg.controlAddr = "127.0.0.1:0"
	komodoCfg.httpAddr = "127.0.0.1:0"
	komodoCfg.httpsAddr = "127.0.0.1:0"
	komodoCtx, komodoCancel := context.WithCancel(context.Background())
	komodoDone := make(chan error, 1)
	go func() { komodoDone <- komodoRunServer(komodoCtx, komodoCfg) }()
	time.Sleep(50 * time.Millisecond)
	komodoCancel()
	select {
	case komodoErr := <-komodoDone:
		if komodoErr != nil {
			komodoT.Fatalf("manual certificate lifecycle failed: %v", komodoErr)
		}
	case <-time.After(2 * time.Second):
		komodoT.Fatal("manual HTTPS server did not shut down")
	}
}

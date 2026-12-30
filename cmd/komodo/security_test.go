package main

import (
	"bufio"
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

func komodoClientTestCertificate(komodoT *testing.T) (tls.Certificate, []byte) {
	komodoT.Helper()
	komodoKey, komodoErr := rsa.GenerateKey(rand.Reader, 2048)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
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
	return komodoCertificate, komodoCertPEM
}

func komodoStartClientTestTLSServer(komodoT *testing.T, komodoCertificate tls.Certificate) string {
	komodoT.Helper()
	komodoListener, komodoErr := net.Listen("tcp", "127.0.0.1:0")
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoT.Cleanup(func() { _ = komodoListener.Close() })
	go func() {
		komodoConn, komodoErr := komodoListener.Accept()
		if komodoErr != nil {
			return
		}
		defer komodoConn.Close()
		komodoTlsConn := tls.Server(komodoConn, &tls.Config{Certificates: []tls.Certificate{komodoCertificate}, MinVersion: tls.VersionTLS12, NextProtos: []string{"komodo/1"}})
		komodoReader := bufio.NewReader(komodoTlsConn)
		komodoLine, komodoErr := komodoReader.ReadString('\n')
		if komodoErr != nil {
			return
		}
		if komodoProtocol := komodoTlsConn.ConnectionState().NegotiatedProtocol; komodoProtocol != "komodo/1" {
			komodoT.Errorf("unexpected control ALPN: %q", komodoProtocol)
			return
		}
		if komodoLine != "AUTH secret PORT 3000\n" {
			komodoT.Errorf("handshake = %q", komodoLine)
			return
		}
		_, _ = fmt.Fprint(komodoTlsConn, "OK test https://test.example.com\n")
		komodoSession, komodoErr := yamux.Server(tunnel.KomodoNewBufConn(komodoTlsConn, komodoReader), yamux.DefaultConfig())
		if komodoErr != nil {
			return
		}
		<-komodoSession.CloseChan()
	}()
	return komodoListener.Addr().String()
}

func TestKomodoClientTLSHandshakeWithConfiguredCA(komodoT *testing.T) {
	komodoCertificate, komodoCertPEM := komodoClientTestCertificate(komodoT)
	komodoCaFile := filepath.Join(komodoT.TempDir(), "ca.pem")
	if komodoErr := os.WriteFile(komodoCaFile, komodoCertPEM, 0600); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoCfg := clientConfig{
		serverAddr:       komodoStartClientTestTLSServer(komodoT, komodoCertificate),
		authToken:        "secret",
		controlTLSMode:   "tls",
		tlsServerName:    "example.com",
		tlsCAFile:        komodoCaFile,
		handshakeTimeout: 2 * time.Second,
	}
	komodoSession, komodoPublicURL, komodoErr := komodoConnectTunnelWithConfig(komodoCfg, "3000", "", "http")
	if komodoErr != nil {
		komodoT.Fatalf("TLS tunnel failed: %v", komodoErr)
	}
	defer komodoSession.Close()
	if komodoPublicURL != "https://test.example.com" {
		komodoT.Fatalf("public URL = %q", komodoPublicURL)
	}
}

func TestKomodoClientTLSRejectsWrongServerName(komodoT *testing.T) {
	komodoCertificate, komodoCertPEM := komodoClientTestCertificate(komodoT)
	komodoCaFile := filepath.Join(komodoT.TempDir(), "ca.pem")
	if komodoErr := os.WriteFile(komodoCaFile, komodoCertPEM, 0600); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoCfg := clientConfig{
		serverAddr:       komodoStartClientTestTLSServer(komodoT, komodoCertificate),
		authToken:        "secret",
		controlTLSMode:   "tls",
		tlsServerName:    "wrong.example",
		tlsCAFile:        komodoCaFile,
		handshakeTimeout: time.Second,
	}
	if komodoSession, _, komodoErr := komodoConnectTunnelWithConfig(komodoCfg, "3000", "", "http"); komodoErr == nil {
		_ = komodoSession.Close()
		komodoT.Fatal("certificate for a different ServerName was accepted")
	} else if !strings.Contains(komodoErr.Error(), "TLS handshake failed") {
		komodoT.Fatalf("unexpected error: %v", komodoErr)
	}
}

func TestKomodoClientHandshakeDeadlineCoversOKRead(komodoT *testing.T) {
	komodoListener, komodoErr := net.Listen("tcp", "127.0.0.1:0")
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoListener.Close()
	komodoAccepted := make(chan net.Conn, 1)
	go func() {
		komodoConn, komodoErr := komodoListener.Accept()
		if komodoErr == nil {
			komodoAccepted <- komodoConn
		}
	}()
	komodoCfg := clientConfig{
		serverAddr:       komodoListener.Addr().String(),
		controlTLSMode:   "plaintext",
		insecureMode:     "loopback",
		handshakeTimeout: 50 * time.Millisecond,
	}
	komodoStart := time.Now()
	if komodoSession, _, komodoErr := komodoConnectTunnelWithConfig(komodoCfg, "3000", "", "http"); komodoErr == nil {
		_ = komodoSession.Close()
		komodoT.Fatal("server without an OK response did not time out")
	}
	if komodoElapsed := time.Since(komodoStart); komodoElapsed > time.Second {
		komodoT.Fatalf("handshake timeout took %s", komodoElapsed)
	}
	komodoConn := <-komodoAccepted
	_ = komodoConn.Close()
}

func TestKomodoClientConfigRejectsInsecurePublicDefaults(komodoT *testing.T) {
	komodoT.Setenv("KOMODO_CONTROL_TLS_MODE", "tls")
	komodoT.Setenv("KOMODO_INSECURE_MODE", "")
	komodoT.Setenv("KOMODO_TLS_SERVER_NAME", "")
	komodoT.Setenv("KOMODO_TLS_CA_FILE", "")
	komodoT.Setenv("KOMODO_HANDSHAKE_TIMEOUT", "")
	if _, komodoErr := komodoLoadClientConfig("example.com:7000", ""); komodoErr == nil || !strings.Contains(komodoErr.Error(), "KOMODO_AUTH_TOKEN") {
		komodoT.Fatalf("missing remote token accepted: %v", komodoErr)
	}
	if _, komodoErr := komodoLoadClientConfig("example.com:7000", "secret"); komodoErr != nil {
		komodoT.Fatalf("default TLS configuration rejected: %v", komodoErr)
	}
	komodoT.Setenv("KOMODO_CONTROL_TLS_MODE", "plaintext")
	if _, komodoErr := komodoLoadClientConfig("example.com:7000", "secret"); komodoErr == nil || !strings.Contains(komodoErr.Error(), "plaintext") {
		komodoT.Fatalf("public plaintext accepted: %v", komodoErr)
	}
	komodoT.Setenv("KOMODO_INSECURE_MODE", "protected")
	if _, komodoErr := komodoLoadClientConfig("example.com:7000", "secret"); komodoErr != nil {
		komodoT.Fatalf("explicit protected-network mode rejected: %v", komodoErr)
	}
}

func TestKomodoClientRejectsInvalidCAFile(komodoT *testing.T) {
	komodoPath := filepath.Join(komodoT.TempDir(), "ca.pem")
	if komodoErr := os.WriteFile(komodoPath, []byte("not a certificate"), 0600); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoCfg := clientConfig{tlsCAFile: komodoPath}
	if _, komodoErr := komodoCfg.komodoTlsConfig(); komodoErr == nil {
		komodoT.Fatal("invalid CA file was accepted")
	}
}

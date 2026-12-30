package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/hashicorp/yamux"
)

// komodoStartTestControl levanta komodoHandleTunnel real sobre un listener TCP local,
// igual que hace komodoStartControl pero sin rate limiters.
func komodoStartTestControl(komodoT *testing.T, komodoRegistry *tunnel.Registry) string {
	komodoT.Helper()
	komodoLn, komodoErr := net.Listen("tcp", "127.0.0.1:0")
	if komodoErr != nil {
		komodoT.Fatalf("listen: %v", komodoErr)
	}
	komodoCfg := serverConfig{
		domain:           "example.com",
		httpPort:         "8080",
		handshakeTimeout: 5 * time.Second,
	}
	go func() {
		for {
			komodoConn, komodoErr := komodoLn.Accept()
			if komodoErr != nil {
				return
			}
			go komodoHandleTunnel(komodoConn, komodoCfg, komodoRegistry, nil)
		}
	}()
	komodoT.Cleanup(func() { komodoLn.Close() })
	return komodoLn.Addr().String()
}

// komodoHandshakeClient hace el handshake exactamente como lo hace el cliente komodo
// y devuelve la sesión yamux ya establecida.
func komodoHandshakeClient(komodoT *testing.T, komodoAddr, komodoHandshake string) *yamux.Session {
	komodoT.Helper()
	komodoConn, komodoErr := net.Dial("tcp", komodoAddr)
	if komodoErr != nil {
		komodoT.Fatalf("dial: %v", komodoErr)
	}
	fmt.Fprintf(komodoConn, "%s\n", komodoHandshake)
	komodoReader := bufio.NewReader(komodoConn)
	komodoLine, komodoErr := komodoReader.ReadString('\n')
	if komodoErr != nil {
		komodoT.Fatalf("read handshake response: %v", komodoErr)
	}
	if !strings.HasPrefix(komodoLine, "OK ") {
		komodoT.Fatalf("handshake rejected: %s", strings.TrimSpace(komodoLine))
	}
	komodoSession, komodoErr := yamux.Client(tunnel.KomodoNewBufConn(komodoConn, komodoReader), yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatalf("yamux client: %v", komodoErr)
	}
	komodoT.Cleanup(func() { komodoSession.Close() })
	return komodoSession
}

func komodoWaitForEntry(komodoT *testing.T, komodoRegistry *tunnel.Registry) *tunnel.TunnelEntry {
	komodoT.Helper()
	komodoDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(komodoDeadline) {
		if komodoList := komodoRegistry.KomodoList(); len(komodoList) == 1 {
			if komodoE, komodoOk := komodoRegistry.KomodoGet(komodoList[0].ID); komodoOk {
				return komodoE
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	komodoT.Fatal("server did not register the tunnel")
	return nil
}

// TestTunnelSurvivesMoreThanHandshakeLimit reproduce el bug del LimitReader:
// el handshake lee la conexión a través de un io.LimitReader de 1KB, y ese
// límite quedaba en la cadena de lectura de yamux, así que la sesión moría
// con EOF tras ~1KB de tráfico cliente→servidor. Aquí se envían 8KB.
func TestKomodoTunnelSurvivesMoreThanHandshakeLimit(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoAddr := komodoStartTestControl(komodoT, komodoRegistry)

	komodoSession := komodoHandshakeClient(komodoT, komodoAddr, "PORT 3000")
	komodoEntry := komodoWaitForEntry(komodoT, komodoRegistry)

	// El servidor acepta un stream y lee el payload completo.
	const komodoPayloadSize = 8 * 1024
	type result struct {
		n   int
		err error
	}
	komodoDone := make(chan result, 1)
	go func() {
		komodoStream, komodoErr := komodoEntry.Session.Accept()
		if komodoErr != nil {
			komodoDone <- result{err: fmt.Errorf("server accept: %w", komodoErr)}
			return
		}
		defer komodoStream.Close()
		komodoBuf := make([]byte, komodoPayloadSize)
		komodoN, komodoErr := io.ReadFull(komodoStream, komodoBuf)
		if komodoErr != nil {
			komodoDone <- result{n: komodoN, err: fmt.Errorf("server read: %w", komodoErr)}
			return
		}
		komodoDone <- result{n: komodoN}
	}()

	// El cliente abre un stream y escribe 8KB (≫ 1KB del antiguo límite).
	komodoStream, komodoErr := komodoSession.Open()
	if komodoErr != nil {
		komodoT.Fatalf("client open stream: %v", komodoErr)
	}
	komodoPayload := bytes.Repeat([]byte("a"), komodoPayloadSize)
	if _, komodoErr := komodoStream.Write(komodoPayload); komodoErr != nil {
		komodoT.Fatalf("client write: %v", komodoErr)
	}

	select {
	case komodoR := <-komodoDone:
		if komodoR.err != nil {
			komodoT.Fatalf("tunnel died after %d bytes (LimitReader bug?): %v", komodoR.n, komodoR.err)
		}
		if komodoR.n != komodoPayloadSize {
			komodoT.Fatalf("server read %d bytes, want %d", komodoR.n, komodoPayloadSize)
		}
	case <-time.After(5 * time.Second):
		komodoT.Fatal("timeout: server did not receive the payload (tunnel dead?)")
	}
}

// TestDuplicateSubdomainRejected verifica que un segundo cliente con el mismo
// subdominio es rechazado con un error claro.
func TestKomodoDuplicateSubdomainRejected(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoAddr := komodoStartTestControl(komodoT, komodoRegistry)

	komodoHandshakeClient(komodoT, komodoAddr, "PORT 3000 SUB myapp")
	komodoWaitForEntry(komodoT, komodoRegistry)

	komodoConn, komodoErr := net.Dial("tcp", komodoAddr)
	if komodoErr != nil {
		komodoT.Fatalf("dial: %v", komodoErr)
	}
	defer komodoConn.Close()
	fmt.Fprintf(komodoConn, "PORT 3001 SUB myapp\n")
	komodoLine, komodoErr := bufio.NewReader(komodoConn).ReadString('\n')
	if komodoErr != nil {
		komodoT.Fatalf("read response: %v", komodoErr)
	}
	if !strings.HasPrefix(komodoLine, "ERR subdomain in use") {
		komodoT.Fatalf("expected 'ERR subdomain in use', got %q", strings.TrimSpace(komodoLine))
	}
}

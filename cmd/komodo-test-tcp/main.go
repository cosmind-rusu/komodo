package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/hashicorp/yamux"
)

// Test manual de túnel TCP puro.
// Ejecutar: go run ./cmd/komodo-test-tcp
//
// 1. Levanta un servidor TCP echo en localhost:19998
// 2. Levanta komodo-server con rango TCP 25000-25100
// 3. Cliente komodo conecta y pide túnel TCP para :19998
// 4. Conecta un cliente TCP al puerto público asignado
// 5. Verifica eco

func main() {
	// 1. Servidor echo TCP
	go komodoStartTCPEchoServer(":19998")
	fmt.Println("[test] TCP echo server on :19998")

	// 2. komodo-server con TCP habilitado
	komodoRegistry := tunnel.KomodoNewRegistry()
	go komodoStartControlServer(":17001", komodoRegistry)
	fmt.Println("[test] komodo-server control on :17001")

	time.Sleep(300 * time.Millisecond)

	// 3. Cliente komodo
	komodoSession, komodoTunnelID, komodoPublicPort, komodoErr := komodoConnectTCPClient(":17001", "19998")
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] client failed: %v\n", komodoErr)
		os.Exit(1)
	}
	fmt.Printf("[test] tunnel %s public tcp port %s\n", komodoTunnelID, komodoPublicPort)

	// Aceptar streams y proxear
	go func() {
		for {
			komodoStream, komodoErr := komodoSession.Accept()
			if komodoErr != nil {
				return
			}
			go komodoProxyToLocal(komodoStream, "19998")
		}
	}()

	// 4. Cliente TCP al puerto público
	komodoPublicAddr := "127.0.0.1:" + komodoPublicPort
	fmt.Printf("[test] dialing public tcp %s\n", komodoPublicAddr)
	komodoConn, komodoErr := net.Dial("tcp", komodoPublicAddr)
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] dial public failed: %v\n", komodoErr)
		os.Exit(1)
	}
	defer komodoConn.Close()

	// 5. Enviar y recibir eco
	fmt.Fprintf(komodoConn, "hola\n")
	komodoResp, komodoErr := bufio.NewReader(komodoConn).ReadString('\n')
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] read failed: %v\n", komodoErr)
		os.Exit(1)
	}
	if strings.TrimSpace(komodoResp) != "echo: hola" {
		fmt.Fprintf(os.Stderr, "[test] expected 'echo: hola', got %q\n", strings.TrimSpace(komodoResp))
		os.Exit(1)
	}

	fmt.Println("[test] ✅ TCP tunnel test passed!")
}

func komodoStartTCPEchoServer(komodoAddr string) {
	komodoLn, _ := net.Listen("tcp", komodoAddr)
	for {
		komodoConn, _ := komodoLn.Accept()
		go func(komodoC net.Conn) {
			defer komodoC.Close()
			komodoScanner := bufio.NewScanner(komodoC)
			for komodoScanner.Scan() {
				fmt.Fprintf(komodoC, "echo: %s\n", komodoScanner.Text())
			}
		}(komodoConn)
	}
}

func komodoStartControlServer(komodoAddr string, komodoRegistry *tunnel.Registry) {
	komodoLn, _ := net.Listen("tcp", komodoAddr)
	for {
		komodoConn, _ := komodoLn.Accept()
		go komodoHandleControl(komodoConn, komodoRegistry)
	}
}

func komodoHandleControl(komodoConn net.Conn, komodoRegistry *tunnel.Registry) {
	defer komodoConn.Close()
	komodoBuf := make([]byte, 128)
	komodoN, _ := komodoConn.Read(komodoBuf)
	komodoLine := strings.TrimSpace(string(komodoBuf[:komodoN]))
	komodoParts := strings.Fields(komodoLine)
	if len(komodoParts) < 2 || komodoParts[0] != "TCP" {
		fmt.Fprintf(komodoConn, "ERR invalid handshake\n")
		return
	}
	komodoPort := komodoParts[1]
	komodoId := "testtcp01"

	// Asignar puerto público (hardcode 25001 para test)
	komodoPublicPort := "25001"
	fmt.Fprintf(komodoConn, "OK %s tcp://localhost:%s\n", komodoId, komodoPublicPort)

	komodoSession, _ := yamux.Server(komodoConn, yamux.DefaultConfig())
	defer komodoSession.Close()

	komodoRegistry.KomodoAdd(komodoId, &tunnel.TunnelEntry{
		Session:       komodoSession,
		Type:          tunnel.KomodoTunnelTCP,
		Port:          komodoPort,
		PublicURL:     "tcp://localhost:" + komodoPublicPort,
		PublicTCPPort: komodoPublicPort,
	})
	defer komodoRegistry.KomodoRemove(komodoId)

	// Listener TCP público
	komodoLn, komodoErr := net.Listen("tcp", ":"+komodoPublicPort)
	if komodoErr != nil {
		return
	}
	defer komodoLn.Close()

	go func() {
		for {
			komodoC, komodoErr := komodoLn.Accept()
			if komodoErr != nil {
				return
			}
			go func(komodoClientConn net.Conn) {
				defer komodoClientConn.Close()
				komodoStream, komodoErr := komodoSession.Open()
				if komodoErr != nil {
					return
				}
				tunnel.KomodoProxy(komodoClientConn, komodoStream)
			}(komodoC)
		}
	}()

	<-komodoSession.CloseChan()
}

func komodoConnectTCPClient(komodoServerAddr, komodoLocalPort string) (*yamux.Session, string, string, error) {
	komodoConn, komodoErr := net.Dial("tcp", komodoServerAddr)
	if komodoErr != nil {
		return nil, "", "", komodoErr
	}
	fmt.Fprintf(komodoConn, "TCP %s\n", komodoLocalPort)
	komodoBuf := make([]byte, 256)
	komodoN, komodoErr := komodoConn.Read(komodoBuf)
	if komodoErr != nil {
		return nil, "", "", komodoErr
	}
	komodoFields := strings.Fields(string(komodoBuf[:komodoN]))
	if len(komodoFields) < 3 || komodoFields[0] != "OK" {
		return nil, "", "", fmt.Errorf("handshake failed: %s", string(komodoBuf[:komodoN]))
	}
	komodoId := komodoFields[1]
	komodoPublicURL := komodoFields[2]
	komodoPublicPort := ""
	if strings.HasPrefix(komodoPublicURL, "tcp://") {
		komodoParts := strings.Split(komodoPublicURL, ":")
		if len(komodoParts) >= 3 {
			komodoPublicPort = komodoParts[2]
		}
	}

	komodoSession, komodoErr := yamux.Client(komodoConn, yamux.DefaultConfig())
	if komodoErr != nil {
		return nil, "", "", komodoErr
	}
	return komodoSession, komodoId, komodoPublicPort, nil
}

func komodoProxyToLocal(komodoStream net.Conn, komodoPort string) {
	komodoLocal, komodoErr := net.Dial("tcp", "localhost:"+komodoPort)
	if komodoErr != nil {
		_ = komodoStream.Close()
		return
	}
	tunnel.KomodoProxy(komodoLocal, komodoStream)
}

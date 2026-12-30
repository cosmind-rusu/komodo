package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/hashicorp/yamux"
	"golang.org/x/net/websocket"
)

// Este test de integración verifica que komodo soporta WebSockets.
// Lo ejecutas con: go run ./cmd/komodo-test-websocket
//
// Qué hace:
// 1. Levanta un servidor WebSocket en localhost:19999
// 2. Levanta komodo-server en :17000 (control) y :18080 (HTTP)
// 3. Conecta un cliente komodo a :17000 para tunelizar :19999
// 4. Conecta un cliente WebSocket a http://<id>.localhost:18080
// 5. Envía "hola" y espera recibir "echo: hola"

func main() {
	komodoCtx, komodoCancel := context.WithCancel(context.Background())
	defer komodoCancel()

	// 1. Servidor WebSocket de prueba
	_ = komodoStartWSServer(komodoCtx, ":19999")
	fmt.Println("[test] WebSocket server listening on :19999")

	// 2. komodo-server
	komodoRegistry := tunnel.KomodoNewRegistry()
	go komodoStartControlServer(komodoCtx, ":17000", komodoRegistry)
	go komodoStartPublicHTTPServer(komodoCtx, ":18080", komodoRegistry)
	fmt.Println("[test] komodo-server control :17000, http :18080")

	// Esperar a que los servidores arranquen
	time.Sleep(500 * time.Millisecond)

	// 3. Cliente komodo: conecta al servidor y registra el túnel
	komodoSession, komodoTunnelID, komodoErr := komodoConnectClient(":17000", "19999")
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] client connect failed: %v\n", komodoErr)
		os.Exit(1)
	}
	fmt.Printf("[test] tunnel registered: %s\n", komodoTunnelID)

	// Aceptar streams y proxear al WebSocket server
	go func() {
		for {
			komodoStream, komodoErr := komodoSession.Accept()
			if komodoErr != nil {
				return
			}
			go komodoProxyToLocal(komodoStream, "19999")
		}
	}()

	// 4. Cliente WebSocket: conecta al túnel público
	// Usamos 127.0.0.1 para evitar problemas de resolución DNS en test local
	komodoWsURL := "ws://127.0.0.1:18080/ws"
	fmt.Printf("[test] connecting WebSocket client to %s (Host: %s.localhost)\n", komodoWsURL, komodoTunnelID)

	komodoWsConfig, komodoErr := websocket.NewConfig(komodoWsURL, "http://localhost:18080")
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] websocket config failed: %v\n", komodoErr)
		os.Exit(1)
	}
	komodoWsConfig.Header.Set("Host", komodoTunnelID+".localhost")
	komodoWs, komodoErr := websocket.DialConfig(komodoWsConfig)
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] websocket dial failed: %v\n", komodoErr)
		os.Exit(1)
	}
	defer komodoWs.Close()

	// 5. Enviar mensaje y recibir eco
	komodoMsg := []byte("hola")
	if _, komodoErr := komodoWs.Write(komodoMsg); komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] websocket write failed: %v\n", komodoErr)
		os.Exit(1)
	}

	komodoResp := make([]byte, 512)
	komodoN, komodoErr := komodoWs.Read(komodoResp)
	if komodoErr != nil {
		fmt.Fprintf(os.Stderr, "[test] websocket read failed: %v\n", komodoErr)
		os.Exit(1)
	}

	komodoExpected := "echo: hola"
	komodoGot := string(komodoResp[:komodoN])
	if komodoGot != komodoExpected {
		fmt.Fprintf(os.Stderr, "[test] expected %q, got %q\n", komodoExpected, komodoGot)
		os.Exit(1)
	}

	fmt.Println("[test] ✅ WebSocket test passed!")

	// Cleanup
	komodoWs.Close()
	komodoCancel()
	time.Sleep(200 * time.Millisecond)
}

// ---- WebSocket echo server ----

func komodoStartWSServer(komodoCtx context.Context, komodoAddr string) *http.Server {
	http.Handle("/ws", websocket.Handler(func(komodoWs *websocket.Conn) {
		defer komodoWs.Close()
		var komodoBuf [512]byte
		for {
			komodoN, komodoErr := komodoWs.Read(komodoBuf[:])
			if komodoErr != nil {
				return
			}
			komodoMsg := string(komodoBuf[:komodoN])
			komodoWs.Write([]byte("echo: " + komodoMsg))
		}
	}))

	komodoSrv := &http.Server{Addr: komodoAddr}
	go komodoSrv.ListenAndServe()
	go func() {
		<-komodoCtx.Done()
		komodoSrv.Close()
	}()
	return komodoSrv
}

// ---- komodo-server simplificado (control) ----

func komodoStartControlServer(komodoCtx context.Context, komodoAddr string, komodoRegistry *tunnel.Registry) {
	komodoLn, komodoErr := net.Listen("tcp", komodoAddr)
	if komodoErr != nil {
		panic(komodoErr)
	}
	go func() {
		<-komodoCtx.Done()
		komodoLn.Close()
	}()

	for {
		komodoConn, komodoErr := komodoLn.Accept()
		if komodoErr != nil {
			return
		}
		go komodoHandleControlConn(komodoConn, komodoRegistry)
	}
}

func komodoHandleControlConn(komodoConn net.Conn, komodoRegistry *tunnel.Registry) {
	defer komodoConn.Close()

	// Handshake simplificado: esperamos "PORT <puerto>\n"
	komodoBuf := make([]byte, 128)
	komodoN, komodoErr := komodoConn.Read(komodoBuf)
	if komodoErr != nil {
		return
	}
	komodoLine := string(komodoBuf[:komodoN])
	if len(komodoLine) < 6 || komodoLine[:5] != "PORT " {
		fmt.Fprintf(komodoConn, "ERR invalid handshake\n")
		return
	}
	komodoPort := komodoLine[5 : len(komodoLine)-1] // quitar \n

	komodoId := "testws01"
	fmt.Fprintf(komodoConn, "OK %s http://%s.localhost:18080\n", komodoId, komodoId)

	komodoSession, komodoErr := yamux.Server(komodoConn, yamux.DefaultConfig())
	if komodoErr != nil {
		return
	}
	defer komodoSession.Close()

	komodoRegistry.KomodoAdd(komodoId, &tunnel.TunnelEntry{
		Session:   komodoSession,
		Port:      komodoPort,
		PublicURL: fmt.Sprintf("http://%s.localhost:18080", komodoId),
	})
	defer komodoRegistry.KomodoRemove(komodoId)

	<-komodoSession.CloseChan()
}

// ---- komodo-server simplificado (HTTP público) ----

func komodoStartPublicHTTPServer(komodoCtx context.Context, komodoAddr string, komodoRegistry *tunnel.Registry) {
	komodoProxy := &testProxy{registry: komodoRegistry}
	komodoSrv := &http.Server{Addr: komodoAddr, Handler: komodoProxy}
	go komodoSrv.ListenAndServe()
	go func() {
		<-komodoCtx.Done()
		komodoSrv.Close()
	}()
}

type testProxy struct {
	registry *tunnel.Registry
}

func (komodoP *testProxy) ServeHTTP(komodoW http.ResponseWriter, komodoR *http.Request) {
	komodoHost := komodoR.Host
	if komodoH, _, komodoErr := net.SplitHostPort(komodoHost); komodoErr == nil {
		komodoHost = komodoH
	}

	// En test local, permitir acceso directo por IP
	komodoId := ""
	if strings.HasSuffix(komodoHost, ".localhost") {
		komodoId = strings.TrimSuffix(komodoHost, ".localhost")
	} else if komodoHost == "127.0.0.1" || komodoHost == "localhost" {
		komodoId = "testws01" // túnel de test
	}

	if komodoId == "" {
		http.Error(komodoW, "not found", http.StatusNotFound)
		return
	}

	komodoEntry, komodoOk := komodoP.registry.KomodoGet(komodoId)
	if !komodoOk {
		http.Error(komodoW, "tunnel unavailable", http.StatusNotFound)
		return
	}

	komodoStream, komodoErr := komodoEntry.Session.Open()
	if komodoErr != nil {
		http.Error(komodoW, "tunnel error", http.StatusBadGateway)
		return
	}
	defer komodoStream.Close()

	if komodoIsUpgradeRequest(komodoR) {
		komodoHandleUpgrade(komodoW, komodoR, komodoStream)
		return
	}

	if komodoErr := komodoR.Write(komodoStream); komodoErr != nil {
		http.Error(komodoW, "forward error", http.StatusBadGateway)
		return
	}
	komodoResp, komodoErr := http.ReadResponse(bufio.NewReader(komodoStream), komodoR)
	if komodoErr != nil {
		http.Error(komodoW, "response error", http.StatusBadGateway)
		return
	}
	defer komodoResp.Body.Close()
	for komodoK, komodoVals := range komodoResp.Header {
		for _, komodoV := range komodoVals {
			komodoW.Header().Add(komodoK, komodoV)
		}
	}
	komodoW.WriteHeader(komodoResp.StatusCode)
	io.Copy(komodoW, komodoResp.Body)
}

// ---- Cliente komodo simplificado ----

func komodoConnectClient(komodoServerAddr, komodoLocalPort string) (*yamux.Session, string, error) {
	komodoConn, komodoErr := net.Dial("tcp", komodoServerAddr)
	if komodoErr != nil {
		return nil, "", komodoErr
	}
	fmt.Fprintf(komodoConn, "PORT %s\n", komodoLocalPort)

	komodoBuf := make([]byte, 256)
	komodoN, komodoErr := komodoConn.Read(komodoBuf)
	if komodoErr != nil {
		return nil, "", komodoErr
	}
	komodoFields := strings.Fields(string(komodoBuf[:komodoN]))
	if len(komodoFields) < 3 || komodoFields[0] != "OK" {
		return nil, "", fmt.Errorf("handshake failed: %s", string(komodoBuf[:komodoN]))
	}
	komodoId := komodoFields[1]

	komodoSession, komodoErr := yamux.Client(komodoConn, yamux.DefaultConfig())
	if komodoErr != nil {
		return nil, "", komodoErr
	}
	return komodoSession, komodoId, nil
}

func komodoProxyToLocal(komodoStream net.Conn, komodoPort string) {
	defer komodoStream.Close()
	komodoLocal, komodoErr := net.Dial("tcp", "localhost:"+komodoPort)
	if komodoErr != nil {
		return
	}
	defer komodoLocal.Close()

	tunnel.KomodoProxy(komodoLocal, komodoStream)
}

// ---- Helpers ----

func komodoIsUpgradeRequest(komodoR *http.Request) bool {
	return strings.ToLower(komodoR.Header.Get("Upgrade")) != "" ||
		strings.ToLower(komodoR.Header.Get("Connection")) == "upgrade" ||
		komodoR.Method == http.MethodConnect
}

func komodoHandleUpgrade(komodoW http.ResponseWriter, komodoR *http.Request, komodoStream net.Conn) {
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
	defer komodoStream.Close()

	if komodoErr := komodoR.Write(komodoStream); komodoErr != nil {
		return
	}
	if komodoBufrw.Reader.Buffered() > 0 {
		komodoData, _ := komodoBufrw.Reader.Peek(komodoBufrw.Reader.Buffered())
		komodoStream.Write(komodoData)
	}

	tunnel.KomodoProxy(komodoConn, komodoStream)
}

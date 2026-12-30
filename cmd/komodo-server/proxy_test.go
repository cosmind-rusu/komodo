package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/hashicorp/yamux"
)

// komodoFakeClient simula el cliente komodo: levanta el extremo yamux que acepta
// streams, lee la petición HTTP reenviada y responde con respFn.
func komodoFakeClient(komodoT *testing.T, komodoRegistry *tunnel.Registry, komodoId string, komodoRespFn func(*http.Request) *http.Response) {
	komodoT.Helper()

	komodoSrvConn, komodoCliConn := net.Pipe()

	// El proxy llama entry.Session.Open(); ese extremo es el "servidor" yamux.
	komodoServerSession, komodoErr := yamux.Server(komodoSrvConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatalf("yamux.Server: %v", komodoErr)
	}
	komodoClientSession, komodoErr := yamux.Client(komodoCliConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatalf("yamux.Client: %v", komodoErr)
	}

	komodoRegistry.KomodoAdd(komodoId, &tunnel.TunnelEntry{
		Session:   komodoServerSession,
		Type:      tunnel.KomodoTunnelHTTP,
		Port:      "3000",
		PublicURL: "http://" + komodoId + ".example.com",
		ClientIP:  "127.0.0.1",
		CreatedAt: time.Now(),
	})

	go func() {
		for {
			komodoStream, komodoErr := komodoClientSession.Accept()
			if komodoErr != nil {
				return
			}
			go func(komodoS net.Conn) {
				defer komodoS.Close()
				komodoReq, komodoErr := http.ReadRequest(bufio.NewReader(komodoS))
				if komodoErr != nil {
					return
				}
				komodoResp := komodoRespFn(komodoReq)
				komodoResp.Write(komodoS)
			}(komodoStream)
		}
	}()

	komodoT.Cleanup(func() {
		komodoClientSession.Close()
		komodoServerSession.Close()
		komodoRegistry.KomodoRemove(komodoId)
	})
}

func komodoOkResponse(komodoBody string) func(*http.Request) *http.Response {
	return func(komodoR *http.Request) *http.Response {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Proto:         "HTTP/1.1",
			ProtoMajor:    1,
			ProtoMinor:    1,
			Header:        http.Header{"Content-Type": []string{"text/plain"}},
			Body:          io.NopCloser(strings.NewReader(komodoBody)),
			ContentLength: int64(len(komodoBody)),
		}
	}
}

func TestKomodoProxyForwardsRequestAndResponse(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoFakeClient(komodoT, komodoRegistry, "abc123", komodoOkResponse("hello from local"))

	komodoProxy := komodoNewHTTPProxy("example.com", komodoRegistry)

	komodoReq := httptest.NewRequest(http.MethodGet, "http://abc123.example.com/path", nil)
	komodoReq.Host = "abc123.example.com"
	komodoRec := httptest.NewRecorder()

	komodoProxy.ServeHTTP(komodoRec, komodoReq)

	if komodoRec.Code != http.StatusOK {
		komodoT.Fatalf("status = %d, want 200", komodoRec.Code)
	}
	if komodoGot := komodoRec.Body.String(); komodoGot != "hello from local" {
		komodoT.Fatalf("body = %q, want %q", komodoGot, "hello from local")
	}
	if komodoCt := komodoRec.Header().Get("Content-Type"); komodoCt != "text/plain" {
		komodoT.Fatalf("Content-Type = %q, want text/plain", komodoCt)
	}
}

func TestKomodoProxyPropagatesStatusAndHeaders(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoFakeClient(komodoT, komodoRegistry, "sub", func(komodoR *http.Request) *http.Response {
		return &http.Response{
			StatusCode:    http.StatusTeapot,
			Proto:         "HTTP/1.1",
			ProtoMajor:    1,
			ProtoMinor:    1,
			Header:        http.Header{"X-Custom": []string{"yes"}},
			Body:          io.NopCloser(strings.NewReader("")),
			ContentLength: 0,
		}
	})

	komodoProxy := komodoNewHTTPProxy("example.com", komodoRegistry)

	komodoReq := httptest.NewRequest(http.MethodPost, "http://sub.example.com/", nil)
	komodoReq.Host = "sub.example.com"
	komodoRec := httptest.NewRecorder()

	komodoProxy.ServeHTTP(komodoRec, komodoReq)

	if komodoRec.Code != http.StatusTeapot {
		komodoT.Fatalf("status = %d, want 418", komodoRec.Code)
	}
	if komodoRec.Header().Get("X-Custom") != "yes" {
		komodoT.Fatalf("X-Custom header not propagated")
	}
}

func TestKomodoProxyUnknownTunnelReturns404(komodoT *testing.T) {
	komodoProxy := komodoNewHTTPProxy("example.com", tunnel.KomodoNewRegistry())

	komodoReq := httptest.NewRequest(http.MethodGet, "http://nope.example.com/", nil)
	komodoReq.Host = "nope.example.com"
	komodoRec := httptest.NewRecorder()

	komodoProxy.ServeHTTP(komodoRec, komodoReq)

	if komodoRec.Code != http.StatusNotFound {
		komodoT.Fatalf("status = %d, want 404", komodoRec.Code)
	}
}

func TestKomodoProxyMissingSubdomainReturns400(komodoT *testing.T) {
	komodoProxy := komodoNewHTTPProxy("example.com", tunnel.KomodoNewRegistry())

	komodoReq := httptest.NewRequest(http.MethodGet, "http://other-domain.com/", nil)
	komodoReq.Host = "other-domain.com"
	komodoRec := httptest.NewRecorder()

	komodoProxy.ServeHTTP(komodoRec, komodoReq)

	if komodoRec.Code != http.StatusBadRequest {
		komodoT.Fatalf("status = %d, want 400", komodoRec.Code)
	}
}

func TestKomodoProxyRootHostServesDashboard(komodoT *testing.T) {
	komodoProxy := komodoNewHTTPProxy("example.com", tunnel.KomodoNewRegistry())
	komodoProxy.authToken = "secret"

	komodoReq := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	komodoReq.Host = "example.com"
	komodoReq.SetBasicAuth("komodo", "secret")
	komodoRec := httptest.NewRecorder()

	komodoProxy.ServeHTTP(komodoRec, komodoReq)

	if komodoRec.Code != http.StatusOK {
		komodoT.Fatalf("status = %d, want 200", komodoRec.Code)
	}
	if komodoCt := komodoRec.Header().Get("Content-Type"); !strings.HasPrefix(komodoCt, "text/html") {
		komodoT.Fatalf("Content-Type = %q, want text/html", komodoCt)
	}
	if !strings.Contains(komodoRec.Body.String(), "Komodo Tunnel") {
		komodoT.Fatalf("dashboard body does not contain 'Komodo Tunnel'")
	}
}

func TestKomodoProxyTunnelsJSONEndpoint(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoFakeClient(komodoT, komodoRegistry, "json1", komodoOkResponse("x"))

	komodoProxy := komodoNewHTTPProxy("example.com", komodoRegistry)
	komodoProxy.authToken = "secret"
	komodoReq := httptest.NewRequest(http.MethodGet, "http://example.com/_komodo/tunnels", nil)
	komodoReq.Host = "example.com"
	komodoReq.Header.Set("Authorization", "Bearer secret")
	komodoRec := httptest.NewRecorder()

	komodoProxy.ServeHTTP(komodoRec, komodoReq)

	if komodoRec.Code != http.StatusOK {
		komodoT.Fatalf("status = %d, want 200", komodoRec.Code)
	}
	if komodoCt := komodoRec.Header().Get("Content-Type"); komodoCt != "application/json" {
		komodoT.Fatalf("Content-Type = %q, want application/json", komodoCt)
	}
	komodoBody := komodoRec.Body.String()
	if !strings.Contains(komodoBody, "json1") {
		komodoT.Fatalf("JSON does not contain tunnel id, got: %s", komodoBody)
	}
	if strings.Contains(komodoBody, "client_ip") || strings.Contains(komodoBody, "\"port\"") {
		komodoT.Fatalf("JSON exposes operational metadata: %s", komodoBody)
	}
	if komodoRec.Header().Get("Access-Control-Allow-Origin") != "" {
		komodoT.Fatal("JSON endpoint must not enable cross-origin access")
	}
}

// komodoFakeRawClient es como komodoFakeClient pero deja que el test maneje el stream a
// pelo: sirve para respuestas en streaming y para upgrades (101).
func komodoFakeRawClient(komodoT *testing.T, komodoRegistry *tunnel.Registry, komodoId string, komodoHandle func(net.Conn)) {
	komodoT.Helper()

	komodoSrvConn, komodoCliConn := net.Pipe()

	komodoServerSession, komodoErr := yamux.Server(komodoSrvConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatalf("yamux.Server: %v", komodoErr)
	}
	komodoClientSession, komodoErr := yamux.Client(komodoCliConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatalf("yamux.Client: %v", komodoErr)
	}

	komodoRegistry.KomodoAdd(komodoId, &tunnel.TunnelEntry{
		Session:   komodoServerSession,
		Type:      tunnel.KomodoTunnelHTTP,
		Port:      "3000",
		PublicURL: "http://" + komodoId + ".example.com",
		ClientIP:  "127.0.0.1",
		CreatedAt: time.Now(),
	})

	go func() {
		for {
			komodoStream, komodoErr := komodoClientSession.Accept()
			if komodoErr != nil {
				return
			}
			go komodoHandle(komodoStream)
		}
	}()

	komodoT.Cleanup(func() {
		komodoClientSession.Close()
		komodoServerSession.Close()
		komodoRegistry.KomodoRemove(komodoId)
	})
}

// TestProxyStreamsResponseWithoutBuffering cubre el fallo por el que una
// respuesta SSE no llegaba al cliente hasta acumular 4 KB o terminar: el
// proxy copiaba el cuerpo sin hacer Flush.
func TestKomodoProxyStreamsResponseWithoutBuffering(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoSecondChunk := make(chan struct{})

	komodoFakeRawClient(komodoT, komodoRegistry, "sse", func(komodoS net.Conn) {
		defer komodoS.Close()
		if _, komodoErr := http.ReadRequest(bufio.NewReader(komodoS)); komodoErr != nil {
			return
		}
		io.WriteString(komodoS, "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\n\r\n")
		io.WriteString(komodoS, "data: uno\n\n")
		// El segundo trozo no sale hasta que el test confirme que ya recibió
		// el primero; si el proxy bufferizara, el test se quedaría aquí.
		<-komodoSecondChunk
		io.WriteString(komodoS, "data: dos\n\n")
	})

	komodoSrv := httptest.NewServer(komodoNewHTTPProxy("example.com", komodoRegistry))
	defer komodoSrv.Close()

	komodoReq, komodoErr := http.NewRequest(http.MethodGet, komodoSrv.URL+"/stream", nil)
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoReq.Host = "sse.example.com"

	komodoResp, komodoErr := http.DefaultClient.Do(komodoReq)
	if komodoErr != nil {
		komodoT.Fatalf("request: %v", komodoErr)
	}
	defer komodoResp.Body.Close()

	type readResult struct {
		line string
		err  error
	}
	komodoLines := make(chan readResult, 2)
	komodoReader := bufio.NewReader(komodoResp.Body)
	go func() {
		for komodoI := 0; komodoI < 2; komodoI++ {
			komodoLine, komodoErr := komodoReader.ReadString('\n')
			komodoLines <- readResult{line: komodoLine, err: komodoErr}
			if komodoErr != nil {
				return
			}
		}
	}()

	select {
	case komodoGot := <-komodoLines:
		if komodoGot.err != nil {
			komodoT.Fatalf("primer chunk: %v", komodoGot.err)
		}
		if strings.TrimSpace(komodoGot.line) != "data: uno" {
			komodoT.Fatalf("primer chunk = %q, want %q", komodoGot.line, "data: uno")
		}
	case <-time.After(3 * time.Second):
		komodoT.Fatal("el primer chunk no llegó: la respuesta se está bufferizando")
	}

	close(komodoSecondChunk)

	select {
	case komodoGot := <-komodoLines:
		if komodoGot.err != nil {
			komodoT.Fatalf("segundo chunk: %v", komodoGot.err)
		}
		if strings.TrimSpace(komodoGot.line) != "" && strings.TrimSpace(komodoGot.line) != "data: dos" {
			komodoT.Fatalf("segundo chunk inesperado: %q", komodoGot.line)
		}
	case <-time.After(3 * time.Second):
		komodoT.Fatal("el segundo chunk no llegó")
	}
}

// TestProxyAddsForwardedHeaders comprueba que la app local recibe las
// cabeceras X-Forwarded-*, necesarias para que genere URLs correctas cuando
// el servidor público termina TLS.
func TestKomodoProxyAddsForwardedHeaders(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoGot := make(chan http.Header, 1)

	komodoFakeRawClient(komodoT, komodoRegistry, "fwd", func(komodoS net.Conn) {
		defer komodoS.Close()
		komodoReq, komodoErr := http.ReadRequest(bufio.NewReader(komodoS))
		if komodoErr != nil {
			return
		}
		komodoReq.Header.Set("X-Seen-Host", komodoReq.Host)
		komodoGot <- komodoReq.Header
		io.WriteString(komodoS, "HTTP/1.1 204 No Content\r\nContent-Length: 0\r\n\r\n")
	})

	komodoProxy := komodoNewHTTPProxy("example.com", komodoRegistry)
	komodoReq := httptest.NewRequest(http.MethodGet, "http://fwd.example.com/x", nil)
	komodoReq.Host = "fwd.example.com"
	komodoReq.RemoteAddr = "203.0.113.7:1234"
	komodoReq.Header.Set("X-Forwarded-For", "1.2.3.4") // debe ser sustituida, no heredada a ciegas
	komodoRec := httptest.NewRecorder()

	komodoProxy.ServeHTTP(komodoRec, komodoReq)

	select {
	case komodoH := <-komodoGot:
		if komodoH.Get("X-Forwarded-Proto") != "http" {
			komodoT.Fatalf("X-Forwarded-Proto = %q, want http", komodoH.Get("X-Forwarded-Proto"))
		}
		if komodoH.Get("X-Forwarded-Host") != "fwd.example.com" {
			komodoT.Fatalf("X-Forwarded-Host = %q", komodoH.Get("X-Forwarded-Host"))
		}
		if !strings.HasSuffix(komodoH.Get("X-Forwarded-For"), "203.0.113.7") {
			komodoT.Fatalf("X-Forwarded-For = %q, want que acabe en la IP real", komodoH.Get("X-Forwarded-For"))
		}
		if komodoH.Get("X-Seen-Host") != "fwd.example.com" {
			komodoT.Fatalf("Host visto por la app = %q, want fwd.example.com", komodoH.Get("X-Seen-Host"))
		}
	case <-time.After(3 * time.Second):
		komodoT.Fatal("la petición no llegó al cliente falso")
	}
}

// TestProxyWebSocketUpgrade cubre el camino de upgrade (101), que ahora
// gestiona ReverseProxy en lugar del hijack manual.
func TestKomodoProxyWebSocketUpgrade(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()

	komodoFakeRawClient(komodoT, komodoRegistry, "ws", func(komodoS net.Conn) {
		defer komodoS.Close()
		if _, komodoErr := http.ReadRequest(bufio.NewReader(komodoS)); komodoErr != nil {
			return
		}
		io.WriteString(komodoS, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		io.Copy(komodoS, komodoS) // eco de bytes crudos
	})

	komodoSrv := httptest.NewServer(komodoNewHTTPProxy("example.com", komodoRegistry))
	defer komodoSrv.Close()

	komodoConn, komodoErr := net.Dial("tcp", strings.TrimPrefix(komodoSrv.URL, "http://"))
	if komodoErr != nil {
		komodoT.Fatalf("dial: %v", komodoErr)
	}
	defer komodoConn.Close()
	komodoConn.SetDeadline(time.Now().Add(5 * time.Second))

	io.WriteString(komodoConn, "GET /ws HTTP/1.1\r\nHost: ws.example.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")

	komodoBr := bufio.NewReader(komodoConn)
	komodoResp, komodoErr := http.ReadResponse(komodoBr, nil)
	if komodoErr != nil {
		komodoT.Fatalf("leer respuesta: %v", komodoErr)
	}
	if komodoResp.StatusCode != http.StatusSwitchingProtocols {
		komodoT.Fatalf("status = %d, want 101", komodoResp.StatusCode)
	}

	io.WriteString(komodoConn, "ping")
	komodoBuf := make([]byte, 4)
	if _, komodoErr := io.ReadFull(komodoBr, komodoBuf); komodoErr != nil {
		komodoT.Fatalf("leer eco: %v", komodoErr)
	}
	if string(komodoBuf) != "ping" {
		komodoT.Fatalf("eco = %q, want ping", komodoBuf)
	}
}

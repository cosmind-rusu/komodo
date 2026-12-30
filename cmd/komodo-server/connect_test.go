package main

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
	"github.com/cosmind-rusu/komodo/web"
	"github.com/hashicorp/yamux"
)

func komodoNewCONNECTTestEntry(komodoT *testing.T, komodoRegistry *tunnel.Registry) *tunnel.TunnelEntry {
	komodoT.Helper()
	komodoServerConn, komodoClientConn := net.Pipe()
	komodoServerSession, komodoErr := yamux.Server(komodoServerConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoClientSession, komodoErr := yamux.Client(komodoClientConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoEntry := &tunnel.TunnelEntry{
		Session:           komodoServerSession,
		Type:              tunnel.KomodoTunnelHTTP,
		StreamLimit:       tunnel.KomodoNewStreamLimiter(1),
		GlobalStreamLimit: tunnel.KomodoNewStreamLimiter(1),
	}
	komodoRegistry.KomodoAdd("app", komodoEntry)
	go func() {
		for {
			komodoStream, komodoErr := komodoClientSession.Accept()
			if komodoErr != nil {
				return
			}
			go func() {
				defer komodoStream.Close()
				komodoReq, komodoErr := http.ReadRequest(bufio.NewReader(komodoStream))
				if komodoErr != nil || komodoReq.Method == http.MethodConnect {
					return
				}
				_, _ = io.WriteString(komodoStream, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
			}()
		}
	}()
	komodoT.Cleanup(func() {
		_ = komodoClientSession.Close()
		_ = komodoServerSession.Close()
		komodoRegistry.KomodoRemove("app")
	})
	return komodoEntry
}

func TestKomodoHTTP2CONNECTReleasesStreamForNextRequest(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()
	komodoEntry := komodoNewCONNECTTestEntry(komodoT, komodoRegistry)
	komodoProxy := komodoNewHTTPProxy("example.com", komodoRegistry)
	komodoServer := httptest.NewUnstartedServer(komodoProxy)
	komodoServer.EnableHTTP2 = true
	komodoServer.StartTLS()
	defer komodoServer.Close()
	komodoClient := komodoServer.Client()
	komodoClient.Timeout = 2 * time.Second

	for komodoCycle := 0; komodoCycle < 4; komodoCycle++ {
		komodoReq, komodoErr := http.NewRequest(http.MethodConnect, komodoServer.URL+"/", nil)
		if komodoErr != nil {
			komodoT.Fatal(komodoErr)
		}
		komodoReq.Host = "app.example.com"
		komodoResp, komodoErr := komodoClient.Do(komodoReq)
		if komodoErr != nil {
			komodoT.Fatalf("cycle %d CONNECT: %v", komodoCycle, komodoErr)
		}
		_ = komodoResp.Body.Close()
		if komodoResp.StatusCode != http.StatusInternalServerError {
			komodoT.Fatalf("cycle %d CONNECT status = %d, want 500", komodoCycle, komodoResp.StatusCode)
		}
		if komodoResp.ProtoMajor != 2 {
			komodoT.Fatalf("cycle %d used HTTP/%d, want HTTP/2", komodoCycle, komodoResp.ProtoMajor)
		}

		komodoOrdinary, komodoErr := http.NewRequest(http.MethodGet, komodoServer.URL+"/ordinary", nil)
		if komodoErr != nil {
			komodoT.Fatal(komodoErr)
		}
		komodoOrdinary.Host = "app.example.com"
		komodoResp, komodoErr = komodoClient.Do(komodoOrdinary)
		if komodoErr != nil {
			komodoT.Fatalf("cycle %d ordinary request after CONNECT: %v", komodoCycle, komodoErr)
		}
		komodoBody, komodoErr := io.ReadAll(komodoResp.Body)
		_ = komodoResp.Body.Close()
		if komodoErr != nil {
			komodoT.Fatal(komodoErr)
		}
		if komodoResp.StatusCode != http.StatusOK || string(komodoBody) != "ok" {
			komodoT.Fatalf("cycle %d ordinary response = %d %q", komodoCycle, komodoResp.StatusCode, komodoBody)
		}
		komodoProxy.komodoTransportFor(komodoEntry).CloseIdleConnections()
	}
}

func TestKomodoCONNECTErrorsReleaseStreamForNextRequest(komodoT *testing.T) {
	for _, komodoTest := range []struct {
		name      string
		newWriter func() http.ResponseWriter
	}{
		{name: "without hijacker", newWriter: func() http.ResponseWriter { return httptest.NewRecorder() }},
		{name: "hijack failure", newWriter: func() http.ResponseWriter {
			return &failingHijackWriter{ResponseRecorder: httptest.NewRecorder()}
		}},
	} {
		komodoT.Run(komodoTest.name, func(komodoT *testing.T) {
			komodoRegistry := tunnel.KomodoNewRegistry()
			komodoEntry := komodoNewCONNECTTestEntry(komodoT, komodoRegistry)
			komodoProxy := komodoNewHTTPProxy("example.com", komodoRegistry)
			for komodoCycle := 0; komodoCycle < 4; komodoCycle++ {
				komodoReq := httptest.NewRequest(http.MethodConnect, "http://app.example.com/", nil)
				komodoReq.Host = "app.example.com"
				komodoProxy.ServeHTTP(komodoTest.newWriter(), komodoReq)

				komodoOrdinary := httptest.NewRequest(http.MethodGet, "http://app.example.com/ordinary", nil)
				komodoOrdinary.Host = "app.example.com"
				komodoRec := httptest.NewRecorder()
				komodoProxy.ServeHTTP(komodoRec, komodoOrdinary)
				if komodoRec.Code != http.StatusOK || komodoRec.Body.String() != "ok" {
					komodoT.Fatalf("cycle %d ordinary response = %d %q", komodoCycle, komodoRec.Code, komodoRec.Body.String())
				}
				komodoProxy.komodoTransportFor(komodoEntry).CloseIdleConnections()
			}
		})
	}
}

type failingHijackWriter struct {
	*httptest.ResponseRecorder
}

func (komodoW *failingHijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, errors.New("forced hijack failure")
}

func TestKomodoDashboardUsesSafeDOMRendering(komodoT *testing.T) {
	for _, komodoForbidden := range []string{"innerHTML", "insertAdjacentHTML", "document.write", "html+="} {
		if strings.Contains(web.KomodoDashboardHTML, komodoForbidden) {
			komodoT.Fatalf("dashboard contains dynamic HTML sink %q", komodoForbidden)
		}
	}
	for _, komodoRequired := range []string{"document.createElement", "textContent", "replaceChildren", "komodoParsed.protocol==='http:'", "komodoParsed.protocol==='https:'", "komodoParsed.protocol==='tcp:'"} {
		if !strings.Contains(web.KomodoDashboardHTML, komodoRequired) {
			komodoT.Fatalf("dashboard lacks safe rendering construct %q", komodoRequired)
		}
	}
}

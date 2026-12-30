package tunnel

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestKomodoStreamLimitSurvivesHalfClose(komodoT *testing.T) {
	komodoServerConn, komodoClientConn := net.Pipe()
	komodoServerSession, komodoErr := yamux.Server(komodoServerConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoClientSession, komodoErr := yamux.Client(komodoClientConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoServerSession.Close()
	defer komodoClientSession.Close()

	komodoEntry := &TunnelEntry{Session: komodoClientSession, StreamLimit: KomodoNewStreamLimiter(1)}
	komodoFirst, komodoErr := komodoEntry.KomodoOpenStream()
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if _, komodoErr := komodoEntry.KomodoOpenStream(); !errors.Is(komodoErr, KomodoErrStreamLimit) {
		komodoT.Fatalf("second stream error = %v, want ErrStreamLimit", komodoErr)
	}
	komodoCw, komodoOk := komodoFirst.(interface{ CloseWrite() error })
	if !komodoOk {
		komodoT.Fatal("limited stream does not expose CloseWrite")
	}
	if komodoErr := komodoCw.CloseWrite(); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if _, komodoErr := komodoEntry.KomodoOpenStream(); !errors.Is(komodoErr, KomodoErrStreamLimit) {
		komodoT.Fatalf("half-close released the stream slot: %v", komodoErr)
	}
	_ = komodoFirst.Close()
	komodoSecond, komodoErr := komodoEntry.KomodoOpenStream()
	if komodoErr != nil {
		komodoT.Fatalf("full close did not release the stream slot: %v", komodoErr)
	}
	_ = komodoSecond.Close()
}

func TestKomodoProxyHalfCloseAllowsResponseAfterRequestEOF(komodoT *testing.T) {
	komodoPublicClient, komodoPublicProxy := komodoTcpConnPair(komodoT)
	komodoBackendClient, komodoBackendProxy := komodoTcpConnPair(komodoT)
	komodoProxyDone := make(chan struct{})
	go func() {
		KomodoProxy(komodoPublicProxy, komodoBackendProxy)
		close(komodoProxyDone)
	}()

	_, _ = io.WriteString(komodoPublicClient, "request")
	if komodoErr := komodoPublicClient.CloseWrite(); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	_ = komodoBackendClient.SetReadDeadline(time.Now().Add(time.Second))
	komodoRequest, komodoErr := io.ReadAll(komodoBackendClient)
	if komodoErr != nil {
		komodoT.Fatalf("backend did not receive request EOF: %v", komodoErr)
	}
	if string(komodoRequest) != "request" {
		komodoT.Fatalf("request = %q", komodoRequest)
	}
	_, _ = io.WriteString(komodoBackendClient, "response")
	if komodoErr := komodoBackendClient.CloseWrite(); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	_ = komodoPublicClient.SetReadDeadline(time.Now().Add(time.Second))
	komodoResponse, komodoErr := io.ReadAll(komodoPublicClient)
	if komodoErr != nil {
		komodoT.Fatalf("public client did not receive response EOF: %v", komodoErr)
	}
	if string(komodoResponse) != "response" {
		komodoT.Fatalf("response = %q", komodoResponse)
	}
	_ = komodoPublicClient.Close()
	_ = komodoBackendClient.Close()
	select {
	case <-komodoProxyDone:
	case <-time.After(time.Second):
		komodoT.Fatal("proxy did not finish after both half-closes")
	}
}

func komodoTcpConnPair(komodoT *testing.T) (*net.TCPConn, *net.TCPConn) {
	komodoT.Helper()
	komodoListener, komodoErr := net.ListenTCP("tcp", &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoListener.Close()
	komodoClient, komodoErr := net.DialTCP("tcp", nil, komodoListener.Addr().(*net.TCPAddr))
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoServer, komodoErr := komodoListener.AcceptTCP()
	if komodoErr != nil {
		_ = komodoClient.Close()
		komodoT.Fatal(komodoErr)
	}
	return komodoClient, komodoServer
}

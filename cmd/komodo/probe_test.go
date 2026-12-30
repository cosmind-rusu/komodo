package main

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestKomodoProbeReleasesSequentialService(komodoT *testing.T) {
	komodoListener, komodoErr := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoListener.Close()
	_, komodoPort, komodoErr := net.SplitHostPort(komodoListener.Addr().String())
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if komodoErr := komodoProbeLocalPort(komodoPort); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}

	// A sequential service waits for EOF before accepting the next connection.
	komodoDeadline := time.Now().Add(2 * time.Second)
	komodoListener.SetDeadline(komodoDeadline)
	komodoProbe, komodoErr := komodoListener.Accept()
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoProbe.Close()
	komodoProbe.SetReadDeadline(komodoDeadline)
	if komodoN, komodoErr := komodoProbe.Read(make([]byte, 1)); komodoN != 0 || komodoErr != io.EOF {
		komodoT.Fatalf("probe read = (%d, %v), want (0, EOF)", komodoN, komodoErr)
	}

	komodoVisitor, komodoStream := net.Pipe()
	defer komodoVisitor.Close()
	go komodoProxyToLocal(komodoStream, komodoPort)
	komodoService, komodoErr := komodoListener.Accept()
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	defer komodoService.Close()
	komodoService.SetWriteDeadline(komodoDeadline)
	if _, komodoErr := io.WriteString(komodoService, "ok"); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	komodoVisitor.SetReadDeadline(komodoDeadline)
	komodoReply := make([]byte, 2)
	if _, komodoErr := io.ReadFull(komodoVisitor, komodoReply); komodoErr != nil || string(komodoReply) != "ok" {
		komodoT.Fatalf("visitor reply = %q, err = %v", komodoReply, komodoErr)
	}
}

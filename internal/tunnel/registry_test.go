package tunnel

import (
	"net"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestKomodoRegistryAddGetRemove(komodoT *testing.T) {
	komodoR := KomodoNewRegistry()
	komodoE := &TunnelEntry{
		Port:      "3000",
		PublicURL: "http://test.localhost:8080",
		ClientIP:  "127.0.0.1",
		CreatedAt: time.Now(),
	}

	komodoR.KomodoAdd("abc123", komodoE)

	komodoGot, komodoOk := komodoR.KomodoGet("abc123")
	if !komodoOk {
		komodoT.Fatal("expected entry to exist")
	}
	if komodoGot.Port != "3000" {
		komodoT.Fatalf("expected port 3000, got %s", komodoGot.Port)
	}

	komodoR.KomodoRemove("abc123")
	_, komodoOk = komodoR.KomodoGet("abc123")
	if komodoOk {
		komodoT.Fatal("expected entry to be removed")
	}
}

func TestKomodoRegistryHas(komodoT *testing.T) {
	komodoR := KomodoNewRegistry()
	komodoR.KomodoAdd("foo", &TunnelEntry{Port: "8080", CreatedAt: time.Now()})

	if !komodoR.KomodoHas("foo") {
		komodoT.Error("expected Has(foo) = true")
	}
	if komodoR.KomodoHas("bar") {
		komodoT.Error("expected Has(bar) = false")
	}
}

func TestKomodoRegistryList(komodoT *testing.T) {
	komodoR := KomodoNewRegistry()
	komodoR.KomodoAdd("a", &TunnelEntry{Port: "1", PublicURL: "u1", ClientIP: "ip1", CreatedAt: time.Now()})
	komodoR.KomodoAdd("b", &TunnelEntry{Port: "2", PublicURL: "u2", ClientIP: "ip2", CreatedAt: time.Now()})

	komodoList := komodoR.KomodoList()
	if len(komodoList) != 2 {
		komodoT.Fatalf("expected 2 entries, got %d", len(komodoList))
	}
}

func TestKomodoRegistryConcurrent(komodoT *testing.T) {
	komodoR := KomodoNewRegistry()
	// Simular uso concurrente básico sin panic
	go komodoR.KomodoAdd("x", &TunnelEntry{Port: "1", CreatedAt: time.Now()})
	go komodoR.KomodoAdd("y", &TunnelEntry{Port: "2", CreatedAt: time.Now()})
	go func() { komodoR.KomodoGet("x") }()
	go func() { komodoR.KomodoList() }()
	time.Sleep(50 * time.Millisecond)
}

func TestKomodoRegistryAddIfAbsent(komodoT *testing.T) {
	komodoR := KomodoNewRegistry()
	if !komodoR.KomodoAddIfAbsent("dup", &TunnelEntry{Port: "1", CreatedAt: time.Now()}) {
		komodoT.Fatal("first AddIfAbsent should succeed")
	}
	if komodoR.KomodoAddIfAbsent("dup", &TunnelEntry{Port: "2", CreatedAt: time.Now()}) {
		komodoT.Fatal("second AddIfAbsent with the same ID should fail")
	}
	komodoGot, komodoOk := komodoR.KomodoGet("dup")
	if !komodoOk {
		komodoT.Fatal("expected entry to exist")
	}
	if komodoGot.Port != "1" {
		komodoT.Fatalf("existing entry was overwritten: port = %s, want 1", komodoGot.Port)
	}
}

func TestKomodoRegistryCloseAll(komodoT *testing.T) {
	komodoR := KomodoNewRegistry()

	// Sesión yamux real sobre net.Pipe para comprobar que KomodoCloseAll la cierra.
	komodoSrvConn, komodoCliConn := net.Pipe()
	komodoServerSession, komodoErr := yamux.Server(komodoSrvConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatalf("yamux.Server: %v", komodoErr)
	}
	komodoClientSession, komodoErr := yamux.Client(komodoCliConn, yamux.DefaultConfig())
	if komodoErr != nil {
		komodoT.Fatalf("yamux.Client: %v", komodoErr)
	}
	defer komodoClientSession.Close()

	komodoR.KomodoAdd("t1", &TunnelEntry{Session: komodoServerSession, CreatedAt: time.Now()})
	komodoR.KomodoAdd("t2", &TunnelEntry{CreatedAt: time.Now()}) // sin sesión: no debe romper

	komodoR.KomodoCloseAll()

	select {
	case <-komodoServerSession.CloseChan():
	case <-time.After(2 * time.Second):
		komodoT.Fatal("CloseAll did not close the session")
	}
}

// Stub para satisfacer la compilación sin una sesión real.
var _ = yamux.Session{}

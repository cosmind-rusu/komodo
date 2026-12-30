package tunnel

import (
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

func TestKomodoGlobalStreamLimitSharedAcrossTunnels(komodoT *testing.T) {
	komodoGlobal := KomodoNewStreamLimiter(1)
	komodoFirstEntry := komodoNewStreamLimiterTestEntry(komodoT, komodoGlobal)
	komodoSecondEntry := komodoNewStreamLimiterTestEntry(komodoT, komodoGlobal)

	komodoFirst, komodoErr := komodoFirstEntry.KomodoOpenStream()
	if komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if _, komodoErr := komodoSecondEntry.KomodoOpenStream(); !errors.Is(komodoErr, KomodoErrStreamLimit) {
		komodoT.Fatalf("second tunnel stream error = %v, want ErrStreamLimit", komodoErr)
	}
	if komodoGot := len(komodoSecondEntry.StreamLimit.slots); komodoGot != 0 {
		komodoT.Fatalf("failed global acquire retained per-tunnel slot: %d", komodoGot)
	}
	if komodoErr := komodoFirst.(interface{ CloseWrite() error }).CloseWrite(); komodoErr != nil {
		komodoT.Fatal(komodoErr)
	}
	if komodoGot := len(komodoGlobal.slots); komodoGot != 1 {
		komodoT.Fatalf("CloseWrite released global slot: %d", komodoGot)
	}

	var komodoWg sync.WaitGroup
	for komodoI := 0; komodoI < 16; komodoI++ {
		komodoWg.Add(1)
		go func() {
			defer komodoWg.Done()
			_ = komodoFirst.Close()
		}()
	}
	komodoClosed := make(chan struct{})
	go func() {
		komodoWg.Wait()
		close(komodoClosed)
	}()
	select {
	case <-komodoClosed:
	case <-time.After(time.Second):
		komodoT.Fatal("concurrent stream closes deadlocked")
	}
	if komodoGot := len(komodoGlobal.slots); komodoGot != 0 {
		komodoT.Fatalf("global slots after repeated close = %d, want 0", komodoGot)
	}
	if komodoGot := len(komodoFirstEntry.StreamLimit.slots); komodoGot != 0 {
		komodoT.Fatalf("per-tunnel slots after repeated close = %d, want 0", komodoGot)
	}

	komodoSecond, komodoErr := komodoSecondEntry.KomodoOpenStream()
	if komodoErr != nil {
		komodoT.Fatalf("global slot was not recovered: %v", komodoErr)
	}
	_ = komodoSecond.Close()
	if komodoGot := len(komodoGlobal.slots); komodoGot != 0 {
		komodoT.Fatalf("global slot was not released by second stream: %d", komodoGot)
	}
}

func komodoNewStreamLimiterTestEntry(komodoT *testing.T, komodoGlobal *StreamLimiter) *TunnelEntry {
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
	komodoT.Cleanup(func() {
		_ = komodoClientSession.Close()
		_ = komodoServerSession.Close()
	})
	return &TunnelEntry{
		Session:           komodoClientSession,
		StreamLimit:       KomodoNewStreamLimiter(1),
		GlobalStreamLimit: komodoGlobal,
	}
}

package main

import (
	"testing"
	"time"

	"github.com/cosmind-rusu/komodo/internal/tunnel"
)

func TestKomodoConnRateAttemptLimiterBlocksBursts(komodoT *testing.T) {
	komodoL := komodoNewConnRateAttemptLimiter(3, time.Minute)

	for komodoI := 0; komodoI < 3; komodoI++ {
		if !komodoL.komodoAllow("1.2.3.4") {
			komodoT.Fatalf("attempt %d should be allowed within limit", komodoI)
		}
	}
	if komodoL.komodoAllow("1.2.3.4") {
		komodoT.Fatal("4th attempt within the window should be blocked")
	}
	if !komodoL.komodoAllow("5.6.7.8") {
		komodoT.Fatal("a different IP should have its own budget")
	}
}

func TestKomodoConnRateAttemptLimiterExpiresOldAttempts(komodoT *testing.T) {
	komodoL := komodoNewConnRateAttemptLimiter(1, 10*time.Millisecond)

	if !komodoL.komodoAllow("1.2.3.4") {
		komodoT.Fatal("first attempt should be allowed")
	}
	if komodoL.komodoAllow("1.2.3.4") {
		komodoT.Fatal("second attempt inside the window should be blocked")
	}
	time.Sleep(20 * time.Millisecond)
	if !komodoL.komodoAllow("1.2.3.4") {
		komodoT.Fatal("attempt after the window elapsed should be allowed again")
	}
}

func TestKomodoConnRateAttemptLimiterSweepRemovesStaleIPs(komodoT *testing.T) {
	komodoL := komodoNewConnRateAttemptLimiter(1, 10*time.Millisecond)
	komodoL.komodoAllow("1.2.3.4")
	time.Sleep(20 * time.Millisecond)

	komodoL.komodoSweep()

	komodoL.mu.Lock()
	_, komodoOk := komodoL.attempts["1.2.3.4"]
	komodoL.mu.Unlock()
	if komodoOk {
		komodoT.Fatal("sweep should have removed the stale IP entry")
	}
}

func TestKomodoNewUniqueIDAvoidsRegistryCollisions(komodoT *testing.T) {
	komodoRegistry := tunnel.KomodoNewRegistry()

	komodoId, komodoErr := komodoNewUniqueID(komodoRegistry)
	if komodoErr != nil {
		komodoT.Fatalf("unexpected error: %v", komodoErr)
	}
	if komodoId == "" {
		komodoT.Fatal("expected a non-empty id")
	}

	// Ocupa el ID recién generado para forzar que la próxima llamada lo evite.
	komodoRegistry.KomodoAdd(komodoId, &tunnel.TunnelEntry{})

	komodoSecond, komodoErr := komodoNewUniqueID(komodoRegistry)
	if komodoErr != nil {
		komodoT.Fatalf("unexpected error: %v", komodoErr)
	}
	if komodoSecond == komodoId {
		komodoT.Fatal("newUniqueID must not return an ID already present in the registry")
	}
}

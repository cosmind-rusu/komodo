package tunnel

import (
	"io"
	"net"
	"sync"
)

// KomodoProxy copies bytes in both directions and propagates EOF with CloseWrite.
// A yamux Close is a half-close until both peers close, so it is used when a
// connection does not expose CloseWrite directly.
func KomodoProxy(komodoA, komodoB net.Conn) {
	defer komodoA.Close()
	defer komodoB.Close()

	var komodoWg sync.WaitGroup
	komodoWg.Add(2)
	go func() {
		defer komodoWg.Done()
		_, _ = io.Copy(komodoA, komodoB)
		komodoCloseWrite(komodoA)
	}()
	go func() {
		defer komodoWg.Done()
		_, _ = io.Copy(komodoB, komodoA)
		komodoCloseWrite(komodoB)
	}()
	komodoWg.Wait()
}

func komodoCloseWrite(komodoConn net.Conn) {
	if komodoCw, komodoOk := komodoConn.(interface{ CloseWrite() error }); komodoOk {
		_ = komodoCw.CloseWrite()
		return
	}
	_ = komodoConn.Close()
}

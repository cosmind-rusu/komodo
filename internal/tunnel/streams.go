package tunnel

import (
	"errors"
	"fmt"
	"net"
	"sync"
)

var KomodoErrStreamLimit = errors.New("tunnel stream limit reached")

type StreamLimiter struct {
	slots chan struct{}
}

func KomodoNewStreamLimiter(komodoMax int) *StreamLimiter {
	if komodoMax <= 0 {
		return nil
	}
	return &StreamLimiter{slots: make(chan struct{}, komodoMax)}
}

func (komodoL *StreamLimiter) komodoAcquire() bool {
	if komodoL == nil {
		return true
	}
	select {
	case komodoL.slots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (komodoL *StreamLimiter) komodoRelease() {
	if komodoL == nil {
		return
	}
	select {
	case <-komodoL.slots:
	default:
	}
}

func (komodoE *TunnelEntry) KomodoOpenStream() (net.Conn, error) {
	if komodoE == nil || komodoE.Session == nil {
		return nil, fmt.Errorf("tunnel session is unavailable")
	}
	if !komodoE.StreamLimit.komodoAcquire() {
		return nil, KomodoErrStreamLimit
	}
	if !komodoE.GlobalStreamLimit.komodoAcquire() {
		komodoE.StreamLimit.komodoRelease()
		return nil, KomodoErrStreamLimit
	}
	komodoStream, komodoErr := komodoE.Session.Open()
	if komodoErr != nil {
		komodoE.StreamLimit.komodoRelease()
		komodoE.GlobalStreamLimit.komodoRelease()
		return nil, komodoErr
	}
	return &limitedStream{Conn: komodoStream, limit: komodoE.StreamLimit, globalLimit: komodoE.GlobalStreamLimit}, nil
}

type limitedStream struct {
	net.Conn
	limit       *StreamLimiter
	globalLimit *StreamLimiter
	once        sync.Once
}

func (komodoS *limitedStream) Close() error {
	komodoErr := komodoS.Conn.Close()
	komodoS.once.Do(func() {
		komodoS.limit.komodoRelease()
		komodoS.globalLimit.komodoRelease()
	})
	return komodoErr
}

// CloseWrite sends the yamux FIN without releasing the stream slot. The slot
// remains held while the opposite direction is still active.
func (komodoS *limitedStream) CloseWrite() error {
	return komodoS.Conn.Close()
}

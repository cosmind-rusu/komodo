package main

import (
	"net"
	"sync"
)

type connectionLimiter struct {
	slots chan struct{}
}

func komodoNewConnectionLimiter(komodoMax int) *connectionLimiter {
	return &connectionLimiter{slots: make(chan struct{}, komodoMax)}
}

func (komodoL *connectionLimiter) komodoAcquire() bool {
	select {
	case komodoL.slots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (komodoL *connectionLimiter) komodoRelease() {
	select {
	case <-komodoL.slots:
	default:
	}
}

type limitListener struct {
	net.Listener
	limiter *connectionLimiter
}

func komodoNewLimitListener(komodoListener net.Listener, komodoLimiter *connectionLimiter) net.Listener {
	return &limitListener{Listener: komodoListener, limiter: komodoLimiter}
}

func (komodoL *limitListener) Accept() (net.Conn, error) {
	for {
		komodoConn, komodoErr := komodoL.Listener.Accept()
		if komodoErr != nil {
			return nil, komodoErr
		}
		if !komodoL.limiter.komodoAcquire() {
			_ = komodoConn.Close()
			continue
		}
		return &limitedConn{Conn: komodoConn, limiter: komodoL.limiter}, nil
	}
}

type limitedConn struct {
	net.Conn
	limiter *connectionLimiter
	once    sync.Once
}

func (komodoC *limitedConn) Close() error {
	komodoErr := komodoC.Conn.Close()
	komodoC.once.Do(komodoC.limiter.komodoRelease)
	return komodoErr
}

package tunnel

import (
	"io"
	"net"
)

// KomodoControlALPN identifies the TLS control protocol used by both peers.
const KomodoControlALPN = "komodo/1"

// BufConn wraps a net.Conn con un io.Reader ya existente para que
// los bytes bufferizados durante el handshake no se pierdan al pasar
// la conexión a yamux.
type BufConn struct {
	net.Conn
	r io.Reader
}

func KomodoNewBufConn(komodoConn net.Conn, komodoR io.Reader) *BufConn {
	return &BufConn{Conn: komodoConn, r: komodoR}
}

func (komodoC *BufConn) Read(komodoB []byte) (int, error) {
	return komodoC.r.Read(komodoB)
}

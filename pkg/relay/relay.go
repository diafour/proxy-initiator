package relay

import (
	"io"
	"net"
	"sync"
)

// Relay copies data bidirectionally between a and b, blocking until both
// directions are done.
func Relay(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer halfClose(b)
		io.Copy(b, a) //nolint:errcheck
	}()
	go func() {
		defer wg.Done()
		defer halfClose(a)
		io.Copy(a, b) //nolint:errcheck
	}()
	wg.Wait()
}

// halfClose signals EOF in the write direction without closing the read side,
// allowing the other goroutine to drain the remaining buffered data.
func halfClose(conn net.Conn) {
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.CloseWrite()
	} else {
		conn.Close()
	}
}

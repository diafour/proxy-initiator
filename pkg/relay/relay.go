package relay

import (
	"io"
	"net"
	"sync"
	"sync/atomic"
)

// Counter tracks bytes transferred in each direction for a listener.
type Counter struct {
	in  atomic.Int64
	out atomic.Int64
}

// In returns cumulative bytes received (proxy → client).
func (c *Counter) In() int64 { return c.in.Load() }

// Out returns cumulative bytes sent (client → proxy).
func (c *Counter) Out() int64 { return c.out.Load() }

type countWriter struct {
	w   io.Writer
	acc *atomic.Int64
}

func (cw countWriter) Write(p []byte) (int, error) {
	n, err := cw.w.Write(p)
	cw.acc.Add(int64(n))
	return n, err
}

// Relay copies data bidirectionally between a and b, blocking until both
// directions are done. c may be nil.
func Relay(a, b net.Conn, c *Counter) {
	var wg sync.WaitGroup
	wg.Add(2)

	// Copy from a to b. Count bytes in 'out' counter.
	go func() {
		defer wg.Done()
		defer halfClose(b)
		var dst io.Writer = b
		if c != nil {
			dst = countWriter{b, &c.out}
		}
		io.Copy(dst, a) //nolint:errcheck
	}()

	// Copy from b to a. Count bytes in 'in' counter.
	go func() {
		defer wg.Done()
		defer halfClose(a)
		var dst io.Writer = a
		if c != nil {
			dst = countWriter{a, &c.in}
		}
		io.Copy(dst, b) //nolint:errcheck
	}()
	wg.Wait()
}

// halfClose signals EOF in the write direction without closing the read side,
// allowing the other goroutine to drain remaining buffered data.
func halfClose(conn net.Conn) {
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.CloseWrite()
	} else {
		conn.Close()
	}
}

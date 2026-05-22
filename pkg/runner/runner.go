package runner

import (
	"context"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/diafour/proxy-initiator/pkg/config"
	"github.com/diafour/proxy-initiator/pkg/relay"
	"github.com/diafour/proxy-initiator/pkg/sshmanager"
)

// Status is a snapshot of one listener's state.
type Status struct {
	Name       string
	Listen     string
	Running    bool
	InBytesPS  float64 // bytes/s received (proxy → client)
	OutBytesPS float64 // bytes/s sent (client → proxy)
}

// Runner manages a set of listeners, each backed by a proxy process.
type Runner struct {
	mu    sync.Mutex
	items []*listenerItem
}

type listenerItem struct {
	cfg    config.Listener
	mgr    *sshmanager.Manager
	ln     net.Listener
	cancel context.CancelFunc
	wg     sync.WaitGroup

	counter      relay.Counter
	lastIn       int64
	lastOut      int64
	lastSnapTime time.Time
}

func New() *Runner { return &Runner{} }

// Start launches all listeners. Safe to call once after New.
func (r *Runner) Start(listeners []config.Listener) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range listeners {
		r.startOne(l)
	}
}

// Reload stops current listeners and starts new ones from the updated config.
func (r *Runner) Reload(listeners []config.Listener) {
	r.mu.Lock()
	old := r.items
	r.items = nil
	r.mu.Unlock()

	stopAll(old)

	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range listeners {
		r.startOne(l)
	}
}

// Stop shuts down all listeners and their proxy processes.
func (r *Runner) Stop() {
	r.mu.Lock()
	old := r.items
	r.items = nil
	r.mu.Unlock()

	stopAll(old)
}

// Statuses returns a snapshot of every listener's current state including
// transfer rates. Safe to call from a single goroutine on a regular interval;
// each call updates the rate baseline used for the next call.
func (r *Runner) Statuses() []Status {
	r.mu.Lock()
	items := make([]*listenerItem, len(r.items))
	copy(items, r.items)
	r.mu.Unlock()

	now := time.Now()
	out := make([]Status, len(items))
	for i, it := range items {
		curIn := it.counter.In()
		curOut := it.counter.Out()

		var inBPS, outBPS float64
		if !it.lastSnapTime.IsZero() {
			if dt := now.Sub(it.lastSnapTime).Seconds(); dt > 0 {
				inBPS = float64(curIn-it.lastIn) / dt
				outBPS = float64(curOut-it.lastOut) / dt
			}
		}
		it.lastIn = curIn
		it.lastOut = curOut
		it.lastSnapTime = now

		out[i] = Status{
			Name:       it.cfg.Name,
			Listen:     it.cfg.Listen,
			Running:    it.mgr.IsRunning(),
			InBytesPS:  inBPS,
			OutBytesPS: outBPS,
		}
	}
	return out
}

// startOne must be called with r.mu held.
func (r *Runner) startOne(l config.Listener) {
	mgr := sshmanager.New(l.Name, l.Tokens(), l.ProxyPort, l.Timeout.Duration)
	ln, err := net.Listen("tcp", l.Listen)
	if err != nil {
		log.Printf("[%s] cannot listen: %v", l.Name, err)
		return
	}
	log.Printf("[%s] ready, command: %s", l.Name, l.Command)

	ctx, cancel := context.WithCancel(context.Background())
	it := &listenerItem{cfg: l, mgr: mgr, ln: ln, cancel: cancel}
	r.items = append(r.items, it)

	it.wg.Add(1)
	go func() {
		defer it.wg.Done()
		serveListener(ctx, it)
	}()
}

func stopAll(items []*listenerItem) {
	for _, it := range items {
		it.cancel()
		it.ln.Close()
		it.mgr.Stop()
		it.wg.Wait()
	}
}

func serveListener(ctx context.Context, it *listenerItem) {
	defer it.ln.Close()
	for {
		conn, err := it.ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				log.Printf("[%s] accept error: %v", it.cfg.Name, err)
				continue
			}
		}
		go handleConn(conn, it.mgr, it.cfg.Name, &it.counter)
	}
}

func handleConn(client net.Conn, mgr *sshmanager.Manager, tag string, c *relay.Counter) {
	defer client.Close()
	log.Printf("[%s] connection from %s", tag, client.RemoteAddr())

	port, err := mgr.GetPort()
	if err != nil {
		log.Printf("[%s] proxy unavailable: %v", tag, err)
		return
	}

	upstream, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 5*time.Second)
	if err != nil {
		log.Printf("[%s] cannot connect to proxy port %d: %v", tag, port, err)
		return
	}
	defer upstream.Close()

	relay.Relay(client, upstream, c)
	log.Printf("[%s] connection from %s closed", tag, client.RemoteAddr())
}

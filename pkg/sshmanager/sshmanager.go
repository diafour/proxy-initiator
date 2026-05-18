package sshmanager

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Manager starts and monitors a single proxy process on demand. Thread-safe.
type Manager struct {
	cmdTemplate []string
	timeout     time.Duration
	name        string
	fixedPort   int // 0 = pick a free port via OS; non-zero = always use this port

	mu       sync.Mutex
	cond     *sync.Cond
	starting bool
	running  bool
	port     int
	proc     *exec.Cmd
}

// New returns a Manager. name is used as a log prefix. fixedPort, when
// non-zero, is used as-is instead of asking the OS for a free port; in that
// case {port} substitution in cmdTemplate is skipped.
func New(name string, cmdTemplate []string, fixedPort int, timeout time.Duration) *Manager {
	m := &Manager{
		name:        name,
		cmdTemplate: cmdTemplate,
		fixedPort:   fixedPort,
		timeout:     timeout,
	}
	m.cond = sync.NewCond(&m.mu)
	return m
}

// GetPort returns the localhost port of the running proxy process, starting it
// first if necessary. Concurrent callers block while the process is starting up.
func (m *Manager) GetPort() (int, error) {
	m.mu.Lock()

	for m.starting {
		m.cond.Wait()
	}

	if m.running {
		p := m.port
		m.mu.Unlock()
		return p, nil
	}

	// This goroutine is responsible for starting the process.
	m.starting = true
	m.mu.Unlock()

	var port int
	var cmd []string
	if m.fixedPort != 0 {
		port = m.fixedPort
		cmd = m.cmdTemplate
	} else {
		var portErr error
		port, portErr = freePort()
		if portErr != nil {
			m.mu.Lock()
			m.starting = false
			m.cond.Broadcast()
			m.mu.Unlock()
			return 0, fmt.Errorf("cannot allocate free port: %w", portErr)
		}
		cmd = applyPort(m.cmdTemplate, port)
	}
	m.log("starting: %s", strings.Join(cmd, " "))

	proc := exec.Command(cmd[0], cmd[1:]...)
	proc.Stderr = os.Stderr

	var startErr error
	if startErr = proc.Start(); startErr == nil {
		go m.watchProc(proc, port)
		if err := waitForPort(port, m.timeout); err != nil {
			proc.Process.Kill()
			startErr = fmt.Errorf("killing proxy process: port %d not ready after %s: %w", port, m.timeout, err)
		}
	}

	m.mu.Lock()
	m.starting = false
	if startErr != nil {
		m.cond.Broadcast()
		m.mu.Unlock()
		return 0, startErr
	}
	m.running = true
	m.port = port
	m.proc = proc
	m.log("proxy port %d ready, pid %d", port, proc.Process.Pid)
	m.cond.Broadcast()
	m.mu.Unlock()
	return port, nil
}

func (m *Manager) log(format string, args ...any) {
	log.Printf("[%s] "+format, append([]any{m.name}, args...)...)
}

// IsRunning reports whether the proxy process is currently up.
func (m *Manager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// Stop kills the managed process if it is running.
func (m *Manager) Stop() {
	m.mu.Lock()
	proc := m.proc
	m.mu.Unlock()
	if proc != nil {
		proc.Process.Kill()
	}
}

func (m *Manager) watchProc(proc *exec.Cmd, port int) {
	_ = proc.Wait()
	m.log("process for port %d exited", port)
	m.mu.Lock()
	m.running = false
	m.proc = nil
	m.mu.Unlock()
}

// freePort asks the OS for a free TCP port on localhost by binding to :0,
// reading the assigned address, and immediately closing the listener.
func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func applyPort(template []string, port int) []string {
	s := strconv.Itoa(port)
	out := make([]string, len(template))
	for i, tok := range template {
		out[i] = strings.ReplaceAll(tok, "{port}", s)
	}
	return out
}

func waitForPort(port int, timeout time.Duration) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("port %d not accepting connections", port)
}

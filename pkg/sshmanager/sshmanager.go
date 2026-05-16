package sshmanager

import (
	"fmt"
	"log"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Manager starts and monitors a single SSH -D process on demand. Thread-safe.
type Manager struct {
	cmdTemplate []string
	timeout     time.Duration

	mu       sync.Mutex
	cond     *sync.Cond
	starting bool
	running  bool
	port     int
}

// New returns a Manager. cmdTemplate is the SSH command as a token slice;
// every occurrence of "{port}" in any token is replaced with the chosen port.
func New(cmdTemplate []string, timeout time.Duration) *Manager {
	m := &Manager{
		cmdTemplate: cmdTemplate,
		timeout:     timeout,
	}
	m.cond = sync.NewCond(&m.mu)
	return m
}

// GetPort returns the localhost port of the running SSH SOCKS proxy, starting
// SSH first if necessary. Concurrent callers block while SSH is starting up.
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

	// This goroutine is responsible for starting SSH.
	m.starting = true
	port := 10_000 + rand.Intn(50_000)
	cmd := applyPort(m.cmdTemplate, port)
	m.mu.Unlock()

	log.Printf("starting SSH: %s", strings.Join(cmd, " "))
	proc := exec.Command(cmd[0], cmd[1:]...)
	proc.Stderr = os.Stderr // SSH errors are visible in the terminal

	var startErr error
	if startErr = proc.Start(); startErr == nil {
		go m.watchProc(proc, port)
		if err := waitForPort(port, m.timeout); err != nil {
			proc.Process.Kill()
			startErr = fmt.Errorf("SSH SOCKS proxy not ready after %s: %w", m.timeout, err)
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
	log.Printf("SSH SOCKS proxy ready on 127.0.0.1:%d (pid %d)", port, proc.Process.Pid)
	m.cond.Broadcast()
	m.mu.Unlock()
	return port, nil
}

func (m *Manager) watchProc(proc *exec.Cmd, port int) {
	_ = proc.Wait()
	log.Printf("SSH process for port %d exited", port)
	m.mu.Lock()
	m.running = false
	m.mu.Unlock()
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

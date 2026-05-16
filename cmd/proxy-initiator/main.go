package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"proxy-initiator/pkg/config"
	"proxy-initiator/pkg/relay"
	"proxy-initiator/pkg/sshmanager"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "c", "", "path to YAML config file")
	flag.StringVar(&configPath, "config", "", "path to YAML config file")
	flag.Parse()

	if configPath == "" {
		fmt.Fprintln(os.Stderr, usage(os.Args[0]))
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("config %s error: %v", configPath, err)
	}

	run(cfg.Listeners)

}

func usage(cmdName string) string {
	return fmt.Sprintf(
		"error: -c / --config is required\n" +
		"\n" +
		"Usage:\n" +
 		"  %s -c config.yaml\n" +
		"\n" +
		"Config format (YAML):\n" +
		"%s",
		cmdName,
		config.Example,
	)
}

func run(listeners []config.Listener) {
	var wg sync.WaitGroup
	for _, l := range listeners {
		wg.Add(1)
		go func(l config.Listener) {
			defer wg.Done()
			runListener(l)
		}(l)
	}
	wg.Wait()
}

func runListener(l config.Listener) {
	mgr := sshmanager.New(l.Name, l.Tokens(), l.ProxyPort, l.Timeout.Duration)

	ln, err := net.Listen("tcp", l.Listen)
	if err != nil {
		log.Printf("[%s] cannot listen: %v", l.Name, err)
		return
	}
	log.Printf("[%s] ready, command: %s", l.Name, l.Command)

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("[%s] accept error: %v", l.Name, err)
			continue
		}
		go handleConn(conn, mgr, l.Name)
	}
}

func handleConn(client net.Conn, mgr *sshmanager.Manager, tag string) {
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
		// Return and wait for next accept.
		return
	}
	defer upstream.Close()

	relay.Relay(client, upstream)
	log.Printf("[%s] connection from %s closed", tag, client.RemoteAddr())
}

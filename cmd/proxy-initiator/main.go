package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/diafour/proxy-initiator/pkg/config"
	"github.com/diafour/proxy-initiator/pkg/runner"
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

	r := runner.New()
	r.Start(cfg.Listeners)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	log.Println("shutting down")
	r.Stop()
}

func usage(cmdName string) string {
	return fmt.Sprintf(
		"error: -c / --config is required\n"+
			"\n"+
			"Usage:\n"+
			"  %s -c config.yaml\n"+
			"\n"+
			"Config format (YAML):\n"+
			"%s",
		cmdName,
		config.Example,
	)
}

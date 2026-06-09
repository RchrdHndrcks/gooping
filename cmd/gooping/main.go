// Command gooping is the entry point for the Gooping autonomous codebase agent.
// It loads configuration, initializes the engine, and runs the main loop.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/RchrdHndrcks/falopa/gooping/internal/config"
	"github.com/RchrdHndrcks/falopa/gooping/internal/engine"
)

func main() {
	cfgPath := flag.String("config", "gooping.yaml", "path to config file")
	dbPath := flag.String("db", ".gooping/memory.db", "path to SQLite database")
	flag.Parse()

	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.SetPrefix("[gooping] ")

	cfg, err := config.Load(*cfgPath)
	if err != nil && *cfgPath == "gooping.yaml" {
		if _, statErr := os.Stat("gooping.yml"); statErr == nil {
			cfg, err = config.Load("gooping.yml")
		}
	}
	if err != nil {
		log.Printf("Warning: could not load config: %v. Using defaults.", err)
		cfg = config.DefaultConfig()
	}

	if err := os.MkdirAll(".gooping", 0755); err != nil {
		log.Fatalf("Failed to create .gooping directory: %v", err)
	}

	eng, err := engine.New(cfg, *dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize engine: %v", err)
	}
	defer eng.Close()

	if !cfg.Sandbox.Enabled {
		log.Println("WARNING: Sandbox is disabled. Verification steps will be skipped.")
	}

	log.Printf("Starting gooping session")
	log.Printf("  Goal: %s", cfg.Goal)
	log.Printf("  Mode: %s", cfg.Mode)
	log.Printf("  Autonomy: %s", cfg.Autonomy)
	log.Printf("  Provider: %s", cfg.LLM.Provider)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sigCount := 0
		for range sigCh {
			sigCount++
			if sigCount == 1 {
				log.Println("Received shutdown signal. Cleaning up...")
				cancel()
			} else {
				log.Println("Forced shutdown.")
				os.Exit(1)
			}
		}
	}()

	if err := eng.Run(ctx); err != nil && err != context.Canceled {
		log.Fatalf("Engine error: %v", err)
	}

	log.Println("Gooping session complete.")
}

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Gooping — Autonomous Codebase Agent\n\n")
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  gooping [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}
}

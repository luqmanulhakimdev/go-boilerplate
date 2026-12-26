package main

import (
	"flag"
	"fmt"
	"os"

	"go-template/internal/config"
	"go-template/internal/infrastructure/database"
)

func main() {
	configPath := flag.String("config", "", "path to YAML config file (optional)")
	direction := flag.String("direction", "up", "migration direction: up, down, reset")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	if err := database.RunMigrations(cfg.Database.DSN, *direction); err != nil {
		fmt.Fprintf(os.Stderr, "migration (%s) failed: %v\n", *direction, err)
		os.Exit(1)
	}

	fmt.Printf("migration (%s) completed successfully\n", *direction)
}

package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/sandesh-engineering/gatekeeper.git/internal/config"
	"github.com/sandesh-engineering/gatekeeper.git/internal/shared/logger"
)

func main() {
	/* Initialize the config validation*/
	cfg, err := config.Load()
	if err != nil {
		slog.Error("Error loading env configuration!", "error", err)
		os.Exit(1)
	}

	/* Instantiate the logger */
	log := logger.NewAppLogger(cfg.App.Env)

	log.Info("Starting gatekeeper",
		"port", cfg.App.Port,
		"environment", cfg.App.Env,
	)

	fmt.Println("Demo server is running")
}

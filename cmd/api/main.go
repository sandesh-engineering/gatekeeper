package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/sandesh-engineering/gatekeeper.git/internal/config"
	"github.com/sandesh-engineering/gatekeeper.git/internal/server"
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

	/* Router initialization */
	router := server.NewAppRouter(log, cfg.App.Env)

	if err := router.Run(
		fmt.Sprintf(":%d", cfg.App.Port),
	); err != nil {
		log.Error("HTTP server failed", "error", err)
		os.Exit(1)
	}

	fmt.Println("Demo server is running")
}

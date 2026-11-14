package logger

import (
	"log/slog"
	"os"
	"strings"
)

func NewAppLogger(app_env string) *slog.Logger {
	var handler slog.Handler

	opts := &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}

	switch strings.ToLower(app_env) {
	case "development", "qa":
		opts.Level = slog.LevelDebug

		handler = slog.NewJSONHandler(os.Stdout, opts)
	case "production":
		opts.Level = slog.LevelInfo

		handler = slog.NewJSONHandler(os.Stdout, opts)

	default:
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}

	return slog.New(handler)
}

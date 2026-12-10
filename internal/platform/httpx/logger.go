// Package httpx is the application HTTP layer: the gin engine, logging middleware,
// service routes and server start/stop.
//
// The common {"data":..., "meta":...} envelope and problem+json errors come with the
// first business endpoints; for now this package only holds server configuration and
// /healthz.
package httpx

import (
	"log/slog"
	"os"

	"github.com/altwazar/acore-api/internal/config"
)

// NewLogger builds the application logger: text for humans, json for further processing.
// Development mode enables the debug level.
func NewLogger(format config.LogFormat, dev bool) *slog.Logger {
	level := slog.LevelInfo
	if dev {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{Level: level}

	if format == config.LogJSON {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

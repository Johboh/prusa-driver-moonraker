// Command moonraker-driver runs the Moonraker Klipper printer driver as a
// Prusa Connect driver module over the plugin wire (ADR-20261123-sat).
package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	moonraker "github.com/johboh/prusa-driver-moonraker"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/driverwire"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	if err := run(log); err != nil {
		log.Error("moonraker driver exited", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return driverwire.Run(ctx, driverwire.Options{
		Name:    string(moonraker.Type),
		Version: moonraker.Version,
		Logger:  log,
		Build: func(settings json.RawMessage, _ wirerpc.Grants, logger *slog.Logger) (connectorapi.Driver, error) {
			return moonraker.New(connectorapi.Spec{
				Config: settings,
				Logger: logger,
			})
		},
	})
}

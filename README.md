# Prusa Connect Moonraker Driver Module

Standalone Prusa Connect printer driver module (`kind: driver`, `sdk/driverwire`) for Klipper machines running Moonraker.

## Features

- WebSocket JSON-RPC telemetry, state, toolheads, temperatures, and build volume
- Pause, resume, stop, nozzle/bed temperature targets, motion controls (`home`, `move`, `move_z`, `move_e`, `disable_steppers`), and `start_print` (`printer.print.start`)
- `gcodes` storage listing, subfolder thumbnails, folder creation, file/folder deletion, and streaming uploads
- Automatic reconnect on Klippy disconnect and `ERROR` reporting on Klipper shutdown/error

## Build a module release

Requires either Go 1.27.5 or Docker, and an unmodified checkout of `prusa-connect` at `../prusa-connect`:

```bash
./pack.sh
```

This writes a release directory to `dist/moonraker/` containing:
- `module.yaml`
- `moonraker_linux_amd64` (override with `GOOS`/`GOARCH`)
- `checksums.txt`

## Install into stock Prusa Connect

Mount `dist/moonraker` into your `prusa-connect` container (for example at `/opt/modules/moonraker`) and either:

1. Install via CLI:
   ```bash
   docker exec prusa_connect /prusa_connect module add \
     github.com/johboh/prusa-driver-moonraker@0.2.0 \
     -config /config/config.yaml \
     -from /opt/modules/moonraker \
     -approve
   ```
2. Or list it in `config.yaml` under `core.modules_local`:
   ```yaml
   core:
     modules_local:
       github.com/johboh/prusa-driver-moonraker: /opt/modules/moonraker
   ```
   and enable it from **Settings → Extensions**.

Then point your Klipper printer endpoint at connector `moonraker` (and remove any old `core.connectors` Moonraker entry from `config.yaml`).

## Test

```bash
go test -race ./...
```

Regenerate `module.yaml` after changing dialect or capabilities:

```bash
go test -run TestModuleManifestMatchesDriver -update
```

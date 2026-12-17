# Prusa Connect Moonraker Driver

A standalone [Prusa Connect](https://github.com/prusa3d/prusa-connect) printer driver module (`kind: driver`, `sdk/driverwire`) for Klipper printers running [Moonraker](https://github.com/Arksine/moonraker).

## Features

- **Telemetry & state** — WebSocket JSON-RPC subscription for printer state, toolheads, nozzle/bed temperatures, axis coordinates, speed/flow factors, progress, and build volume.
- **Print & temperature controls** — Start, pause, resume, and stop prints; set nozzle (multi-extruder supported) and bed target temperatures.
- **Motion controls** — Home (`G28`, all or individual/combined axes), relative X/Y jog (`move`), relative Z jog (`move_z`), relative extrusion (`move_e`), and disable steppers (`M84`). Capabilities are automatically narrowed to what the machine exposes in `printer.objects.list`.
- **Storage & uploads** — `gcodes` storage listing, subfolder thumbnails, folder creation, file/folder deletion, and streaming file uploads with landing verification.
- **Resilience** — Automatic reconnect when Klippy disconnects, and `ERROR` state reporting on Klipper shutdown or error.

## Building a Module Release

Building from source requires:
- Go 1.27.5 or Docker
- A clone of [`prusa3d/prusa-connect`](https://github.com/prusa3d/prusa-connect) placed next to this repository (`../prusa-connect`), since `go.mod` currently resolves `github.com/prusa3d/prusa-connect/sdk` via a local `replace` directive.

```bash
git clone https://github.com/prusa3d/prusa-connect.git
git clone https://github.com/Johboh/prusa-driver-moonraker.git
cd prusa-driver-moonraker
./pack.sh
```

This builds a release directory under `dist/moonraker/` containing:
- `module.yaml`
- `moonraker_linux_amd64` (override target platform with `GOOS` and `GOARCH`, e.g. `GOARCH=arm64 ./pack.sh`)
- `checksums.txt`

## Installing in Prusa Connect

Make the `dist/moonraker/` directory accessible to your Prusa Connect instance (for example by mounting it into your container at `/opt/modules/moonraker`), then install it using either method below.

### Option 1: CLI

```bash
prusa_connect module add \
  github.com/johboh/prusa-driver-moonraker@0.2.0 \
  -config /config/config.yaml \
  -from /opt/modules/moonraker \
  -approve
```

*(If running in Docker, prefix with `docker exec <container> /prusa_connect ...`.)*

### Option 2: Local Modules in `config.yaml`

Register the local directory in `config.yaml`:

```yaml
core:
  modules_local:
    github.com/johboh/prusa-driver-moonraker: /opt/modules/moonraker
```

Then enable **Moonraker (Klipper)** from **Settings → Extensions** in the Prusa Connect web UI.

## Configuring a Printer

Add your Klipper printer in Prusa Connect using the `moonraker` connector with your Moonraker host/IP and port (default `7125`, e.g. `192.168.1.50:7125` or `printer.local:7125`).

### Driver Options

| Option | Default | Description |
| --- | --- | --- |
| `timeout` | `10s` | Per-call RPC timeout (homing and motion scripts automatically wait up to `2m`). |

### Endpoint Options

Because Klipper does not report hardware identity fields, you can optionally set these per printer:

| Option | Default | Description |
| --- | --- | --- |
| `vendor` | `Klipper` | Printer manufacturer name. |
| `model` | Klipper hostname | Printer model name (set to `Klipper` to use the bundled Klipper artwork). |
| `serial` | *(empty)* | Printer serial number. |
| `unit_uid` | Derived from address | Stable unique printer ID (recommended if the printer's IP or hostname may change). |

## Development & Testing

Run the full test suite (including the Prusa Connect driver contract and `driverwire` integration tests):

```bash
go test -race ./...
```

After changing the dialect, states, or baseline capabilities, regenerate `module.yaml`:

```bash
go test -run TestModuleManifestMatchesDriver -update
```

## License

See [LICENSE](LICENSE).

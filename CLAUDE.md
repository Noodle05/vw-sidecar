# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build and development

```bash
go build -o vw-sidecar .          # build the binary
go vet ./...                       # lint
```

Requires Go 1.26+. The only external dependency is `github.com/lib/pq`.

## Architecture

Single-binary Go sidecar (`main.go`) that bridges PostgreSQL LISTEN/NOTIFY to vaultwarden's internal notify endpoint for HA multi-pod deployments.

**Startup flow:**
1. Validates `DATABASE_URL` (required, must be `postgres://` or `postgresql://` scheme)
2. Starts an HTTP health check server on `:9090`
3. Registers SIGINT/SIGTERM handler for graceful shutdown

**Main loop (`listen` function):**
- Connects to PostgreSQL via `pq.NewListener` and issues `LISTEN vw_events`
- Pings on startup to verify connectivity before marking healthy
- Event loop multiplexes on: notification delivery → `forward()`, 30s ping keepalive, ctx cancellation, or permanent error detection
- `forward()` POSTs the notification payload as JSON to `VW_INTERNAL_URL` (defaults to `http://localhost:8080/internal/notify`)
- All errors except permanent config errors trigger reconnect with 1s backoff

**Health/liveness:** `listenerHealthy` atomic bool guards the `:9090` health endpoint. Returns 503 when disconnected, 200 when connected and ping-verified.

**`isPermanentError()`** identifies credential/host/database errors that should terminate rather than retry — prevents infinite reconnect loops on bad config.

## CI/CD

GitHub Actions (`.github/workflows/docker.yml`) builds multi-arch Docker images (`linux/amd64`, `linux/arm64`) on pushes to `main` or semver tags (`v*`), pushes to `ghcr.io`, and caches layers via GitHub Actions cache.

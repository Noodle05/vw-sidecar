# AGENTS.md

Guidance for AI coding agents working in this repository.

## Quick reference

- **Language:** Go 1.26+
- **Build:** `go build -o vw-sidecar .`
- **Lint:** `go vet ./...`
- **Single dependency:** `github.com/lib/pq` (PostgreSQL LISTEN/NOTIFY)
- **Docker:** Multi-stage build (`golang:1.26-alpine` → `alpine:3.23.4`), runs as non-root (`USER 1000:1000`)

## Architecture

See [CLAUDE.md](./CLAUDE.md) for detailed architecture — startup flow, main listen loop, health checks, and error handling.

This is a single-file Go sidecar (`main.go`). All logic lives in one file:
- `main()` — env validation, HTTP health server, signal handling, reconnect loop
- `listen()` — PostgreSQL LISTEN/NOTIFY event loop with 30s ping keepalive
- `forward()` — POSTs notification payloads to vaultwarden's internal notify endpoint
- `isPermanentError()` — detects fatal config errors (bad credentials, missing DB/role) to exit rather than retry

## CI/CD

GitHub Actions (`.github/workflows/docker.yml`) builds multi-arch images (`linux/amd64`, `linux/arm64`) on push to `main` and semver tags, pushes to `ghcr.io`.

## Conventions

- Use `slog` (structured logging) — no `fmt.Println` for operational output
- Environment variables are the only configuration mechanism
- Health endpoint on `:9090` is the Kubernetes liveness/readiness probe target
- Graceful shutdown: SIGINT/SIGTERM → drain listener → close health server with 5s timeout

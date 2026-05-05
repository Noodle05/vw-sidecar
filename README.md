# vw-sidecar

PostgreSQL LISTEN/NOTIFY sidecar for [vaultwarden](https://github.com/dani-garcia/vaultwarden) HA multi-pod deployments.

Listens on the `vw_events` PostgreSQL notification channel and forwards trigger payloads to the vaultwarden internal notify endpoint for cross-pod WebSocket notification replay.

## Usage

```
docker run -e DATABASE_URL="postgres://..." vw-sidecar
```

### Environment variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `DATABASE_URL` | Yes | — | PostgreSQL connection string |
| `VW_INTERNAL_URL` | No | `http://localhost:8080/internal/notify` | Vaultwarden internal notify endpoint |

### Kubernetes sidecar

```yaml
containers:
  - name: vaultwarden
    image: vaultwarden/server:latest
    env:
      - name: INTERNAL_NOTIFY_ENABLED
        value: "true"
  - name: vw-sidecar
    image: vw-sidecar:latest
    env:
      - name: DATABASE_URL
        valueFrom:
          secretKeyRef:
            name: db-secret
            key: url
```

## Build

```bash
go build -o vw-sidecar .
```

Requires Go 1.26+.

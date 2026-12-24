# Development

## Layout

```text
agent/            Go agent + discovery + `pulse` CLI  (go.mod)
apps/api/         Go control-plane API                (go.mod)
apps/dashboard/   Vue 3 + TS + Vite dashboard         (package.json)
packages/         Shared protocol + TS types
monitoring/       Prometheus/Grafana/exporters
installer/        Safe installer + uninstall
tests/            Non-destructive + integration tests
```

## Prerequisites

- Go 1.22 or newer
- Node 20 or newer, with npm
- Docker and Docker Compose, for the monitoring stack and the full install test
- `make`, optional

## Run it

Start with the two terminals in
[CONTRIBUTING.md](../CONTRIBUTING.md#run-it-on-your-machine): the API on port 8080
and the dashboard on port 5173. The first visit asks you to create an account.

### Common tasks

```bash
make help                 # list targets
make build                # build the agent, API and dashboard
make test                 # Go tests, agent and API
make lint                 # go vet and the dashboard type check
make agent                # build the agent and the pulse command into ./bin
make dashboard            # build the dashboard into apps/dashboard/dist
make dev                  # start the monitoring stack, then print how to run the rest
make test-nondestructive  # prove the installer changes nothing (Linux)
```

### Agent

```bash
cd agent
go run ./cmd/pulse discover      # print what it finds (read-only)
go run ./cmd/pulse doctor
go test ./...
```

The agent reads `/proc`, `/sys` and the Docker socket, so it only finds things on
Linux.

### API

```bash
cd apps/api
go run ./cmd/pulse-api
go test ./...
```

| Variable | Without it |
| --- | --- |
| `PULSE_SESSION_SECRET` (32 characters or more) | routines cannot store server keys |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | the dashboard asks you to create the account |
| `METRICS_URL` | charts look for Prometheus at `http://pulse-prometheus:9090` |

A plain build keeps its data in memory and loses it when it stops. The PostgreSQL
store is behind the `pgx` build tag, which needs `DATABASE_URL`. The driver is not
in `go.mod`; the image fetches it, so this is the simplest way to build it:

```bash
docker build --build-arg TAGS=pgx -t pulse-api:dev apps/api
```

### Dashboard

```bash
cd apps/dashboard
npm ci
npm run dev                      # passes /api on to http://localhost:8080
npm run build:strict             # type check, then build
```

`PULSE_MODE=local` builds the self-hosted version, which leaves out the landing
page.

### A pretend server

[examples/test-vps](../examples/test-vps/README.md) starts a few typical containers,
so you can check that an install finds them and leaves them alone.

## Coding standards

- **Safety first.** For every change ask: *"Could this unexpectedly modify or break
  an existing production VPS?"* If yes, redesign / make read-only / isolate /
  require authorization / add backup+rollback / remove it.
- No raw secrets anywhere; run everything user-facing through the redaction layer.
- No shell string construction; use structured APIs / arg arrays / allowlists.
- Parameterised SQL only. Canonical path resolution only. SSRF guard on all
  server-side fetches.
- Structured JSON logs with request/correlation IDs. Never log secrets.
- Tests accompany discovery logic, safety-critical code, and API handlers.

## Local monitoring stack

```bash
docker compose -f monitoring/docker-compose.monitoring.yml up -d
```

See [MONITORING.md](./MONITORING.md).

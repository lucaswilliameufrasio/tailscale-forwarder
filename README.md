## Tailscale Forwarder

Tailscale Forwarder is a TCP proxy that allows you to connect through a Tailscale machine to the configured target address and port pair.

This allows you to connect to Railway services that are not accessible from the internet, for example, locking down access to your database to only those who are on your Tailscale network.

This also solves for the issue that you can only run one Tailscale subnet router per Tailscale account.

## Modes

The forwarder supports two control sources, selected via `CONTROL_SOURCE`:

- **`env`** (default): proxied services are defined via `CONNECTION_MAPPING_[n]` environment variables. The management API is disabled and returns 503.
- **`postgres`**: proxied services are stored in a PostgreSQL database. The management API at `/v1/services` enables full CRUD at runtime.

## Usage (env mode)

1. Generate a Tailscale [auth key](https://tailscale.com/kb/1085/auth-keys).

   Make sure `Reusable` is enabled.

2. Enable [MagicDNS](https://tailscale.com/kb/1081/magicdns) for your Tailscale account.

3. Deploy the service.

   Set `TS_AUTHKEY` and `TS_HOSTNAME` environment variables.

   Set your first connection mapping:

   `CONNECTION_MAPPING_01=5432:${{Postgres.RAILWAY_PRIVATE_DOMAIN}}:${{Postgres.PGPORT}}`

   The format is `[<Protocol>:]<Source Port>:<Target Host>:<Target Port>`.

   - **Source Port**: porta no lado Tailscale (é por ela que você conecta).
   - **Target Host + Target Port**: destino interno (Railway, VPC, etc).

   The optional `https:` protocol prefix enables TLS termination on the Tailscale side. If omitted, the listener is a plain TCP listener.

   You can set multiple mappings by incrementing the `CONNECTION_MAPPING_` prefix.

4. Connect to the machine's hostname on the configured source port.

## Usage (postgres mode)

1. Set `CONTROL_SOURCE=postgres` and provide `DATABASE_URL`.

2. Run database migrations:

   ```shell
   go run ./cmd/migrate up
   ```

   Or via the Makefile:
   ```shell
   make migrate-up
   ```

3. Use the `/v1/services` API to manage proxied services at runtime.

## Quick Start (Development)

1. Copy the example environment file:

   ```shell
   cp .env.example .env
   ```

2. Edit `.env` with your Tailscale auth key and other settings.

3. Run the forwarder:

   ```shell
   go run ./cmd/api
   ```

## Configuration

| Environment Variable     | Required | Default | Description |
|--------------------------|:--------:|---------|-------------|
| `TS_AUTHKEY`             | Yes      | -       | Tailscale auth key. |
| `TS_HOSTNAME`            | Yes      | -       | Hostname for the Tailscale machine. |
| `CONTROL_SOURCE`         | No       | `env`   | Control source: `env` or `postgres`. |
| `DATABASE_URL`           | Only in postgres mode | - | PostgreSQL connection string. |
| `CONNECTION_MAPPING_[n]` | Only in env mode | - | `[https:]<source>:<target_host>:<target>` per service. |
| `TS_CONTROL_URL`         | No       | -       | Control server URL (e.g. self-hosted Headscale). |
| `TS_STATE_DIR`           | No       | -       | Directory for persisting Tailscale state. |
| `TS_EPHEMERAL`           | No       | `true`  | Set to `false` to persist the node in your tailnet. |
| `LOG_LEVEL`              | No       | `info`  | Log level (`debug`, `info`, `warn`, `error`).       |
| `LOG_FORMAT`             | No       | `json`  | Output format (`json` or `console`).                |
| `LOG_CALLER`             | No       | `false` | Include caller file/line in log entries.            |
| `API_KEY`                | Only in postgres mode | -       | Required for `/v1/*` requests via `X-API-Key` header. |
| `API_KEYS`               | No       | -       | Comma-separated list of accepted keys for rotation. Overrides `API_KEY`. |

## API (postgres mode only)

Base path: `/v1`

| Method   | Path                 | Description          |
|----------|----------------------|----------------------|
| `GET`    | `/v1/services`       | List all services    |
| `POST`   | `/v1/services`       | Create a service     |
| `GET`    | `/v1/services/{id}`  | Get a service by ID  |
| `PUT`    | `/v1/services/{id}`  | Update a service     |
| `DELETE` | `/v1/services/{id}`  | Delete a service     |
| `GET`    | `/healthz`           | Health check (alias of `/readyz`) |
| `GET`    | `/readyz`            | Readiness (Tailscale connected & healthy) |
| `GET`    | `/livez`             | Liveness (process serving requests) |
| `GET`    | `/metrics`           | Prometheus metrics (no auth) |

### Service request body

| Field          | Description                                                      |
|----------------|------------------------------------------------------------------|
| `name`         | Identificador único do serviço.                                  |
| `source_port`  | Porta no **lado Tailscale** — é por ela que você se conecta.     |
| `target_addr`  | Endereço de destino na rede interna (ex: Railway private domain).|
| `target_port`  | Porta de destino no `target_addr`.                               |
| `https`        | Se `true`, termina TLS no Tailscale.                             |
| `enabled`      | Se `false`, não abre listener.                                   |

```json
{
  "name": "my-postgres",
  "source_port": 5432,
  "target_addr": "db.internal",
  "target_port": 5432,
  "https": false,
  "enabled": true
}
```

> `source_port` é a porta que você acessa no hostname do forwarder via Tailscale.
> `target_addr:target_port` é o destino interno (Railway, VPC, etc.).
> Exemplo: `source_port=5432`, `target_addr=db.internal`, `target_port=5432`
> → você conecta em `forwarder-hostname.tailnet.ts.net:5432` → chega em `db.internal:5432`.

### Authentication

All `/v1/*` requests require the `X-API-Key` header set to one of the accepted keys. Keys come from `API_KEYS` (comma-separated) or, for backwards compatibility, the single `API_KEY`. The comparison is constant-time, and only the SHA-256 hash of each key is retained in memory (never the plaintext).

On success, the API responds with an `X-API-Key-Id` header carrying a short, non-sensitive identifier (a hash prefix) of the key that authenticated the request. This lets you audit *which* of the configured keys was used without exposing the secret.

To rotate a key, add the new key to `API_KEYS`, deploy, then remove the old key in a subsequent deploy. Keeping the old key until the new one is live avoids downtime.

The `/v1/*` endpoints are also rate-limited per client IP (20 req/s, burst 40). When the limit is exceeded the API returns `429 RATE_LIMITED` with a `Retry-After: 1` header.

### Error format

Every error response uses a single envelope:

```json
{
  "message": "source port already in use",
  "error_code": "SOURCE_PORT_IN_USE",
  "extra": {
    "source_port": 5432
  }
}
```

- `message`: human-readable description of what happened.
- `error_code`: stable string for programmatic handling. Specific behaviors have specific codes.
- `extra`: optional contextual data (omitted when absent).

**Base codes**

| `error_code` | HTTP | When it occurs |
|---|---|---|
| `INVALID_PARAMETERS` | 422 | Invalid payload; `extra.validation_errors` lists `{ "key", "message" }` per field |
| `UNAUTHORIZED` | 401 | Generic auth failure |
| `MISSING_API_KEY` | 401 | `X-API-Key` header absent |
| `INVALID_API_KEY` | 401 | `X-API-Key` header does not match `API_KEY` |
| `NOT_FOUND` | 404 | Generic missing resource |
| `CONFLICT` | 409 | Generic state conflict |

**Module-specific codes**

| `error_code` | HTTP | When it occurs |
|---|---|---|
| `SERVICE_NOT_FOUND` | 404 | Service id does not exist (`extra.service_id`) |
| `SOURCE_PORT_IN_USE` | 409 | `source_port` is already used by another service (`extra.source_port`) |
| `RECONCILE_FAILED` | 500 | Service was persisted but listeners could not be reconciled |
| `SERVICE_UNAVAILABLE` | 503 | Management API disabled (`CONTROL_SOURCE=env`) |
| `RATE_LIMITED` | 429 | Per-IP rate limit exceeded on `/v1/*` |

> `PUT /v1/services/{id}` accepts a **partial** body: only the fields present in
> the payload are updated (PATCH-like semantics).

`GET /readyz` (and its alias `/healthz`) returns `200 {"status":"ok"}` while
the Tailscale node is connected and healthy, and `503 {"status":"unhealthy"}`
otherwise. `GET /livez` always returns `200 {"status":"ok"}` while the process
is running, regardless of backend readiness — use it for liveness probes and
`/readyz` for readiness probes.

### Metrics

`GET /metrics` exposes Prometheus metrics (no authentication):

| Metric | Type | Description |
|---|---|---|
| `forwarder_http_requests_total{method,status}` | counter | HTTP requests by method and status |
| `forwarder_listeners_active` | gauge | Active Tailscale listeners |
| `forwarder_reconcile_errors_total` | counter | Listener reconcile errors |
| `forwarder_tcp_connections_total` | counter | TCP proxy connections accepted |
| `forwarder_tcp_dial_seconds` | histogram | Time to dial the target endpoint |
| `forwarder_tailscale_unhealthy_total` | counter | Tailscale health check failures |

Point your Prometheus (or VictoriaMetrics) scraper at `GET /metrics`.

### Examples

```shell
export API_KEY=your-api-key
export BASE=http://localhost:8080

# List services
curl -s "$BASE/v1/services" -H "X-API-Key: $API_KEY" | jq

# Create a service
curl -s -X POST "$BASE/v1/services" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" \
  -d '{"name":"db","source_port":5432,"target_addr":"db.internal","target_port":5432,"enabled":true}' | jq

# Get a service by ID
curl -s "$BASE/v1/services/<id>" -H "X-API-Key: $API_KEY" | jq

# Update a service
curl -s -X PUT "$BASE/v1/services/<id>" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" \
  -d '{"target_port":5433}' | jq

# Delete a service
curl -s -X DELETE "$BASE/v1/services/<id>" -H "X-API-Key: $API_KEY"

# Health check (no auth required)
curl -s "$BASE/healthz"
```

### Real-world example

```shell
export API_KEY=your-api-key
export BASE=http://localhost:8080

# Expose an HTTP service running on Railway
curl -s -X POST "$BASE/v1/services" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" \
  -d '{"name":"payment-provider-simulator","source_port":8787,"target_addr":"payment-provider-simulator.railway.internal","target_port":8080,"enabled":true}' | jq

# Access it from your local machine via Tailscale
curl http://<forwarder-hostname>.tailnet.ts.net:8787/health
# Or if it exposes an API:
curl http://<forwarder-hostname>.tailnet.ts.net:8787/api/example
```

> `8787` é a porta que você usa no Tailscale.  
> `payment-provider-simulator.railway.internal:8080` é o destino interno no Railway.

In env mode all `/v1/*` endpoints return `503 Service Unavailable`.

## HTTPS Support

Prefix a connection mapping with `https:` to terminate TLS on the Tailscale side using certificates provisioned through Tailscale's local client certificate flow.

Example:

```shell
CONNECTION_MAPPING_01=https:443:${{Web Server.RAILWAY_PRIVATE_DOMAIN}}:${{Web Server.PORT}}
```

- The `https:` prefix is per mapping (case insensitive). Without it, the listener is a plain TCP listener.
- Clients must connect with TLS for mappings configured with `https:`.
- Your tailnet must have MagicDNS and HTTPS enabled.

## Logging

Uses [zerolog](https://github.com/rs/zerolog). JSON output by default; human-readable console with `LOG_FORMAT=console`.

| Variable      | Default  | Description                           |
|---------------|----------|---------------------------------------|
| `LOG_LEVEL`   | `info`   | `debug`, `info`, `warn`, `error`, etc |
| `LOG_FORMAT`  | `json`   | `json` or `console`                   |
| `LOG_CALLER`  | `false`  | Add caller file/line to each entry    |

## Graceful Shutdown

On `SIGINT`/`SIGTERM`:

1. HTTP server stops accepting new requests (10s timeout).
2. Tailscale listeners close, new connections are rejected.
3. Active TCP proxies drain with a 30s timeout.
4. Tailscale server shuts down.

Existing sessions are **not** interrupted when a service is removed or disabled; only new connections to that port are blocked.

## Railway: One Forwarder per Environment

Each Railway environment has its own private network. Deploy one forwarder **per environment**:

- Environment A's forwarder exposes only Environment A's services.
- Environment B's forwarder exposes only Environment B's services.
- Add/update/delete services at runtime via `/v1/services` without redeploying.

Do **not** use a single forwarder as a subnet router for multiple environments with overlapping IP ranges. If you need to route overlapping subnets between environments, see the [4via6 subnet routers](https://tailscale.com/kb/1019/subnets#4via6) documentation. This forwarder handles only explicit `source_port → target_addr:target_port` mappings.

## State Persistence

By default, each container restart registers a new Tailscale machine. To maintain the same machine identity across restarts:

1. Set `TS_STATE_DIR=/tmp/tailscale` (writable by the nonroot user).
2. Set `TS_EPHEMERAL=false`.
3. Use a non-ephemeral Tailscale auth key.

> **Note:** The container uses a nonroot user (`uid 65532`). If you attach a volume,
> mount it at `/tmp/tailscale` and ensure Railway provisions it with the correct
> permissions. Without a volume, the state is ephemeral and a new node registers
> on each restart (requires a Reusable auth key).

## Architecture

```
.
├── cmd/
│   └── api/                 # App binary entrypoint
├── internal/
│   ├── app/                 # Dependency wiring and startup
│   ├── config/              # Environment configuration
│   ├── httpserver/          # HTTP server, router, and handlers
│   ├── proxies/             # Domain model, validation, providers
│   │   └── postgres/        # PostgreSQL repository
│   ├── tailscale/           # tsnet server and listener manager
│   └── tcp/                 # TCP forwarding logic
├── pkg/
│   ├── logger/              # Structured logging
│   └── text/                # String utilities
├── database/
│   └── migrations/          # SQL migrations (goose)
└── deploy/
    ├── railway/             # Railway deployment
    └── k8s/                 # Kubernetes manifests
```

## Tailscale Forwarder

Tailscale Forwarder proxies TCP and UDP through a Tailscale node to a configured target address and port.

Use it to reach services that are not on the public internet, or when a tailnet can run only one subnet router. Each mapping is explicit: a source port on the node forwards to one target.

## Modes

`CONTROL_SOURCE` selects where mappings come from:

- **`env`** (default): mappings come from `CONNECTION_MAPPING_[n]` or from `MAPPINGS_FILE`. The management API is disabled and returns 503. `POST /v1/reload` is available when a credential is configured.
- **`postgres`**: mappings are stored in PostgreSQL. `/v1/services` supports create, read, update, delete, and reapply.

## Usage (env mode)

1. Generate a Tailscale [auth key](https://tailscale.com/kb/1085/auth-keys) with `Reusable` enabled.
2. Enable [MagicDNS](https://tailscale.com/kb/1081/magicdns). Enable HTTPS on the tailnet when a mapping uses the `https:` prefix.
3. Set `TS_AUTHKEY` and `TS_HOSTNAME`.
4. Set at least one mapping. The format is `[udp:|https:]<source_port>:<target_host>:<target_port>`.

```shell
CONNECTION_MAPPING_01=5432:db.internal:5432
CONNECTION_MAPPING_02=udp:53:10.0.0.2:53
CONNECTION_MAPPING_03=https:443:web.internal:8080
```

- **Source port**: the port on the Tailscale node.
- **Target host and port**: the upstream. A hostname is resolved when the session is dialed. An address that is loopback, unspecified, link-local, or multicast is rejected. Private ranges stay allowed.
- **`https:`** terminates TLS on the Tailscale side. It is TCP only.
- **`udp:`** forwards UDP. An unknown prefix such as `ftp:` is rejected.
- Increment `CONNECTION_MAPPING_` for more services.

Optional policy for a source port:

```shell
CONNECTION_ALLOW_5432=user:db@example.com,node:laptop,tag:db
CONNECTION_LIMIT_5432=64
CONNECTION_IDLE_5432=0s
```

`CONNECTION_ALLOW_<port>` is empty by default, which allows any tailnet peer that already passed the tailnet ACL. A non-empty list requires a matching Tailscale user, node, or tag. `tag:db` and `tag:tag:db` both store `tag:db`. `CONNECTION_LIMIT_<port>` overrides the process connection cap. `CONNECTION_IDLE_<port>` is a Go duration; `0s` disables the idle timeout. A policy variable for a port that has no mapping fails startup.

`SIGHUP` reloads mappings. When `MAPPINGS_FILE` is set, the file is read again. Otherwise the process environment is read again. `POST /v1/reload` does the same and then reconciles listeners. It requires `API_KEY`, `API_KEYS`, or `METRICS_TOKEN`.

5. Connect to the node's MagicDNS hostname on the source port.

## Usage (postgres mode)

1. Set `CONTROL_SOURCE=postgres`, `DATABASE_URL`, and `API_KEY` or `API_KEYS`.
2. Run migrations:

```shell
go run ./cmd/migrate up
```

Or `make migrate-up`.

3. Manage services with `/v1/services`. `name` is unique, and so is `source_port`. The migration `proxies_services_name_key` fails if existing rows already share a name.

`POST /v1/services/reconcile` rebuilds listeners from the stored rows without writing a service. Use it after a reconcile error (`RECONCILE_FAILED`) left the row saved and the listeners stale.

## Quick start

```shell
cp .env.example .env
go run ./cmd/api
```

Put the Tailscale auth key in `.env`. Do not commit that file.

## Configuration

| Environment variable | Required | Default | Description |
|---|---|---|---|
| `TS_AUTHKEY` | Yes | - | Tailscale auth key. |
| `TS_HOSTNAME` | Yes | - | Hostname for the Tailscale node. |
| `TS_CONTROL_URL` | No | - | Control server URL, for example Headscale. |
| `TS_STATE_DIR` | No | - | Directory for Tailscale state. |
| `TS_EPHEMERAL` | No | `true` | Set to `false` to keep the node across restarts. |
| `TS_DEBUG_MTU` | No | `1230` | MTU passed to Tailscale. |
| `CONTROL_SOURCE` | No | `env` | `env` or `postgres`. |
| `DATABASE_URL` | Postgres mode | - | PostgreSQL connection string. |
| `CONNECTION_MAPPING_[n]` | Env mode | - | `[udp:\|https:]<source>:<target_host>:<target_port>`. |
| `CONNECTION_ALLOW_<port>` | No | empty | `user:`, `node:`, and `tag:` entries. Empty allows any tailnet peer. |
| `CONNECTION_LIMIT_<port>` | No | `MAX_CONNS_PER_LISTENER` | Per-service connection cap. `0` uses the process default. |
| `CONNECTION_IDLE_<port>` | No | `TCP_IDLE_TIMEOUT` | Per-service idle timeout (`time.ParseDuration`). |
| `MAPPINGS_FILE` | No | - | File of mapping and policy lines. Reloaded on `SIGHUP` and `POST /v1/reload`. |
| `HTTP_ADDR` | No | `:8080` | Management, health, metrics, and status listener. |
| `MAX_CONNS_PER_LISTENER` | No | `512` | Connection cap when a service does not set one. |
| `TCP_IDLE_TIMEOUT` | No | `0s` | Idle timeout when a service does not set one. `0s` leaves long-lived sessions open. |
| `API_KEY` | Postgres mode | - | Single key for `/v1/*`, `/metrics`, and `/status`. |
| `API_KEYS` | No | - | Comma-separated keys. Overrides `API_KEY`. |
| `METRICS_TOKEN` | No | - | Credential for `/metrics`, `/status`, and `POST /v1/reload` when no API key is set. |
| `LOG_LEVEL` | No | `info` | `debug`, `info`, `warn`, or `error`. |
| `LOG_FORMAT` | No | `json` | `json` or `console`. |
| `LOG_CALLER` | No | `false` | Include caller file and line. |

## API

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/v1/services` | API key | List services. Postgres mode. |
| `POST` | `/v1/services` | API key | Create a service. |
| `POST` | `/v1/services/reconcile` | API key | Reapply stored services to listeners. |
| `GET` | `/v1/services/{id}` | API key | Get one service. |
| `PUT` | `/v1/services/{id}` | API key | Partial update. |
| `DELETE` | `/v1/services/{id}` | API key | Delete a service and close its sessions. |
| `POST` | `/v1/reload` | API key or metrics token | Env mode. Reload mappings and reconcile. |
| `GET` | `/healthz` | No | Alias of `/readyz`. |
| `GET` | `/readyz` | No | Tailscale is connected and healthy. |
| `GET` | `/livez` | No | Process is serving. |
| `GET` | `/metrics` | API key or metrics token | Prometheus metrics. |
| `GET` | `/status` | API key or metrics token | Live listeners, targets, and sessions. |

In env mode, `/v1/services` returns `503 SERVICE_UNAVAILABLE`.

### Service body

| Field | Description |
|---|---|
| `name` | Unique service name. |
| `source_port` | Unique port on the Tailscale node. |
| `target_addr` | Upstream hostname or IP. Loopback, unspecified, link-local, and multicast addresses are rejected. |
| `target_port` | Upstream port. |
| `protocol` | `tcp` (default) or `udp`. |
| `https` | Terminate TLS on the Tailscale side. TCP only. |
| `enabled` | `false` closes the listener and its established sessions. |
| `allow_users` | Tailscale login names. Empty, together with the other allow fields, allows any tailnet peer. |
| `allow_nodes` | Tailscale node name or MagicDNS name. |
| `allow_tags` | Tags such as `tag:db`. |
| `max_conns` | Connection cap. `0` uses `MAX_CONNS_PER_LISTENER`. |
| `idle_timeout_seconds` | Idle timeout in seconds. `0` uses `TCP_IDLE_TIMEOUT`. |

```json
{
  "name": "my-postgres",
  "source_port": 5432,
  "target_addr": "db.internal",
  "target_port": 5432,
  "protocol": "tcp",
  "https": false,
  "enabled": true,
  "allow_users": ["db@example.com"],
  "max_conns": 64,
  "idle_timeout_seconds": 0
}
```

`source_port` is the port you open on the forwarder's MagicDNS name. `target_addr:target_port` is the upstream. Removing or disabling a service cancels that listener and closes both ends of established sessions.

Hostnames are resolved at dial time. If a name later points at a forbidden address, that address is skipped. When every answer is forbidden, the dial fails. A literal IP is checked when the service is saved, and the forwarder dials that IP as given.

### Authentication

`/v1/services` requires `X-API-Key`. Keys come from `API_KEYS` or, when that list is empty, `API_KEY`. Comparison is constant-time. Only the SHA-256 hash of each key is kept in memory.

`/metrics` and `/status` use the API keys when any are configured. Otherwise they use `METRICS_TOKEN`. If neither is set, those routes return 401. Health routes stay open. Scrapers that used an open `/metrics` endpoint need one of these credentials.

A successful authenticated response includes `X-API-Key-Id`, a short hash prefix of the key that matched.

To rotate a key, add the new key to `API_KEYS`, deploy, then remove the old key. `/v1/*` is rate-limited per client IP at 20 requests/s with a burst of 40. Over the limit the API returns `429 RATE_LIMITED` and `Retry-After: 1`.

### Errors

```json
{
  "message": "source port already in use",
  "error_code": "SOURCE_PORT_IN_USE"
}
```

`extra` is present only when a code carries context, such as validation errors or a missing service id.

| `error_code` | HTTP | When |
|---|---|---|
| `INVALID_PARAMETERS` | 422 | Invalid body. `extra.validation_errors` lists `{ "key", "message" }`. |
| `MISSING_API_KEY` | 401 | `X-API-Key` is absent. |
| `INVALID_API_KEY` | 401 | `X-API-Key` does not match. |
| `SERVICE_NOT_FOUND` | 404 | Unknown id. `extra.service_id` is set. |
| `SOURCE_PORT_IN_USE` | 409 | `source_port` belongs to another service. |
| `NAME_IN_USE` | 409 | `name` belongs to another service. |
| `RECONCILE_FAILED` | 500 | The row was saved, but listeners were not updated. Call `POST /v1/services/reconcile`. |
| `SERVICE_UNAVAILABLE` | 503 | Management API is disabled in env mode. |
| `RATE_LIMITED` | 429 | Per-IP limit exceeded. |

`PUT /v1/services/{id}` updates only the fields present in the body.

`GET /readyz` and `GET /healthz` return `200 {"status":"ok"}` while Tailscale is healthy, and `503 {"status":"unhealthy"}` otherwise. `GET /livez` returns `200 {"status":"ok"}` while the process is up.

### Status

`GET /status` returns the listeners that are open, their targets, and the active sessions:

```json
{
  "listeners": [
    {
      "name": "my-postgres",
      "source_port": 5432,
      "protocol": "tcp",
      "target_addr": "db.internal",
      "target_port": 5432,
      "https": false,
      "active_sessions": 1,
      "sessions": [
        {"peer_user": "db@example.com", "peer_node": "laptop", "bytes_sent": 12, "bytes_received": 8}
      ]
    }
  ]
}
```

### Metrics

`GET /metrics` requires the same credential as `/status`.

| Metric | Type | Description |
|---|---|---|
| `forwarder_http_requests_total{method,status}` | counter | HTTP requests. |
| `forwarder_listeners_active` | gauge | Open listeners. |
| `forwarder_reconcile_errors_total` | counter | Listener reconcile errors. |
| `forwarder_tcp_connections_total{service,source_port}` | counter | Accepted TCP sessions. |
| `forwarder_tcp_rejected_total{service,source_port}` | counter | Sessions refused because the listener was at its cap. |
| `forwarder_tcp_dial_seconds{service,source_port}` | histogram | Time to dial the upstream. |
| `forwarder_sessions_active{service,source_port}` | gauge | Sessions open now. |
| `forwarder_bytes_total{service,source_port,direction}` | counter | Bytes copied. `direction` is `sent` or `received`. |
| `forwarder_tailscale_unhealthy_total` | counter | Tailscale health-check failures. |

### Examples

```shell
export API_KEY=your-api-key
export BASE=http://127.0.0.1:8080

curl -s "$BASE/v1/services" -H "X-API-Key: $API_KEY"
curl -s -X POST "$BASE/v1/services" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" \
  -d '{"name":"db","source_port":5432,"target_addr":"db.internal","target_port":5432,"enabled":true}'
curl -s -X POST "$BASE/v1/services/reconcile" -H "X-API-Key: $API_KEY"
curl -s "$BASE/status" -H "X-API-Key: $API_KEY"
curl -s "$BASE/metrics" -H "X-API-Key: $API_KEY"
curl -s "$BASE/healthz"
```

From a tailnet peer, `forwarder-hostname.tailnet.ts.net:5432` reaches `db.internal:5432`.

## HTTPS

Prefix a mapping with `https:` to terminate TLS with the certificate from the Tailscale local client. Clients must use TLS. The tailnet needs MagicDNS and HTTPS.

```shell
CONNECTION_MAPPING_01=https:443:web.internal:8080
```

## UDP

Prefix a mapping with `udp:`, or set `"protocol": "udp"` in postgres mode. HTTPS does not apply to UDP. The forwarder keeps one upstream flow per remote peer until the flow is idle or the listener stops.

```shell
CONNECTION_MAPPING_02=udp:53:10.0.0.2:53
```

## Allowlists

An empty allowlist accepts any tailnet peer that the tailnet ACL already allows. A non-empty allowlist checks the Tailscale user, node name, or tag from WhoIs. If the lookup fails, or the node has no identity resolver, a restricted service rejects the session. An unrestricted service still accepts it and logs an empty identity when lookup fails.

Each accepted connection logs `peer_user` and `peer_node`.

## Logging

Logs use [zerolog](https://github.com/rs/zerolog). JSON is the default. `LOG_FORMAT=console` is the readable form.

| Variable | Default | Description |
|---|---|---|
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `LOG_FORMAT` | `json` | `json` or `console`. |
| `LOG_CALLER` | `false` | Add caller file and line. |

## Shutdown and reload

On `SIGINT` or `SIGTERM` the process:

1. Stops the HTTP server with a 10s timeout.
2. Closes listeners and both ends of established sessions.
3. Waits up to 30s for those copies to finish.
4. Closes the database pool, when postgres mode is on, and shuts down Tailscale.

On `SIGHUP` in env mode the process reloads mappings and reconciles listeners. In postgres mode `SIGHUP` is ignored.

## One forwarder per private network

Private networks do not share a route table. Run one forwarder for each network you want to expose. Do not use one forwarder as a subnet router for overlapping ranges. Overlapping subnets belong to Tailscale [4via6 subnet routers](https://tailscale.com/kb/1019/subnets#4via6). This process only forwards explicit source-port mappings.

## State

By default a new container registers a new Tailscale node. To keep the same node:

1. Set `TS_STATE_DIR` to a writable directory.
2. Set `TS_EPHEMERAL=false`.
3. Use a non-ephemeral auth key.

The container runs as uid 65532. Mount a volume at the state directory and give that user write access. Without a volume, state is lost on restart and the auth key must be reusable.

## Image verification

A published release is rejected unless its tag is `vMAJOR.MINOR.PATCH` and its commit is on `main`. The workflow signs the multi-arch index digest with the GitHub Actions identity of this repository and attaches an SPDX SBOM attestation to that same digest. `latest` points at the newest published release.

```bash
IMAGE=ghcr.io/lucaswilliameufrasio/tailscale-forwarder
DIGEST=$(docker buildx imagetools inspect "$IMAGE:vX.Y.Z" --format '{{.Manifest.Digest}}')
IDENTITY='^https://github.com/lucaswilliameufrasio/tailscale-forwarder/\.github/workflows/ghcr-publish\.yml@refs/tags/v[0-9]+\.[0-9]+\.[0-9]+$'

cosign verify \
  --certificate-identity-regexp "$IDENTITY" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  "$IMAGE@$DIGEST"

cosign verify-attestation --type spdxjson \
  --certificate-identity-regexp "$IDENTITY" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  "$IMAGE@$DIGEST"
```

Replace `vX.Y.Z` with the release tag. Releases published before this check do not carry the SBOM attestation.

## Architecture

```
.
├── cmd/
│   ├── api/                 # Process entrypoint
│   └── migrate/             # Goose migration command
├── internal/
│   ├── app/                 # Wiring, signals, shutdown
│   ├── config/              # Environment configuration
│   ├── httpserver/          # Router, auth, handlers
│   ├── metrics/             # Prometheus collectors
│   ├── proxies/             # Model, validation, env provider
│   │   └── postgres/        # PostgreSQL repository
│   ├── tailscale/           # tsnet server, listeners, identity
│   └── tcp/                 # Dial, copy, and idle timeout
├── pkg/
│   ├── logger/              # Structured logging
│   └── text/                # String utilities
├── database/
│   └── migrations/          # Goose SQL migrations
└── deploy/
    └── k8s/                 # Example Kubernetes manifests
```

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

   The optional `https:` protocol prefix enables TLS termination on the Tailscale side. If omitted, the listener is a plain TCP listener.

   You can set multiple mappings by incrementing the `CONNECTION_MAPPING_` prefix.

4. Connect to the machine's hostname on the configured source port.

## Usage (postgres mode)

1. Set `CONTROL_SOURCE=postgres` and provide `DATABASE_URL`.

2. Run database migrations:

   ```shell
   goose -dir database/migrations up
   ```

   Or via Docker:
   ```shell
   go run ./cmd/migrate
   ```

3. Use the `/v1/services` API to manage proxied services at runtime.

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

## API (postgres mode only)

Base path: `/v1`

| Method   | Path                 | Description          |
|----------|----------------------|----------------------|
| `GET`    | `/v1/services`       | List all services    |
| `POST`   | `/v1/services`       | Create a service     |
| `GET`    | `/v1/services/{id}`  | Get a service by ID  |
| `PUT`    | `/v1/services/{id}`  | Update a service     |
| `DELETE` | `/v1/services/{id}`  | Delete a service     |
| `GET`    | `/healthz`           | Health check         |

### Service request body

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

## State Persistence

By default, each container restart registers a new Tailscale machine. To maintain the same machine identity across restarts:

1. Attach a persistent volume (e.g. at `/var/lib/tailscale`).
2. Set `TS_STATE_DIR` to the volume mount path.
3. Set `TS_EPHEMERAL=false`.
4. Use a non-ephemeral Tailscale auth key.

## Architecture

```
.
├── cmd/
│   ├── api/                 # App binary entrypoint
│   └── migrate/             # Database migration tool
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

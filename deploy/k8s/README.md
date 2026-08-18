# Deploy on Kubernetes

## Prerequisites

- Kubernetes 1.29+
- CloudNativePG operator (optional, for the DB example)
- An image registry with the built image

## Steps

1. Create the namespace:

   ```shell
   kubectl apply -f deploy/k8s/namespace.yaml
   ```

2. Create the ServiceAccount, ConfigMap and Secret:

   ```shell
   kubectl apply -f deploy/k8s/serviceaccount.yaml
   kubectl apply -f deploy/k8s/configmap.yaml
   cp deploy/k8s/secret.example.yaml deploy/k8s/secret.yaml   # then edit values
   kubectl apply -f deploy/k8s/secret.yaml
   ```

3. (Optional) Deploy PostgreSQL via CloudNativePG:

   ```shell
   kubectl apply -f deploy/k8s/examples/cloudnativepg/cluster.yaml
   ```

   Then update the Secret's `DATABASE_URL` to point to the CNPG service.

4. Run migrations:

   ```shell
   kubectl apply -f deploy/k8s/job-migrate.yaml
   ```

5. Deploy the app:

   ```shell
   kubectl apply -f deploy/k8s/deployment.yaml
   kubectl apply -f deploy/k8s/service.yaml
   ```

6. (Optional) Expose the API temporarily:

   ```shell
   kubectl apply -f deploy/k8s/examples/expose-dev/ingress.yaml
   ```

   > The management API (`/v1/*`) is plain HTTP and protected only by
   > `X-API-Key`. Do **not** expose it beyond a trusted network, and terminate
   > TLS at the ingress if it must be reachable over the internet.

## Environment Variables

| Variable           | Source    | Description                     |
|--------------------|-----------|---------------------------------|
| `CONTROL_SOURCE`   | ConfigMap | `env` or `postgres`             |
| `TS_EPHEMERAL`     | ConfigMap | Tailscale ephemeral mode        |
| `TS_AUTHKEY`       | Secret    | Tailscale auth key              |
| `TS_HOSTNAME`      | Secret    | Tailscale machine hostname      |
| `DATABASE_URL`     | Secret    | PostgreSQL connection string    |

## Migrations

Migrations use `goose` and are run as a Kubernetes Job before the Deployment.

The Job runs `/bin/migrate up` and skips if `CONTROL_SOURCE != postgres`. It fails if `CONTROL_SOURCE=postgres` but `DATABASE_URL` is not set. Both values come from the ConfigMap and Secret respectively.

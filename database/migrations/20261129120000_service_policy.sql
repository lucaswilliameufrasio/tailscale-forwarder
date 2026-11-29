-- +goose Up
ALTER TABLE proxies_services ADD COLUMN IF NOT EXISTS protocol TEXT NOT NULL DEFAULT 'tcp';
ALTER TABLE proxies_services ADD COLUMN IF NOT EXISTS allow_users TEXT NOT NULL DEFAULT '';
ALTER TABLE proxies_services ADD COLUMN IF NOT EXISTS allow_nodes TEXT NOT NULL DEFAULT '';
ALTER TABLE proxies_services ADD COLUMN IF NOT EXISTS allow_tags TEXT NOT NULL DEFAULT '';
ALTER TABLE proxies_services ADD COLUMN IF NOT EXISTS max_conns INTEGER NOT NULL DEFAULT 0;
ALTER TABLE proxies_services ADD COLUMN IF NOT EXISTS idle_timeout_seconds INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX IF NOT EXISTS proxies_services_name_key ON proxies_services (name);

-- +goose Down
DROP INDEX IF EXISTS proxies_services_name_key;
ALTER TABLE proxies_services DROP COLUMN IF EXISTS idle_timeout_seconds;
ALTER TABLE proxies_services DROP COLUMN IF EXISTS max_conns;
ALTER TABLE proxies_services DROP COLUMN IF EXISTS allow_tags;
ALTER TABLE proxies_services DROP COLUMN IF EXISTS allow_nodes;
ALTER TABLE proxies_services DROP COLUMN IF EXISTS allow_users;
ALTER TABLE proxies_services DROP COLUMN IF EXISTS protocol;

# Goose migration policy

Use Goose v3.29.0 (upstream stable release checked on 2026-10-27).
The module and production builder are pinned to the requested Go 1.27.3.
Makefile and CI upward migrations use `-allow-missing`; the production migrator
uses `goose.WithAllowMissing()`. Older pending versions execute without replaying
applied versions. SQL errors still fail deployment; rollback behavior is unchanged.

Generate new files with `make migrate-create`; never rewrite published migrations
or the database version table. Out-of-order execution does not resolve schema
dependencies: validate both fresh installs and upgrades from deployed versions.

The migration regression uses a temporary SQLite fixture and this checkout's absolute path.
Source: <https://github.com/pressly/goose/releases/tag/v3.29.0>.

## Local verification — 2026-10-27

- Fresh isolated PostgreSQL migration chain passed.
- Uncached unit suite: 183 passing cases; integration-enabled suite: 184 passing
  cases on each of two runs, including the production migrator regression.
- Full formatting, lint, vet, build and changed-workflow actionlint passed;
  shared CLI regression passed. golangci-lint v2.15.0 supports Go 1.27.3.
- The Go 1.26.6 scan found twelve reachable standard-library advisories. On
  Go 1.27.3, govulncheck reports zero reachable vulnerabilities; one advisory remains
  only at module level without a reachable imported package or symbol.
- Go 1.27.3 race-enabled tests passed; statement coverage is 69.2%, above CI's 65% gate.
- Goose requires PGX 5.11; pgxmock/v4 lacks the new `Rows.TypeMap` method.
  Tests now use upstream pgxmock/v5 v5.2.0, which explicitly supports that contract.
- No production database, deployment or merge was performed.

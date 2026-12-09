# Contributing

## Running tests

The default test run needs no external services:

```sh
go test ./...
```

This runs the builder/unit tests plus SQLite (in-memory) integration tests.
Tests that target an unselected backend are reported as skipped with a reason.

### Selecting database backends

Integration backends are selected with `DBR_TEST_BACKENDS`, a comma-separated
list of `mysql`, `postgres`, `sqlite3` and `mssql`, or `all`.

| Variable | Purpose |
|---|---|
| `DBR_TEST_BACKENDS` | Backends to run. When unset: `sqlite3` plus every backend whose DSN is set. |
| `DBR_TEST_MYSQL_DSN` | MySQL DSN. Must include `parseTime=true`. |
| `DBR_TEST_POSTGRES_DSN` | PostgreSQL DSN (URL form with a query string). |
| `DBR_TEST_MSSQL_DSN` | SQL Server DSN. |

A backend that is selected (or configured via its DSN) must be reachable: the
test binary fails before running any test if its DSN is missing or the server
does not answer a ping. Backends are never silently skipped once requested.

The tests drop and recreate their tables (`dbr_people`, `null_types`, …).
Only point the DSNs at disposable databases.

### Local database harness

`scripts/test-db.sh` manages disposable containers defined in
[`test/compose.yaml`](test/compose.yaml). It needs Docker with Compose v2
(`docker compose` or `docker-compose`). Containers bind to `127.0.0.1` on
non-default ports (MySQL 33306, PostgreSQL 55432, SQL Server 14330; override
with `DBR_TEST_MYSQL_PORT`, `DBR_TEST_POSTGRES_PORT`, `DBR_TEST_MSSQL_PORT`)
and use throwaway credentials that exist only in those containers.

```sh
scripts/test-db.sh test mysql,postgres,sqlite3   # start, wait for health, go test ./...
scripts/test-db.sh test all -- -race -v .         # extra go test arguments after --
scripts/test-db.sh up postgres                    # start only
eval "$(scripts/test-db.sh env postgres)"         # export DSNs into your shell
scripts/test-db.sh down                           # stop and delete all test data
```

MySQL and PostgreSQL data live on tmpfs, so `down` (or a container restart)
discards everything.

### SQL Server on Apple Silicon

Microsoft publishes SQL Server Linux images for amd64 only. Under Docker
Desktop with Rosetta emulation it may work; under QEMU-based runtimes (for
example Colima without Rosetta) `sqlservr` typically exits at startup with an
address-space error. If it does not start locally, rely on CI (standard amd64
GitHub-hosted runners) for SQL Server coverage, or run the harness on an
amd64 host.

### Test isolation

All backends share one schema per database and tests reset tables globally, so
database tests must not call `t.Parallel()`. Go runs packages in separate
processes, but only the root package touches databases.

`TestTimeout` is quarantined because its 1ns deadline races statement
completion; run it with `DBR_TEST_RACY_TIMEOUT=1`. See
[#7](https://github.com/austintaylor/dbr/issues/7).

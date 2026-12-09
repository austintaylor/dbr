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

## Continuous integration

[`.github/workflows/test.yml`](.github/workflows/test.yml) runs only for pull
requests, on standard GitHub-hosted `ubuntu-24.04` (amd64) runners using the same
`test/compose.yaml` and `scripts/test-db.sh` as local development:

- **unit**: vet and `go test -race` with SQLite only, on Go `oldstable` and
  `stable`, plus a consumer build that fails if a test-only driver leaks into
  a dependent module's build.
- **integration**: one job per server backend (MySQL, PostgreSQL, SQL Server)
  with `-race`; the job fails unless the test binary reports exactly that
  backend as selected.
- **coverage**: all backends together, publishing the complete-suite
  statement coverage in the job summary and a `coverage.out` artifact kept for
  7 days. Benchmarks are run once to keep them compiling.

Database containers are disposable and torn down after each job. Workflows
use `pull_request` (never `pull_request_target`), a read-only token, no
secrets, SHA-pinned actions and digest-pinned images, and cancel superseded
runs.

Cost assumptions: standard GitHub-hosted runners are free for public
repositories. Larger runners, artifact/cache storage beyond the free quota,
and any cloud database resources are not; this workflow uses none of them
except a short-lived coverage artifact.

## Supported versions and dependency policy

- **Go**: the two releases currently supported by the Go team (CI tests
  `oldstable` and `stable`). The `go` directive in `go.mod` is the older of
  those; raise it when a Go release reaches end of life.
- **Databases** (see `test/compose.yaml`): MySQL 8.4 LTS, PostgreSQL 18,
  SQL Server 2025 (Developer edition) and the SQLite bundled with
  `mattn/go-sqlite3`.
- **Drivers** are test-only dependencies: dbr itself imports no database
  driver, so consumers choose their own. Tests use `go-sql-driver/mysql`,
  `lib/pq`, `mattn/go-sqlite3` and `microsoft/go-mssqldb` (the maintained
  successor of `denisenkom/go-mssqldb`). pgx is not exercised yet.

Dependabot proposes weekly grouped updates for Go modules, GitHub Actions
(SHA-pinned) and the compose images (digest-pinned). The `security` workflow
runs `govulncheck` on the library and, separately, including tests, plus
CodeQL, on every PR and weekly.

Triage: the repository owner reviews Dependabot PRs and scan results. Classify
each finding by reachability and scope before acting: standard-library
findings usually mean the CI or local toolchain is behind a patch release;
findings only reachable from tests or test drivers do not affect consumers.
A clean scan is not a claim that dbr or a consuming service is secure.

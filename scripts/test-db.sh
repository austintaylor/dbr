#!/usr/bin/env bash
# Manage disposable databases for dbr integration tests.
#
#   scripts/test-db.sh up   [backends]   start containers and wait until healthy
#   scripts/test-db.sh test [backends] [-- go test args]
#                                        run go test against the selected backends
#   scripts/test-db.sh env  [backends]   print DBR_TEST_* exports for your shell
#   scripts/test-db.sh down              stop containers and delete their data
#
# backends: comma-separated mysql,postgres,sqlite3,mssql or "all" (default).
# sqlite3 runs in-process and needs no container.
set -euo pipefail

cd "$(dirname "$0")/.."
compose() {
  if docker compose version >/dev/null 2>&1; then
    docker compose -f test/compose.yaml "$@"
  elif command -v docker-compose >/dev/null 2>&1; then
    docker-compose -f test/compose.yaml "$@"
  else
    echo "Docker Compose v2 is required (docker compose or docker-compose)" >&2
    return 1
  fi
}

usage() { sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'; exit 2; }

cmd=${1:-}; [ -n "$cmd" ] || usage; shift
backends=all
if [ $# -gt 0 ] && [ "$1" != "--" ]; then backends=$1; shift; fi
[ "${1:-}" = "--" ] && shift

[ "$backends" = all ] && backends=mysql,postgres,sqlite3,mssql

services=()
IFS=, read -r -a selected <<<"$backends"
for b in "${selected[@]}"; do
  case "$b" in
    mysql|postgres|mssql) services+=("$b") ;;
    sqlite3) ;;
    *) echo "unknown backend: $b" >&2; exit 2 ;;
  esac
done

print_env() {
  echo "export DBR_TEST_BACKENDS=$backends"
  for s in "${services[@]}"; do
    case "$s" in
      mysql) echo "export DBR_TEST_MYSQL_DSN='root:dbr-test-root@tcp(127.0.0.1:${DBR_TEST_MYSQL_PORT:-33306})/dbr_test?parseTime=true'" ;;
      postgres) echo "export DBR_TEST_POSTGRES_DSN='postgres://dbr:dbr-test-password@127.0.0.1:${DBR_TEST_POSTGRES_PORT:-55432}/dbr_test?sslmode=disable'" ;;
      mssql) echo "export DBR_TEST_MSSQL_DSN='sqlserver://sa:dbr-Test-Passw0rd@127.0.0.1:${DBR_TEST_MSSQL_PORT:-14330}?database=master'" ;;
    esac
  done
}

up() {
  [ ${#services[@]} -eq 0 ] && return
  compose up -d --wait --wait-timeout "${DBR_TEST_WAIT_TIMEOUT:-300}" "${services[@]}"
}

case "$cmd" in
  up) up ;;
  env) print_env ;;
  down) compose down --volumes --remove-orphans ;;
  test)
    up
    eval "$(print_env)"
    go test -count=1 "${@:-./...}"
    ;;
  *) usage ;;
esac

#!/usr/bin/env bash
# Executa os testes da API com PostgreSQL e Dragonfly descartáveis. Requer somente Docker.
# Argumentos extras vão para "go test", por exemplo: scripts/test-api.sh -run TestRoles
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
id="notax-test-$$"
cleanup() {
  docker rm -f "$id-pg" "$id-df" >/dev/null 2>&1 || true
  docker network rm "$id" >/dev/null 2>&1 || true
}
trap cleanup EXIT
docker network create "$id" >/dev/null
docker run -d --name "$id-pg" --network "$id" --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=test \
  postgres:18-alpine -c fsync=off -c max_connections=400 >/dev/null
docker run -d --name "$id-df" --network "$id" --ulimit memlock=-1 \
  docker.dragonflydb.io/dragonflydb/dragonfly:v2.2.1 --proactor_threads=1 --maxmemory=256mb >/dev/null
for _ in $(seq 60); do
  docker exec "$id-pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1 && ready=1 && break
  sleep 0.5
done
[ "${ready:-}" ] || { echo "PostgreSQL não iniciou" >&2; exit 1; }
docker run --rm --network "$id" -v notax-go-cache:/go -v "$root":/src:ro -w /src/services/api \
  -e GOCACHE=/go/build -e GOFLAGS=-mod=readonly \
  -e NOTAX_TEST_DATABASE_URL="postgres://postgres:test@$id-pg:5432/postgres" \
  -e NOTAX_TEST_DRAGONFLY_ADDR="$id-df:6379" \
  -e NOTAX_SCALE \
  golang:1.26-alpine sh -c 'test -z "$(gofmt -l .)" || { echo "gofmt pendente:"; gofmt -l .; exit 1; }
    go vet ./... && go test -count=1 "$@" ./...' sh "$@"

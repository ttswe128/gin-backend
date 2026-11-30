#!/usr/bin/env bash
# Differential parity test: Gin backend vs the Spring Boot reference.
#
# Starts two fresh PostgreSQL 18 containers seeded from the reference's db/init scripts (with
# log_statement=all), runs the Spring jar against one and the Gin binary against the other, replays the
# request corpus on both and diffs everything (see parity_test.go). Cleans up on exit.
#
# Usage: parity/run.sh [path-to-spring-boot-backend]     (default: ../spring-boot-backend)
# Needs: docker, JDK 25, Go. Ports: 55433/55434 (Postgres), 18080 (Spring), 18081 (Gin).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SPRING_DIR="$(cd "${1:-$ROOT/../spring-boot-backend}" && pwd)"
WORK="$(mktemp -d)"
PIDS=()

cleanup() {
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  docker rm -f parity-pg-spring parity-pg-gin >/dev/null 2>&1 || true
  echo "logs kept in $WORK"
}
trap cleanup EXIT

start_pg() { # name port
  docker rm -f "$1" >/dev/null 2>&1 || true
  docker run -d --name "$1" -p "$2:5432" \
    -e POSTGRES_DB=postgres-db -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=postgres \
    -v "$SPRING_DIR/db/init:/docker-entrypoint-initdb.d:ro" \
    postgres:18 -c log_statement=all -c "log_line_prefix=%m [%p] " >/dev/null
}
wait_pg() {
  until docker logs "$1" 2>&1 | grep -q 'PostgreSQL init process complete'; do sleep 1; done
  until docker exec "$1" pg_isready -U postgres -d postgres-db -h 127.0.0.1 >/dev/null 2>&1; do sleep 1; done
}
wait_http() { # url pid log
  for _ in $(seq 120); do
    curl -fs "$1" >/dev/null && return 0
    if ! kill -0 "$2" 2>/dev/null; then echo "backend exited; last log lines:"; tail -20 "$3"; exit 1; fi
    sleep 1
  done
  echo "timed out waiting for $1"; tail -20 "$3"; exit 1
}

echo "==> starting databases"
start_pg parity-pg-spring 55433
start_pg parity-pg-gin 55434

echo "==> building"
JAR=$(ls "$SPRING_DIR"/build/libs/*-SNAPSHOT.jar 2>/dev/null | head -1 || true)
if [ -z "$JAR" ]; then (cd "$SPRING_DIR" && ./gradlew bootJar --no-daemon -q); JAR=$(ls "$SPRING_DIR"/build/libs/*-SNAPSHOT.jar | head -1); fi
(cd "$ROOT" && go build -o "$WORK/gin-backend" ./cmd/api)

wait_pg parity-pg-spring
wait_pg parity-pg-gin

echo "==> starting backends"
DB_PORT=55433 SERVER_PORT=18080 java -XX:+UseG1GC -jar "$JAR" >"$WORK/spring.log" 2>&1 &
SPRING_PID=$!; PIDS+=($SPRING_PID)
# Run from $WORK so the repo's .env is not loaded, and pin DATABASE_URL: it takes precedence over DB_*.
(cd "$WORK" && exec env DATABASE_URL=postgres://postgres:postgres@localhost:55434/postgres-db \
  SERVER_PORT=18081 GIN_MODE=release ./gin-backend >"$WORK/gin.log" 2>&1) &
GIN_PID=$!; PIDS+=($GIN_PID)
wait_http http://localhost:18080/actuator/health/readiness $SPRING_PID "$WORK/spring.log"
wait_http http://localhost:18081/health/readiness $GIN_PID "$WORK/gin.log"

echo "==> running parity test"
cd "$ROOT/parity"
PARITY_SPRING_URL=http://localhost:18080 PARITY_SPRING_PG=parity-pg-spring \
PARITY_SPRING_DSN=postgres://postgres:postgres@localhost:55433/postgres-db \
PARITY_GIN_URL=http://localhost:18081 PARITY_GIN_PG=parity-pg-gin \
PARITY_GIN_DSN=postgres://postgres:postgres@localhost:55434/postgres-db \
  go test -tags parity -count=1 -v . "${@:2}"

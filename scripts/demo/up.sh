#!/usr/bin/env bash
# Start the temporary demo stack: own compose project, own volume,
# app on 127.0.0.1:18090 only, no SMTP. Usage: up.sh [repo-dir]
set -euo pipefail
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
REPO_DIR=${1:-$(cd "$SCRIPT_DIR/../.." && pwd)}
TMP_DIR=${DEMO_TMP_DIR:-/home/shin/h1-runs/rts-20261219/demo-tmp}
mkdir -p "$TMP_DIR"
chmod 700 "$TMP_DIR"
if [ ! -f "$TMP_DIR/app.env" ]; then
  umask 077
  {
    echo "ADMIN_PASSWORD=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')"
    echo 'COOKIE_SECURE=false'
    echo 'PUBLIC_BASE_URL=http://127.0.0.1:18090'
  } > "$TMP_DIR/app.env"
  chmod 600 "$TMP_DIR/app.env"
fi
cat > "$TMP_DIR/compose.yml" <<EOF
services:
  db:
    image: postgres:16
    environment:
      POSTGRES_USER: postgres
      POSTGRES_PASSWORD: demo-only
      POSTGRES_DB: seats_demo
    volumes:
      - db-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres -d seats_demo"]
      interval: 3s
      timeout: 3s
      retries: 20
  app:
    build:
      context: $REPO_DIR
      dockerfile: Dockerfile
    image: es-demo-app
    env_file:
      - $TMP_DIR/app.env
    environment:
      DATABASE_URL: postgres://postgres:demo-only@db:5432/seats_demo?sslmode=disable
      PORT: 8080
      SMTP_URL: ''
      MAIL_FROM: ''
    ports:
      - '127.0.0.1:18090:8080'
    depends_on:
      db:
        condition: service_healthy
volumes:
  db-data:
EOF
flock /tmp/es-heavy.lock docker compose -p es-demo -f "$TMP_DIR/compose.yml" build app
docker compose -p es-demo -f "$TMP_DIR/compose.yml" up -d
for i in $(seq 1 60); do
  if curl -fsS http://127.0.0.1:18090/api/health >/dev/null 2>&1; then
    echo 'demo up: http://127.0.0.1:18090 (project es-demo)'
    exit 0
  fi
  sleep 2
done
echo 'demo app did not become healthy' >&2
docker compose -p es-demo -f "$TMP_DIR/compose.yml" ps >&2
exit 1

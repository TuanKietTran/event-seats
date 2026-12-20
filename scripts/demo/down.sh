#!/usr/bin/env bash
# Remove the demo stack, its volumes, and the demo-tmp dir.
set -euo pipefail
TMP_DIR=${DEMO_TMP_DIR:-/home/shin/h1-runs/rts-20261219/demo-tmp}
if [ -f "$TMP_DIR/compose.yml" ]; then
  docker compose -p es-demo -f "$TMP_DIR/compose.yml" down -v --remove-orphans || true
fi
docker image rm es-demo-app >/dev/null 2>&1 || true
rm -rf "$TMP_DIR"
echo 'demo down: project, volumes and demo-tmp removed'

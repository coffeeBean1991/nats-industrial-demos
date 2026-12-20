#!/usr/bin/env bash
# Start the stacks in order: hub, gateway, edge.
#
#   ./scripts/up.sh                 # all three stacks
#   ./scripts/up.sh edge            # only the edge stack
#
# A missing .env is created from .env.example.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

if [ $# -eq 0 ]; then set -- hub gateway edge; fi

for stack in "$@"; do
  dir="$ROOT/$stack"
  if [ ! -f "$dir/docker-compose.yml" ]; then
    echo "unknown stack: $stack (expected hub, gateway or edge)" >&2
    exit 1
  fi
  if [ ! -f "$dir/.env" ]; then
    cp "$dir/.env.example" "$dir/.env"
    echo "created $stack/.env from .env.example - check its values"
  fi
  echo "==> starting $stack"
  (cd "$dir" && docker compose up -d --build)
done

cat <<'MSG'

Stacks are up. Give the edge ~10 s to connect to the PLC, then:
  Grafana     http://localhost:3000   (Unified Namespace: tanks)
  Watcher     ./scripts/watch-streams.sh
  Namespace   ./scripts/uns-watch.sh catalog
MSG

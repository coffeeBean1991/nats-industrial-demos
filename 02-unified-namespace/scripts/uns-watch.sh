#!/usr/bin/env bash
# Watch the Unified Namespace from any tier, for recording.
#
#   ./scripts/uns-watch.sh values  [filter] [tier]   live values on the subjects
#   ./scripts/uns-watch.sh state   [filter] [tier]   current values (KV uns-state)
#   ./scripts/uns-watch.sh catalog [filter] [tier]   metadata (KV uns-meta)
#   ./scripts/uns-watch.sh get <key>        [tier]   one key from both buckets
#
# filter is a subject with wildcards, default "mycompany.>", for example
#   "mycompany.*.*.*.*.level"            the level of every tank, everywhere
#   "mycompany.myplant.myarea.line1.>"   everything on line 1
# tier is edge (default), gateway or hub: the same commands work on each.
set -euo pipefail

usage() { sed -n '2,13p' "$0" >&2; exit 1; }
[ $# -ge 1 ] || usage
mode="$1"; shift

case "$mode" in
  values|state|catalog)
    filter="${1:-mycompany.>}"; tier="${2:-edge}"
    box="nats-box-$tier"
    case "$mode" in
      values)  exec docker exec -it "$box" nats sub "$filter" ;;
      state)   exec docker exec -it "$box" nats kv watch uns-state "$filter" ;;
      catalog) exec docker exec -it "$box" nats kv watch uns-meta "$filter" ;;
    esac
    ;;
  get)
    [ $# -ge 1 ] || usage
    key="$1"; tier="${2:-edge}"; box="nats-box-$tier"
    echo "== uns-state ($tier)"
    docker exec "$box" nats kv get uns-state "$key" --raw; echo
    echo "== uns-meta ($tier)"
    docker exec "$box" nats kv get uns-meta "$key" --raw; echo
    ;;
  *) usage ;;
esac

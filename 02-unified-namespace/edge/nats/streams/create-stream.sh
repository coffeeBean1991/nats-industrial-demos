#!/bin/sh
# Runs in nats-box. Waits for JetStream, then creates the streams and KV
# buckets defined in the JSON files passed as arguments. A KV bucket is a
# stream named KV_<bucket>.
set -e

until nats account info >/dev/null 2>&1; do
  echo "waiting for JetStream at $NATS_URL"
  sleep 1
done

for config in "$@"; do
  name=$(sed -n 's/.*"name": *"\([^"]*\)".*/\1/p' "$config" | head -n1)
  if nats stream info "$name" >/dev/null 2>&1; then
    # The CLI can't edit KV buckets without a prompt, so keep existing ones.
    case "$name" in
      KV_*) ;;
      *) nats stream edit "$name" --config "$config" --force ;;
    esac
  else
    nats stream add --config "$config"
  fi
  nats stream info "$name"
done

# Keep the container running for the nats CLI
exec tail -f /dev/null

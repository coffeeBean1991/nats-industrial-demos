#!/bin/sh
# Runs in nats-box. Waits for JetStream, then creates or updates the stream
# defined in the JSON file $1.
set -e
config="$1"
name=$(sed -n 's/.*"name": *"\([^"]*\)".*/\1/p' "$config" | head -n1)

until nats account info >/dev/null 2>&1; do
  echo "waiting for JetStream at $NATS_URL"
  sleep 1
done

if nats stream info "$name" >/dev/null 2>&1; then
  nats stream edit "$name" --config "$config" --force
else
  nats stream add --config "$config"
fi
nats stream info "$name"

# Keep the container running for the nats CLI
exec tail -f /dev/null

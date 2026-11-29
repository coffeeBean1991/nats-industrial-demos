# Edge stack

Runs next to the PLC: reads the CODESYS tags over OPC UA and stores every
value change in the `PLANT_EDGE` JetStream stream, which the gateway sources
over a leaf node connection. While the uplink is down, the edge keeps
storing; nothing is lost.

| Service | Role |
|---------|------|
| `opcua-connector` | Finds every `TankType` object in the OPC UA server, writes its metadata to the `uns-meta` KV bucket, JetStream publish to `mycompany.myplant.myarea.line1.<equipment>.<tag>` |
| `nats-edge` | NATS server, JetStream domain `edge`, leaf node of the gateway |
| `nats-box-edge` | Creates `PLANT_EDGE` and the `uns-state` and `uns-meta` KV buckets at startup, then available for `nats` CLI use |
| `nats-exporter-edge` | NATS monitoring as Prometheus metrics |
| `fluentbit-edge` | Forwards those metrics to the gateway's Fluent Bit |

## Run

```bash
cp .env.example .env      # then set OPCUA_ENDPOINT etc.
docker compose up -d --build
```

The location prefix and the equipment types to look for are in `opcua-connector/config.yaml`.

## Check

```bash
docker compose logs -f opcua-connector                       # "-> mycompany.myplant.myarea.line1.tank01.level [PLANT_EDGE #123] 152.3"
docker exec nats-box-edge nats stream info PLANT_EDGE        # message count growing
docker exec nats-box-edge nats sub 'mycompany.>'             # live values
```

Until the gateway stack is running, `nats-edge` and `fluentbit-edge` log
connection retries to the gateway. That's expected: the edge buffers
everything locally until the gateway is there.

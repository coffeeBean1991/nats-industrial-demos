# Edge stack

Runs next to the PLC: finds the tanks in the OPC UA server and stores every
value change in the `PLANT_EDGE` JetStream stream, which the gateway sources
over a leaf node connection. If the gateway can't be reached, the edge keeps
storing and the gateway catches up later.

| Service | Role |
|---------|------|
| `opcua-connector` | Finds every `TankType` object in the OPC UA server, writes its metadata to the `uns-meta` KV bucket and publishes its values to `mycompany.myplant.myarea.line1.<equipment>.<tag>` |
| `nats-edge` | NATS server, JetStream domain `edge`, leaf node of the gateway |
| `nats-box-edge` | Creates `PLANT_EDGE` and the `uns-state` and `uns-meta` KV buckets at startup, then available for `nats` CLI use |
| `nats-exporter-edge` | NATS monitoring as Prometheus metrics |
| `fluentbit-edge` | Forwards those metrics to the gateway's Fluent Bit |

## Run

```bash
cp .env.example .env
```

Set `OPCUA_ENDPOINT` in `.env` to the address of the PLC. If the gateway runs on
another device, set its address too. Then start the stack:

```bash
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
connection errors. This is normal. The edge stores the data until the gateway
is available.

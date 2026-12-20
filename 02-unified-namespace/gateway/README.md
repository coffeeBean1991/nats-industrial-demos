# Gateway stack

Runs in the DMZ, between the plant and the IT network. The edge connects here
as a leaf node, and the `PLANT_GATEWAY` stream sources `PLANT_EDGE` through the
edge's JetStream domain (`$JS.edge.API`). The gateway in turn connects to
the hub as a leaf node. If the hub can't be reached, the gateway keeps storing
and the hub catches up later.

| Service | Role |
|---------|------|
| `nats-gateway` | NATS server, JetStream domain `gateway`; leaf port for the edge, leaf node of the hub |
| `nats-box-gateway` | Creates `PLANT_GATEWAY` and copies of the `uns-state` and `uns-meta` KV buckets at startup, then available for `nats` CLI use |
| `nats-exporter-gateway` | NATS monitoring as Prometheus metrics |
| `fluentbit-gateway` | Receives the edge metrics, adds its own, forwards both to the hub |

`PLANT_GATEWAY` has no subjects, only a source. NATS messages also cross leaf
node connections, so a stream that also listened on `mycompany.>` would store every
reading twice.

## Run

```bash
cp .env.example .env
docker compose up -d
```

If the hub runs on another machine, set its address in `.env` first.

## Check

```bash
docker exec nats-box-gateway nats stream info PLANT_GATEWAY   # "Source Information": Lag 0, count matches PLANT_EDGE
docker exec nats-box-gateway wget -qO- nats-gateway:8222/leafz # leaf nodes connected (edge, and the hub once it runs)
```

Until the hub stack is running, `nats-gateway` and `fluentbit-gateway` log
connection errors. This is normal.

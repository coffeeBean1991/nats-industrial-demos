# Hub stack

Runs in the IT network or the cloud. The gateway connects here as a leaf node, and the `PLANT_HUB`
stream sources `PLANT_GATEWAY` through the gateway's JetStream domain
(`$JS.gateway.API`). A durable consumer writes every reading to InfluxDB, and
Grafana shows the plant data and the NATS metrics of all three tiers.

| Service | Role |
|---------|------|
| `nats-hub` | NATS server, JetStream domain `hub`; leaf port for the gateway |
| `nats-box-hub` | Creates `PLANT_HUB` and copies of the `uns-state` and `uns-meta` KV buckets at startup, then available for `nats` CLI use |
| `nats-connector` | Durable pull consumer `influxdb-writer` on `PLANT_HUB` -> InfluxDB (measurement `uns`, tags from the subject, unit from the `uns-meta` catalog) |
| `influxdb` | Time series storage, bucket `plant` |
| `grafana` | Dashboards: Unified Namespace: tanks, NATS Servers, NATS JetStream |
| `prometheus` | Receives the NATS metrics of all tiers by remote write |
| `nats-exporter-hub` | NATS monitoring as Prometheus metrics |
| `fluentbit-hub` | Receives edge + gateway metrics, adds its own, writes to Prometheus |

Readings keep the timestamp of the PLC, so data that arrives after an outage
appears at the right time in Grafana.

## Run

```bash
cp .env.example .env
docker compose up -d --build
```

Open Grafana at http://localhost:3000. The **Unified Namespace: tanks** dashboard is the home page, and
no login is needed to view it.

## Check

```bash
docker exec nats-box-hub nats stream info PLANT_HUB                     # Source Lag 0, count matches the other tiers
docker exec nats-box-hub nats consumer info PLANT_HUB influxdb-writer   # Unprocessed messages: 0
docker compose logs -f nats-connector                                   # "wrote mycompany.myplant.myarea.line1.tank01.level=152.3 cm"
```

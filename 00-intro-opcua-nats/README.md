# 00 - Intro: OPC UA to NATS

Simulated sensors are read over OPC UA, sent through three NATS servers (edge,
gateway and hub), stored in InfluxDB and shown in Grafana. Everything runs in
one Docker Compose file, and no PLC is needed.

## Architecture

![Data path from the plant to the cloud](docs/images/architecture.png)

The demo follows this path from the PLC to the cloud. Node-RED takes the place of the
PLC and its sensors, and each tier has its own NATS server:

| Tier | Services |
|------|----------|
| Edge | `opcua-server`, `opcua-connector`, `nats-edge` |
| Gateway | `nats-gateway` |
| Hub (cloud) | `nats-hub`, `nats-connector`, `influxdb`, `prometheus`, `grafana` |

Sensor data:

1. `opcua-server` is a Node-RED container that simulates temperature, pressure
   and RPM, and exposes them over OPC UA.
2. `opcua-connector` subscribes to the three variables and publishes each value
   change to `sensors.temperature`, `sensors.pressure` and `sensors.rpm`.
3. The readings are copied from `nats-edge` to `nats-gateway` to `nats-hub`.
4. `nats-connector` reads them from the hub and writes them to InfluxDB.

NATS metrics:

1. A `nats-exporter` on each tier exposes the metrics of its NATS server.
2. Fluent Bit collects them and forwards them from edge to gateway to hub.
3. The Fluent Bit on the hub writes them to Prometheus.

### Streams

| Stream | Server | Gets its messages from |
|--------|--------|------------------------|
| `SENSORS_EDGE` | `nats-edge` | The subjects `sensors.>` |
| `SENSORS_GATEWAY` | `nats-gateway` | `SENSORS_EDGE` |
| `SENSORS_HUB` | `nats-hub` | `SENSORS_GATEWAY` |

Each NATS server has its own JetStream stream. The edge stream stores everything
published on `sensors.>`. The gateway stream copies the edge stream, and the hub
stream copies the gateway stream. In JetStream this is called *sourcing*.

The servers are connected as leaf nodes. The lower tier always opens the
connection, so the plant does not need to accept incoming connections.

If a link goes down, the tier below keeps storing messages. When the link is
back, the tier above continues from the last message it received.

## Requirements

- Docker with Docker Compose
- Port 3000 free for Grafana

## Run

```bash
cd 00-intro-opcua-nats
docker compose up -d --build
```

The first build takes a few minutes. After the containers start, wait about 30
seconds for Node-RED to load.

Open Grafana at http://localhost:3000 and select **Dashboards > OPC UA Sensor Data**.
No login is needed to view the dashboards.

Grafana has three dashboards:

- **OPC UA Sensor Data**: temperature, pressure and RPM
- **NATS Servers**: traffic, connections, CPU and memory of each server
- **NATS JetStream**: messages, storage and consumers of each stream

## Check the data

See the readings published on the edge:

```bash
docker exec -it nats-box-edge nats sub 'sensors.>'
```

Compare the streams. All three should have about the same number of messages:

```bash
docker exec nats-box-edge nats stream info SENSORS_EDGE
```

```bash
docker exec nats-box-gateway nats stream info SENSORS_GATEWAY
```

```bash
docker exec nats-box-hub nats stream info SENSORS_HUB
```

## Test an outage

1. Stop the gateway:

   ```bash
   docker stop nats-gateway
   ```

2. Wait one minute. The Grafana dashboard stops updating, but `SENSORS_EDGE`
   keeps growing.

3. Start the gateway:

   ```bash
   docker start nats-gateway
   ```

The missing readings appear in Grafana about a minute later, once the streams
have caught up.

## Stop

Stop the containers and keep the data:

```bash
docker compose down
```

Stop the containers and delete the data:

```bash
docker compose down -v
```

## Troubleshooting

| Problem | What to check |
|---------|---------------|
| No data in Grafana | Run `docker compose logs opcua-connector`. Connection errors are normal until Node-RED has started. |
| A port is already in use | Stop the other demos, or change the port in `docker-compose.yml`. |
| A container name is already in use | Another demo is still there. Run its `docker compose down` or `./scripts/down.sh`. |

## Folders

| Folder | Contents |
|--------|----------|
| `opcua-connector/` | Go service: OPC UA to NATS |
| `nats-connector/` | Go service: NATS to InfluxDB |
| `nats/` | Server and stream configuration |
| `node-red/` | Simulated OPC UA server |
| `fluent-bit/`, `prometheus/` | NATS metrics |
| `grafana/` | Data sources and dashboards |

The NATS dashboards are based on the ones in
[prometheus-nats-exporter](https://github.com/nats-io/prometheus-nats-exporter/tree/main/walkthrough).

# 01 - PLC to cloud: store and forward

A soft PLC controls the level of a tank. Its data travels from OPC UA through
three NATS servers to InfluxDB and Grafana. Every tier stores the data on disk,
so the readings from a network outage arrive once the connection is back.

![The Level Control scene in Factory I/O](docs/images/factory-io-scene.png)

## Architecture

![OT, DMZ and IT networks](docs/images/ot-dmz-it.png)

The edge sits in the plant network next to the PLC, the gateway in the DMZ, and
the hub in the IT network or the cloud. Each tier only connects to the one
above it.

![Services on each tier](docs/images/architecture.png)

Green is plant data, blue is NATS metrics.

1. **Factory I/O** simulates the tank, valves and panel. **CODESYS** runs the
   PID control and the OPC UA server.
2. `opcua-connector` subscribes to 15 tags and publishes each value change to
   `plant.levelcontrol.<tag>`.
3. `PLANT_EDGE` stores the messages. `PLANT_GATEWAY` copies them from the edge,
   and `PLANT_HUB` copies them from the gateway.
4. `nats-connector` writes them to InfluxDB with the timestamp of the PLC, so
   late data appears at the right time in Grafana.

## Requirements

- A Windows PC with CODESYS V3.5 SP22 and Factory I/O (Modbus & OPC Edition or
  Ultimate Edition)
- Docker with Docker Compose, on the same PC or on another computer on the same network
- A Bash terminal to run the scripts (on Windows, WSL or Git Bash)

## Setup

### 1. Start the plant

On the Windows PC, follow these guides in order:

1. [CODESYS project](plant/codesys/README.md)
2. [Factory I/O scene](plant/factoryio/README.md)

### 2. Set the PLC address

On the computer with Docker:

```bash
cd 01-plc-to-cloud-store-and-forward
cp edge/.env.example edge/.env
```

Edit `edge/.env` and replace `<windows-ip>` with the IP address of the Windows
PC (run `ipconfig` on it to find the address):

```
OPCUA_ENDPOINT=opc.tcp://<windows-ip>:4840
```

If Docker runs on the same PC as CODESYS, use `opc.tcp://host.docker.internal:4840`.

### 3. Start the stacks

```bash
./scripts/up.sh
```

This starts the hub, the gateway and the edge. The first build takes a few minutes.

### 4. Open Grafana

Go to http://localhost:3000. No login is needed to view the dashboards. The **Level Control**
dashboard is the home page. Press Start in Factory I/O and turn the setpoint
knob to see the values change.

## Test an outage

Open a second terminal and watch the streams:

```bash
./scripts/watch-streams.sh
```

Cut the link between the edge and the gateway:

```bash
./scripts/outage.sh edge-gateway cut
```

Grafana stops updating, and only the message count of `PLANT_EDGE` keeps
growing. Restore the link:

```bash
./scripts/outage.sh edge-gateway restore
```

The gateway and the hub catch up within about a minute, and the gap in Grafana
fills in.

Use `gateway-hub` instead of `edge-gateway` to cut the link to the hub. In that
case the gateway stores the data too.

## Stop

Stop the containers and keep the data:

```bash
./scripts/down.sh
```

Stop the containers and delete the data:

```bash
./scripts/down.sh --wipe
```

## Troubleshooting

| Problem | What to check |
|---------|---------------|
| No data in Grafana | Run `docker logs opcua-connector`. It should show lines like `-> plant.levelcontrol.level_meter`. |
| The connector can't reach the PLC | Check the address in `edge/.env`, that the PLC is running, and that Windows Firewall allows TCP port 4840. Run `./scripts/up.sh edge` after changing `.env`. |
| Connected, but tags are not found | The node names in `edge/opcua-connector/config.yaml` include the device name, `CODESYS Control Win V3 x64`. Change `node_prefix` if your device has another name. |
| A tier shows DOWN in `watch-streams.sh` | Its NATS server is stopped. Run `./scripts/up.sh`. |
| A port or container name is already in use | Stop the other demos first. |

## Run each tier on its own device

Copy each folder to its device, set the address of the tier above in `.env`, and
run `docker compose up -d --build` there. Start with the hub.

- [Edge](edge/README.md)
- [Gateway](gateway/README.md)
- [Hub](hub/README.md)

## Folders

| Folder | Contents |
|--------|----------|
| `plant/codesys/` | CODESYS project and setup guide |
| `plant/factoryio/` | Factory I/O scene and setup guide |
| `edge/`, `gateway/`, `hub/` | One Docker Compose stack per tier |
| `scripts/` | Start, stop, watch the streams and simulate an outage |

Next: [02 - A Unified Namespace on NATS](../02-unified-namespace/).

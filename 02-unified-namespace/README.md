# 02 - A Unified Namespace on NATS

A Unified Namespace (UNS) is one place where every system can find the current
data of the plant, organized by location and equipment. This demo builds one with
NATS subjects, JetStream and key-value buckets.

It uses the same plant and tiers as
[demo 01](../01-plc-to-cloud-store-and-forward/), but the connector has no tag
list. It finds the tanks through an OPC UA information model.

![Combined namespace: ISA-95 hierarchy and tank model](docs/images/unified-namespace.png)

## How it works

### The equipment: an OPC UA information model

![TankType and its variables](docs/images/tank-model.png)

`TankType` defines what every tank has: level, setpoint, fill valve, discharge
valve, outflow and running state. Each tank in the PLC is an instance of this
type, with its own units and ranges.

### The location: ISA-95

![ISA-95 hierarchy](docs/images/isa95-hierarchy.png)

The location of the edge is set in `edge/opcua-connector/config.yaml`. Together
with the names from the model, it forms the subject:

```
<enterprise>.<site>.<area>.<line>.<equipment>.<tag>
mycompany.myplant.myarea.line1.tank01.level
```

### The namespace in NATS

| What | NATS feature | Name |
|------|--------------|------|
| Live values | Subjects | `mycompany.>` |
| Current state | KV bucket | `uns-state` |
| Units, ranges and state names | KV bucket | `uns-meta` |
| History | JetStream streams | `PLANT_EDGE`, `PLANT_GATEWAY`, `PLANT_HUB` |

1. `opcua-connector` searches the OPC UA server for `TankType` objects every 15
   seconds. It writes their metadata to `uns-meta` and publishes their values.
2. `PLANT_EDGE` stores the values, and NATS copies the last value of each subject
   to `uns-state`.
3. The gateway and the hub copy the stream and both buckets from the tier below,
   so the namespace can be read from any tier.
4. `nats-connector` takes the location and equipment from the subject and the unit
   from `uns-meta`, and writes the readings to InfluxDB.

NATS does not check the content of the messages. The units and ranges come from the
information model in the PLC.

## Requirements

- A Windows PC with CODESYS V3.5 SP22 and Factory I/O (Modbus & OPC Edition or
  Ultimate Edition)
- Docker with Docker Compose, on the same PC or on another computer on the same network
- A Bash terminal to run the scripts (on Windows, WSL or Git Bash)

## Setup

### 1. Stop demo 01

Both demos use the same container names and ports. If demo 01 is running, stop it
from its folder with `./scripts/down.sh`.

### 2. Start the plant

On the Windows PC, follow these guides in order:

1. [CODESYS project and information model](plant/codesys/README.md)
2. [Factory I/O scene](plant/factoryio/README.md)

### 3. Set the PLC address

On the computer with Docker:

```bash
cd 02-unified-namespace
cp edge/.env.example edge/.env
```

Edit `edge/.env` and replace `<windows-ip>` with the IP address of the Windows PC:

```
OPCUA_ENDPOINT=opc.tcp://<windows-ip>:4840
```

If Docker runs on the same PC as CODESYS, use `opc.tcp://host.docker.internal:4840`.

### 4. Start the stacks

```bash
./scripts/up.sh
```

### 5. Open Grafana

Go to http://localhost:3000. No login is needed to view the dashboards. The **Unified
Namespace: tanks** dashboard is the home page.

![Grafana with two tanks](docs/images/grafana-two-tanks.png)

## Explore the namespace

Watch the live level of every tank:

```bash
./scripts/uns-watch.sh values "mycompany.*.*.*.*.level"
```

Watch the current state of line 1:

```bash
./scripts/uns-watch.sh state "mycompany.myplant.myarea.line1.>"
```

Read the state and metadata of one tag, here from the hub:

```bash
./scripts/uns-watch.sh get mycompany.myplant.myarea.line1.tank01.level hub
```

## Remove and add a tank

The PLC program simulates a second tank, Tank02. You can remove it from the
information model and add it again while everything is running.

1. Watch the catalog:

   ```bash
   ./scripts/uns-watch.sh catalog
   ```

2. In CODESYS, [remove Tank02 from the mapped instances](plant/codesys/README.md#remove-and-add-tank02).
   Within about 15 seconds its entries are deleted from the catalog, and its values
   stop updating in Grafana.
3. Add Tank02 again. Its entries return to the catalog and its values to Grafana.

Nothing has to be changed or restarted in the edge, gateway or hub.

## Test an outage

```bash
./scripts/outage.sh gateway-hub cut
```

The hub is offline, but the namespace can still be read from the edge and the
gateway:

```bash
./scripts/uns-watch.sh get mycompany.myplant.myarea.line1.tank01.level gateway
```

Restore the link, and the hub catches up within about a minute:

```bash
./scripts/outage.sh gateway-hub restore
```

Run `./scripts/watch-streams.sh` in a second terminal to see the streams and
buckets on every tier.

## Change the location

Edit `location` in `edge/opcua-connector/config.yaml`. If you change the enterprise,
also replace `mycompany` in `edge/nats/streams/edge.json` and
`edge/nats/streams/kv-uns-state.json`. Then start with empty data:

```bash
./scripts/down.sh --wipe
./scripts/up.sh
```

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
| The catalog is empty | Run `docker logs opcua-connector`. If it connects but finds no equipment, check that the tanks are in the mapped instances in CODESYS. |
| The connector can't reach the PLC | Check the address in `edge/.env`, that the PLC is running, and that Windows Firewall allows TCP port 4840. Run `./scripts/up.sh edge` after changing `.env`. |
| Tank01 does not change | Factory I/O must be running and connected. Tank02 is simulated in the PLC and does not need it. |
| A port or container name is already in use | Stop the other demos first. |

## Folders

| Folder | Contents |
|--------|----------|
| `plant/codesys/` | CODESYS project, information model and setup guide |
| `plant/factoryio/` | Factory I/O setup guide |
| [`edge/`](edge/README.md) | OPC UA connector, NATS server, stream and bucket definitions |
| [`gateway/`](gateway/README.md) | NATS server with copies of the stream and buckets |
| [`hub/`](hub/README.md) | NATS server, InfluxDB writer, InfluxDB, Grafana and Prometheus |
| `scripts/` | Start, stop, read the namespace and simulate an outage |

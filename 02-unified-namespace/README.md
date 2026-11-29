# 02 - A Unified Namespace on NATS

Did you know a single NATS system can be your entire Unified Namespace: the
hierarchy, the live values, the current state and the history?

```
Windows (plant)                       Edge                          Gateway            Hub (Mac)
Factory I/O + CODESYS  --OPC UA-->    connector + NATS   --leaf-->  NATS    --leaf-->  NATS, InfluxDB, Grafana
TankType information model            PLANT_EDGE, uns-state,        copies of all      copies of all three,
Tank01 (Factory I/O), Tank02 (sim)    uns-meta                      three              writer, dashboards
```

| Part of the namespace | NATS feature | Where |
|---|---|---|
| The hierarchy | Subjects: `mycompany.myplant.myarea.line1.tank01.level` | Location from `edge/opcua-connector/config.yaml`, equipment and tags from the PLC model |
| The live values | Pub/sub on those subjects, with wildcards | `nats sub "mycompany.*.*.*.*.level"` |
| The current state | KV bucket `uns-state`, filled by NATS itself from the stream | `nats kv get uns-state <subject>` |
| The meaning | KV bucket `uns-meta` (the catalog): units, ranges, state names | `nats kv get uns-meta <subject>` |
| The history | JetStream streams `PLANT_EDGE` > `PLANT_GATEWAY` > `PLANT_HUB` | Store and forward from video 01 |

## How it fits together

1. **The PLC defines the equipment.** `plant/codesys/TankModel.NodeSet2.xml`
   defines `TankType` (Level, Setpoint, FillValve, DischargeValve, Outflow,
   Running). Each tank in CODESYS is an instance of it, with its units and
   ranges set in the PLC.
2. **The connector discovers equipment by type.** There is no tag list: it
   browses the OPC UA server for `TankType` objects, writes each tag's
   metadata to `uns-meta`, and publishes values to
   `<enterprise>.<site>.<area>.<line>.<equipment>.<tag>`. It browses again
   every 15 s, so a new tank appears on its own and a removed one leaves
   the catalog.
3. **NATS keeps the current state.** The edge bucket `uns-state` sources
   `PLANT_EDGE` with a subject transform (`mycompany.>` to
   `$KV.uns-state.mycompany.>`), keeping one value per subject. No client
   writes it.
4. **Every tier has the full namespace.** The gateway and hub source the
   stream and both buckets from the tier below, the same way, over the leaf
   nodes. During an outage each tier keeps its last known state and catches
   up afterwards.
5. **The hub consumes it without knowing about tanks.** The InfluxDB writer
   takes the hierarchy from the subject and the unit from `uns-meta`, and the
   Grafana dashboard groups by equipment, so a new tank adds lines and rows by
   itself.

## Quick start

```bash
./scripts/down.sh --wipe              # in 01-..., if video 01's stacks are still around
./scripts/up.sh                       # hub, gateway, edge (creates missing .env files)
./scripts/uns-watch.sh catalog        # watch the catalog (add a tank in CODESYS and see it arrive)
./scripts/uns-watch.sh values "mycompany.*.*.*.*.level"
./scripts/uns-watch.sh get mycompany.myplant.myarea.line1.tank01.level hub
./scripts/watch-streams.sh            # streams and KV buckets on every tier
./scripts/outage.sh gateway-hub cut   # "restore" to bring it back
./scripts/down.sh                     # stop everything (--wipe also deletes the data)
```

Set `OPCUA_ENDPOINT` in `edge/.env` to your CODESYS machine first. The stacks
use the same names and ports as video 01, so run one video at a time.

## Changing the location

The location prefix lives in `edge/opcua-connector/config.yaml`. If you change
the enterprise (`mycompany`), change it in `edge/nats/streams/edge.json` and
`edge/nats/streams/kv-uns-state.json` too.

## A caveat

NATS carries the namespace, but it does not check what a value means. The
meaning comes from the information model in the PLC, and the catalog makes
it available next to the data.

| Folder | Contents |
|--------|----------|
| `plant/codesys/` | `TankModel.NodeSet2.xml`, the TankType information model |
| `plant/factoryio/` | Factory I/O scene notes |
| `edge/` | OPC UA connector, NATS edge server, stream and KV definitions |
| `gateway/` | NATS gateway server, sourced copies of the stream and KV buckets |
| `hub/` | NATS hub server, InfluxDB writer, InfluxDB, Grafana, Prometheus |
| `scripts/` | Start, stop, watchers and outage helpers |
| `docs/` | Diagrams and video notes |

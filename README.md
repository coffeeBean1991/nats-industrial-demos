# NATS industrial demos

Demos that move plant data from OPC UA to the cloud with NATS and JetStream.
The data passes through three tiers: edge, gateway and hub.

| Demo | Description | Plant |
|------|-------------|-------|
| [00 - Intro: OPC UA to NATS](00-intro-opcua-nats/) | The full pipeline in one Docker Compose file. Start here if you are new to NATS or don't have a PLC. | Simulated in Node-RED |
| [01 - PLC to cloud: store and forward](01-plc-to-cloud-store-and-forward/) | A soft PLC controls a tank. Its data is stored on every tier, so a network outage does not lose readings. | Factory I/O and CODESYS |
| [02 - A Unified Namespace on NATS](02-unified-namespace/) | The connector finds equipment through an OPC UA information model and publishes it to an ISA-95 hierarchy of NATS subjects. | Factory I/O and CODESYS |

Demos 01 and 02 go with the videos of the same number. Demo 02 builds on demo 01.

## Requirements

| Demo | What you need |
|------|---------------|
| All | [Docker](https://docs.docker.com/get-docker/) with Docker Compose, and a Bash terminal (on Windows, use WSL or Git Bash) |
| 01 and 02 | A Windows PC with [CODESYS](https://store.codesys.com/) V3.5 SP22 and [Factory I/O](https://factoryio.com/) (Modbus & OPC Edition or Ultimate Edition) |

Docker can run on the same Windows PC or on another computer on the same network.

## Getting started

```bash
git clone https://github.com/coffeeBean1991/nats-industrial-demos.git
```

Then open the folder of the demo and follow its README.

The demos use the same container names and ports, so run one at a time.

## Security

These demos have no authentication or encryption, and the passwords in the
repository are only examples. In production, use NATS accounts, credentials and
TLS, and turn on security in the OPC UA server.

## License

[MIT](LICENSE)

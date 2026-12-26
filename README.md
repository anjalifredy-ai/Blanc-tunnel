# Blanc Tunnel

Blanc Tunnel is a self-hostable reverse-tunnel project for exposing a Minecraft server running on a user's own device.

## Important infrastructure reality

The Minecraft server stays on the user's device; Blanc does not allocate game-server RAM or move the world to a cloud host. However, a public hostname reachable from the internet needs a public relay endpoint and DNS. This repository contains the relay and agent software, but **it does not magically provide a free Mumbai relay, domain, or public IP**. A relay must be deployed on an internet-reachable machine in the desired region. Until one exists, public joining is not available.

The first implementation targets Minecraft Java Edition over TCP. Bedrock requires UDP forwarding and is not implemented yet.

## Components

- `cmd/blanc-relay`: public TCP listener + authenticated agent control connection.
- `cmd/blanc-agent`: outbound connection from the home device to the relay; forwards player streams to the local Minecraft server.
- `yamux`: multiplexes multiple player connections over one agent connection.

## Build

Requires Go 1.22+.

```sh
go test ./...
go build ./cmd/blanc-relay
go build ./cmd/blanc-agent
```

## Run a relay

The relay requires a public machine, a DNS record pointing at it, and a TLS certificate:

```sh
go run ./cmd/blanc-relay \
  -control :7000 -public :25565 \
  -token "replace-with-a-long-random-secret" \
  -tls-cert fullchain.pem -tls-key privkey.pem
```

Point a hostname's A/AAAA record at the relay's public IP. Configure the hostname to use the public Minecraft port (default 25565).

## Run the agent on the device hosting Minecraft

```sh
go run ./cmd/blanc-agent \
  -relay relay.example.net:7000 \
  -server 127.0.0.1:25565 \
  -server-name relay.example.net \
  -token "replace-with-the-same-secret"
```

The agent makes an outbound TLS connection, so the Minecraft host does not need inbound port forwarding. The relay must be reachable on its control port and public Minecraft port.

## Current status

- [x] Initial Java TCP relay/agent architecture
- [x] TLS control channel and shared-token authentication
- [x] Multiple player connections multiplexed over one agent session
- [ ] Android/Termux packaging and lifecycle management
- [ ] Free hostname allocation and DNS automation
- [ ] India/Mumbai relay deployment and latency testing
- [ ] Bedrock UDP transport
- [ ] Dashboard, quotas, abuse controls, and monitoring

No India-region latency or free public hostname is claimed until the corresponding infrastructure and DNS are actually deployed.

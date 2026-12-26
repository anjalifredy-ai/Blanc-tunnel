# Blanc Tunnel

Blanc Tunnel is a reverse tunnel for Minecraft servers that continue running on the user's own device. The relay carries network traffic only; it does not host the Minecraft world or allocate game-server RAM.

## Infrastructure truth

A public hostname needs DNS and an internet-reachable relay endpoint. This repository supplies relay and agent software; it does **not** provide a free public IP, domain, or Mumbai relay machine. A relay must be deployed in the target region before public joining works. No India latency or free hostname is claimed until those services are deployed and measured.

## Current transports

- **Java Edition:** TCP, routed by hostname from the Minecraft handshake.
- **Bedrock Edition:** UDP, using framed datagrams over the authenticated agent tunnel. The relay's Bedrock UDP listener is mapped to one configured hostname (`-bedrock-hostname`) per relay endpoint. For multiple Bedrock servers, deploy separate relay UDP endpoints/ports and map each to a distinct hostname/agent.

## Components

- `cmd/blanc-relay`: TLS-authenticated agent control listener, Java TCP listener, optional Bedrock UDP listener.
- `cmd/blanc-agent`: outbound TLS connection from the device running Minecraft; forwards Java TCP and Bedrock UDP traffic to local servers.
- `yamux`: multiplexes concurrent player streams over one agent connection.

## Build and test

Requires Go 1.22+.

```sh
go mod tidy
go test -race ./...
go vet ./...
go build ./cmd/blanc-relay
go build ./cmd/blanc-agent
```

## Relay

The relay needs a public machine, DNS records pointing to its public IP, and a TLS certificate for the control hostname.

```sh
go run ./cmd/blanc-relay \
  -control :7000 -public :25565 \
  -bedrock :19132 -bedrock-hostname bedrock.example.net \
  -token "use-a-long-random-secret" \
  -tls-cert fullchain.pem -tls-key privkey.pem
```

For Java, point each hostname's A/AAAA record at the relay IP and allow TCP port 25565. For Bedrock, point the Bedrock hostname at the same relay IP and allow UDP port 19132.

## Agent on the device hosting Minecraft

```sh
go run ./cmd/blanc-agent \
  -relay relay.example.net:7000 \
  -server 127.0.0.1:25565 \
  -bedrock-server 127.0.0.1:19132 \
  -hostname java.example.net \
  -server-name relay.example.net \
  -token "use-the-same-long-random-secret"
```

The agent makes an outbound TLS connection, so the home network does not need inbound port forwarding. Java and Bedrock local servers must already be running on the device. The public relay must be deployed and reachable.

## Status

- [x] Java TCP reverse tunnel
- [x] Java handshake hostname routing
- [x] TLS control channel and shared-token authentication
- [x] Multiplexed concurrent player streams
- [x] Automatic agent reconnect
- [x] Bedrock UDP datagram forwarding over the tunnel
- [x] Linux and Android ARM64 build jobs configured in GitHub Actions
- [ ] Verify Android binary on a real Android/Termux device
- [ ] Free hostname allocation and DNS automation
- [ ] India/Mumbai relay deployment and latency measurements
- [ ] Multi-tenant credentials, quotas, abuse protection and operations dashboard
- [ ] End-to-end Java and Bedrock gameplay tests through a deployed public relay

GitHub Actions runners are temporary build machines, not persistent public relays. Until a relay and DNS are deployed, no joinable public hostname is available.
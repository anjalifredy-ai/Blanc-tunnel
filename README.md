# Blanc Tunnel

Blanc Tunnel is a reverse tunnel for Minecraft servers that continue running on the user's own device. The relay carries network traffic only; it does not host the Minecraft world or allocate game-server RAM.

## Infrastructure truth

A public hostname needs DNS and an internet-reachable relay endpoint. This repository supplies relay and agent software; it does **not** provide a free public IP or Mumbai relay machine. A relay must be deployed in the target region before public joining works. No India latency claim is made until a relay is deployed and measured.

## Free hostname generation

The `blanc-hostname` utility formats a hostname using the free wildcard DNS service sslip.io. It does not register a domain or create a relay; the embedded public IPv4 must belong to an internet-reachable Blanc relay.

```sh
go run ./cmd/blanc-hostname -name survival -ip 203.0.113.7
```

Example output: `survival.203.0.113.7.sslip.io`. Replace the example address with the real public IPv4 of the deployed relay. sslip.io is an external DNS dependency, not a Blanc-owned domain; availability and DNS behavior depend on that service.

## Current transports

- **Java Edition:** TCP, routed by hostname from the Minecraft handshake.
- **Bedrock Edition:** UDP, using framed datagrams over the authenticated agent tunnel. The relay's Bedrock UDP listener is mapped to one configured hostname (`-bedrock-hostname`) per relay UDP endpoint.

## Free branded subdomain (DuckDNS)

Blanc can update a free DuckDNS subdomain so players get a stable name such as
`blanc-survival.duckdns.org` instead of an IP-encoded wildcard name. DuckDNS
requires a free account and one-time subdomain selection by the owner. The
subdomain is provided by DuckDNS, not owned by Blanc.

1. Create a free subdomain at https://www.duckdns.org/ (for example, `blanc-survival`).
2. Keep the DuckDNS token private. Set it on the relay host as
   `BLANC_DUCKDNS_TOKEN`.
3. Update the record to the relay's public IPv4:

```sh
BLANC_DUCKDNS_TOKEN="your-duckdns-token" \
  go run ./cmd/blanc-hostname -provider duckdns -domain blanc-survival
```

Or pass `-ip PUBLIC_IPV4` if automatic public-IP detection is not suitable.
The command prints `blanc-survival.duckdns.org` only after DuckDNS confirms
the update. The record must point to the **relay**, not the Minecraft device.
For a production service, run the updater on relay startup and whenever its
public IP changes. DNS alone does not create a relay or open Minecraft ports.

## Components

- `cmd/blanc-relay`: TLS-authenticated agent control listener, Java TCP listener, optional Bedrock UDP listener.
- `cmd/blanc-agent`: outbound TLS connection from the device running Minecraft; forwards Java TCP and Bedrock UDP traffic to local servers.
- `cmd/blanc-hostname`: generates an sslip.io hostname from a server label and the relay's public IPv4.
- `yamux`: multiplexes concurrent player streams over one agent connection.

## Build and test

Requires Go 1.22+.

```sh
go mod tidy
go test -race ./...
go vet ./...
go build ./cmd/blanc-relay
go build ./cmd/blanc-agent
go build ./cmd/blanc-hostname
```

## Relay

The relay needs an internet-reachable machine, a public IPv4, and a TLS certificate for its control hostname.

```sh
go run ./cmd/blanc-relay \
  -control :7000 -public :25565 \
  -bedrock :19132 -bedrock-hostname bedrock.example.net \
  -token "use-a-long-random-secret" \
  -tls-cert fullchain.pem -tls-key privkey.pem
```

## Agent on the device hosting Minecraft

```sh
go run ./cmd/blanc-agent \
  -relay relay.example.net:7000 \
  -server 127.0.0.1:25565 \
  -bedrock-server 127.0.0.1:19132 \
  -hostname survival.203.0.113.7.sslip.io \
  -server-name relay.example.net \
  -token "use-the-same-long-random-secret"
```

The agent makes an outbound TLS connection, so the home network does not need inbound port forwarding. Java and Bedrock local servers must already be running on the device. The public relay must be deployed and reachable. Replace example domains and IPs with the deployed relay's values.


## Android / Termux agent install

A tagged GitHub Release publishes a native Android ARM64 agent binary. After the first release exists, install it inside Termux:

```sh
pkg update
pkg install curl
curl -fsSL https://raw.githubusercontent.com/anjalifredy-ai/Blanc-tunnel/main/install-termux.sh | bash
```

Then configure the agent with the relay address, assigned hostname, and shared token:

```sh
blanc-agent \
  -relay relay.example.net:7000 \
  -server 127.0.0.1:25565 \
  -hostname survival.RELAY_PUBLIC_IP.sslip.io \
  -server-name relay.example.net \
  -token "your-long-random-secret"
```

The installer downloads the latest **published release**; it does not download temporary Actions artifacts. A release is published when a version tag such as `v0.1.0` is pushed. The agent is a command-line binary for Termux, not an APK. Keep Termux running while the tunnel is needed.

## Status

- [x] Java TCP reverse tunnel
- [x] Java handshake hostname routing
- [x] TLS control channel and shared-token authentication
- [x] Multiplexed concurrent player streams
- [x] Automatic agent reconnect
- [x] Bedrock UDP datagram forwarding over the tunnel
- [x] Free sslip.io hostname formatter
- [x] Linux relay/agent and Android ARM64 agent build jobs
- [x] Verify latest Go CI build and Android ARM64 cross-compile in Actions
- [ ] Test Android agent on a real device
- [ ] Deploy a public India/Mumbai relay and measure latency
- [x] Add free sslip.io hostname formatting utility
- [ ] Automate hostname allocation and per-tunnel credentials
- [ ] End-to-end Java and Bedrock gameplay tests through a deployed relay

GitHub Actions runners are temporary build machines, not persistent public relays. Until a public relay is deployed, no joinable public hostname is available.
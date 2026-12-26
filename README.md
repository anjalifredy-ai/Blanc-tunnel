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

## Relay regions and low-latency selection

The agent supports a region catalog and automatic TCP-latency selection. India is
the preferred deployment area: Mumbai first, then Hyderabad and Chennai; Singapore
and Dubai are fallback locations. **A region appears in selection only after its
relay endpoint is configured and reachable.** The repository does not secretly
create or host these endpoints.

Configure the relay control endpoints on the Minecraft host (use the actual
public DNS names and control port of deployed Blanc relays):

```sh
export BLANC_RELAY_IN_MUM="mum-relay.example.net:7000"
export BLANC_RELAY_IN_HYD="hyd-relay.example.net:7000"
export BLANC_RELAY_IN_MAA="maa-relay.example.net:7000"
export BLANC_RELAY_SG_SIN="sin-relay.example.net:7000"
```

Then start the agent with automatic selection:

```sh
blanc-agent -region auto -hostname survival.example.net -token "your-token"
```

The agent probes configured endpoints in parallel, ranks every reachable relay
by TCP connection time, and tries them in that order. If the fastest endpoint
accepts TCP but fails TLS, authentication, or tunnel setup, the agent falls
through to the next reachable region. In `auto` mode it repeats probing and
ranking after disconnect, so newly available/healthier regions are considered
on reconnect. A region is considered active only after the tunnel's authenticated
yamux session is established; a successful TCP probe alone is not an active tunnel. To force Mumbai, use `-region in-mum`; other IDs are `in-hyd`,
`in-maa`, `sg-sin`, and `ae-dxb`. The `-relay host:port` option continues to
work as a fixed direct override. Run `blanc-agent -list-regions` to inspect the
catalog and which endpoints are configured. The command reports configuration,
not which relay is currently connected; the agent log line `connected:` plus
the preceding `trying relay region=` line identifies the active region. The probe measures TCP reachability
and connection time only, not in-game ping or TLS/authentication health; actual
player latency also depends on ISP routes and the host device's connection.

A relay deployment should be started with its matching label, for example
`blanc-relay -region in-mum ...`. This label is for operations/logging; it does
not make a machine physically reside in Mumbai. Only deploy a region when the
machine is actually located there. For Jabalpur and much of central India, Mumbai
is the initial target; compare Hyderabad/Chennai using real route measurements
before changing the default.

## Short free Minecraft hostname

Blanc's short DuckDNS name suggestion is **`blc.duckdns.org`**. The hostname
label is only three characters, making it easy to share and enter in Minecraft
Java's Multiplayer server address field.

The hostname helper now defaults to the short label `blc`:

```sh
BLANC_DUCKDNS_TOKEN="your-private-token" \
  go run ./cmd/blanc-hostname -provider duckdns
```

This only works after you sign in to DuckDNS and successfully claim the
`blc` subdomain in your own DuckDNS account. If it is unavailable, choose a
short alternative such as `blct` or `blanc1` and pass it with
`-domain blct`. Never share your DuckDNS token in chat or commit it to GitHub.

The hostname must resolve to the **public IP of the deployed Blanc relay**.
A DuckDNS name does not create a relay, open ports, or provide an India region
by itself. For a custom Java port, the relay's DNS/SRV setup must also support
that port; the normal Java default port is 25565.

## Minecraft Java LAN world mode

Blanc Agent can listen for the normal Minecraft Java LAN broadcast and use the
advertised world host/port automatically. This is for a world opened with
**Open to LAN** in Minecraft Java; it does not create a world or change the
Minecraft game's LAN setting for you.

Run the agent on the same computer/device as the Minecraft world, or on another
device on the same Wi-Fi/LAN that can receive the Minecraft LAN multicast
announcement. Start the world in Minecraft, choose **Open to LAN**, then run:

```sh
blanc-agent \
  -lan-discover \
  -region auto \
  -hostname blc.duckdns.org \
  -token "your-long-random-secret"
```

The agent listens for Minecraft Java's LAN announcement on UDP
`224.0.2.60:4445`, reads the advertised LAN host and dynamic TCP port, and
forwards incoming public Java connections to that world. The relay still
listens publicly on TCP `25565`; friends enter `blc.duckdns.org` in
Multiplayer. Keep Minecraft and the agent running, and keep the host device on
the same LAN as the world. If the world is closed and reopened, the next LAN
announcement updates the destination automatically.

If multicast is blocked by the router, Wi-Fi client isolation, firewall, or
Android network restrictions, use the manual fallback: read the port shown by
Minecraft after **Open to LAN** and run the agent with
`-server HOST_LAN_IP:PORT` instead of `-lan-discover`. For example:
`-server 192.168.1.20:51234`. The agent must be able to reach that LAN IP.
The auto-discovery mode currently uses the most recently received LAN world
announcement; use manual `-server` when several worlds are advertising.

This mode tunnels Java LAN worlds only. It does not install a Fabric mod or
Paper plugin, and does not make a relay publicly reachable by itself. A
deployed Blanc relay, valid DNS pointing to that relay, and matching agent
credentials are still required.

## Blanc LAN Fabric mod (Minecraft Java 1.21.11)

The Fabric client mod adds a **Blanc LAN** button to the single-player pause menu.
The panel stores these settings in `config/blanc-lan.properties`:

- Online Mode ON/OFF (authentication preference)
- Maximum player count
- Allow Commands ON/OFF
- Relay region: Mumbai, Hyderabad, Chennai, Singapore, or Dubai

Choose the settings and press **Start / Open LAN**. The game chat prints the
detected LAN IPv4 address and port. Use **Copy LAN IP** in the Blanc LAN panel
if selecting the chat text is difficult. The copied address is the local
Wi-Fi/LAN address, not a public internet address.

The selected region is passed to the separate agent as a command-line choice.
For example, after configuring a real Mumbai relay endpoint, start the agent
with `blanc-agent -lan-discover -region in-mum ...`. Region selection inside
the mod does not deploy a relay or make a public hostname reachable by itself.
The Online Mode option updates the integrated server's online-mode preference;
Minecraft single-player has special local/offline login behavior, so do not
treat this toggle as a complete public-server authentication/security boundary.

Install the built JAR in the Fabric `mods` folder together with Fabric API.
This mod targets Fabric Loader on Minecraft Java 1.21.11; it is not a Forge or
NeoForge mod.

## Components

- `cmd/blanc-relay`: TLS-authenticated agent control listener, Java TCP listener, optional Bedrock UDP listener.
- `cmd/blanc-agent`: outbound TLS connection from the device running Minecraft; forwards Java TCP and Bedrock UDP traffic to local servers, including automatic Java LAN-world discovery.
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
- [x] Add Minecraft Java LAN broadcast discovery and dynamic LAN-port forwarding
- [ ] Test Android agent on a real device
- [x] Add Mumbai/Hyderabad/Chennai/Singapore/Dubai region catalog and TCP-latency selection
- [ ] Deploy a public India/Mumbai relay and measure latency
- [x] Add free sslip.io hostname formatting utility
- [ ] Automate hostname allocation and per-tunnel credentials
- [ ] End-to-end Java and Bedrock gameplay tests through a deployed relay

GitHub Actions runners are temporary build machines, not persistent public relays. Until a public relay is deployed, no joinable public hostname is available.

### Check live region reachability

After configuring one or more `BLANC_RELAY_*` endpoints, run:

```sh
blanc-agent -list-regions
blanc-agent -check-regions
```

`-check-regions` probes configured endpoints and prints reachable relays
ordered by TCP connect time. The first row (`*`) is the current best TCP
candidate, not proof of a healthy Minecraft tunnel. The authenticated TLS and
yamux connection is validated when the agent actually connects.

**India primary target:** `in-mum` (Mumbai). This is the default India
preference for central India, not a live endpoint. No Mumbai relay is bundled
or publicly deployed by this repository. Set `BLANC_RELAY_IN_MUM=host:port`
only after a real Blanc relay has been deployed there. Never point this variable
at an unrelated TCP service.

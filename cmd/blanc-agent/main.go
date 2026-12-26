package main

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"time"

	"github.com/anjalifredy-ai/Blanc-tunnel/internal/landiscovery"
	"github.com/anjalifredy-ai/Blanc-tunnel/internal/regions"
	"github.com/hashicorp/yamux"
)

const udpMagic = "BLUD"
const maxDatagram = 65507

func main() {
	relay := flag.String("relay", "", "relay host:control-port (overrides region selection)")
	regionID := flag.String("region", "auto", "relay region: auto, in-mum, in-hyd, in-maa, sg-sin, ae-dxb")
	local := flag.String("server", "127.0.0.1:25565", "local Minecraft Java TCP server")
	bedrockLocal := flag.String("bedrock-server", "127.0.0.1:19132", "local Minecraft Bedrock UDP server")
	serverName := flag.String("server-name", "", "TLS certificate DNS name (defaults to relay host)")
	hostname := flag.String("hostname", "", "public hostname assigned to this tunnel")
	token := flag.String("token", "", "shared relay authentication token")
	probeTimeout := flag.Duration("probe-timeout", 1500*time.Millisecond, "TCP timeout for region latency probes")
	listRegions := flag.Bool("list-regions", false, "list supported regions and configured endpoints, then exit")
	checkRegions := flag.Bool("check-regions", false, "probe configured regions and print reachable relays by TCP latency, then exit")
	lanDiscover := flag.Bool("lan-discover", false, "auto-discover a Minecraft Java LAN world and forward its advertised TCP port")
	flag.Parse()

	if *listRegions {
		for _, item := range regions.Catalog() {
			endpoint := ""
			for _, configured := range regions.Configured(nil) {
				if configured.ID == item.ID {
					endpoint = configured.Endpoint
					break
				}
			}
			if endpoint == "" {
				log.Printf("%-8s %-24s not configured (%s)", item.ID, item.Name, item.Env)
			} else {
				log.Printf("%-8s %-24s %s", item.ID, item.Name, endpoint)
			}
		}
		return
	}

	if *checkRegions {
		ranked, err := regions.Rank("auto", regions.Configured(nil), *probeTimeout)
		if err != nil {
			log.Fatal(err)
		}
		for i, item := range ranked {
			mark := " "
			if i == 0 { mark = "*" }
			log.Printf("%s %-8s %-24s %s  TCP %s", mark, item.ID, item.Name, item.Endpoint, item.Latency.Round(time.Millisecond))
		}
		log.Printf("TCP reachability only; authenticated Minecraft tunnel health is verified when the agent connects.")
		return
	}

	if *token == "" || *hostname == "" {
		log.Fatal("-token and -hostname are required")
	}

	var lan *landiscovery.Discovery
	if *lanDiscover {
		var err error
		lan, err = landiscovery.Start()
		if err != nil { log.Fatalf("start LAN world discovery: %v", err) }
		defer lan.Close()
		log.Printf("LAN discovery active: waiting for Minecraft Java LAN announcements on UDP 224.0.2.60:4445")
	}

	for {
		targets, err := resolveRelays(*relay, *regionID, *serverName, *probeTimeout)
		if err != nil {
			log.Printf("region selection failed: %v; retrying in 5s", err)
			time.Sleep(5 * time.Second)
			continue
		}
		for _, target := range targets {
			log.Printf("trying relay region=%s relay=%s tcp_probe=%s", target.region, target.address, target.latency.Round(time.Millisecond))
			if err := connect(target.address, *local, *bedrockLocal, target.tlsName, *hostname, *token, lan); err != nil {
				log.Printf("relay %s failed: %v", target.region, err)
			}
			if len(targets) > 1 { time.Sleep(300 * time.Millisecond) }
		}
		time.Sleep(3 * time.Second)
	}
}

type relayTarget struct { region, address, tlsName string; latency time.Duration }

func resolveRelays(relayOverride, regionID, serverNameOverride string, probeTimeout time.Duration) ([]relayTarget, error) {
	if strings.TrimSpace(relayOverride) != "" {
		address := strings.TrimSpace(relayOverride)
		tlsName := strings.TrimSpace(serverNameOverride)
		if tlsName == "" {
			host, _, err := net.SplitHostPort(address)
			if err != nil || host == "" { return nil, fmt.Errorf("invalid relay address %q; use host:port or set -server-name", address) }
			tlsName = host
		}
		return []relayTarget{{region:"custom", address:address, tlsName:tlsName}}, nil
	}
	ranked, err := regions.Rank(regionID, regions.Configured(nil), probeTimeout)
	if err != nil { return nil, err }
	targets := make([]relayTarget, 0, len(ranked))
	for _, selected := range ranked {
		tlsName := strings.TrimSpace(serverNameOverride)
		if tlsName == "" {
			host, _, splitErr := net.SplitHostPort(selected.Endpoint)
			if splitErr != nil || host == "" { log.Printf("skipping invalid endpoint for %s: %q", selected.ID, selected.Endpoint); continue }
			tlsName = host
		}
		targets = append(targets, relayTarget{region:selected.ID, address:selected.Endpoint, tlsName:tlsName, latency:selected.Latency})
	}
	if len(targets)==0 { return nil, fmt.Errorf("no valid configured relay endpoints") }
	return targets,nil
}

func connect(relay, local, bedrockLocal, serverName, hostname, token string, lan *landiscovery.Discovery) error {
	raw, err := net.DialTimeout("tcp", relay, 10*time.Second)
	if err != nil {
		return fmt.Errorf("dial relay: %w", err)
	}
	conn := tls.Client(raw, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12})
	if err := conn.Handshake(); err != nil {
		_ = conn.Close()
		return fmt.Errorf("TLS: %w", err)
	}
	if _, err := fmt.Fprintf(conn, "%s\n%s\n", token, strings.TrimSpace(hostname)); err != nil {
		_ = conn.Close()
		return err
	}
	line, err := readControlLine(conn, 64)
	if err != nil {
		_ = conn.Close()
		return err
	}
	if strings.TrimSpace(line) != "OK" {
		_ = conn.Close()
		return fmt.Errorf("relay rejected authentication or hostname")
	}
	session, err := yamux.Client(conn, nil)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("start multiplexing: %w", err)
	}
	log.Printf("connected: Java %s and Bedrock %s -> %s via Blanc Relay", local, bedrockLocal, hostname)
	for {
		stream, err := session.Accept()
		if err != nil {
			return fmt.Errorf("relay session: %w", err)
		}
		go proxyStream(stream, local, bedrockLocal, lan)
	}
}

func proxyStream(stream net.Conn, javaLocal, bedrockLocal string, lan *landiscovery.Discovery) {
	defer stream.Close()
	prefix := make([]byte, len(udpMagic))
	if _, err := io.ReadFull(stream, prefix); err != nil {
		return
	}
	if string(prefix) == udpMagic {
		proxyBedrockStream(stream, bedrockLocal)
		return
	}
	if lan != nil {
		var ok bool
		javaLocal, ok = lan.Current()
		if !ok { log.Printf("no active Minecraft LAN world advertisement; open the world to LAN first"); return }
	}
	target, err := net.DialTimeout("tcp", javaLocal, 5*time.Second)
	if err != nil {
		log.Printf("local Java server unavailable: %v", err)
		return
	}
	defer target.Close()
	done := make(chan struct{}, 2)
	go func() {
		defer func() { done <- struct{}{} }()
		_, _ = io.Copy(target, io.MultiReader(bytes.NewReader(prefix), stream))
	}()
	go func() {
		defer func() { done <- struct{}{} }()
		_, _ = io.Copy(stream, target)
	}()
	<-done
}

func proxyBedrockStream(stream net.Conn, local string) {
	target, err := net.Dial("udp", local)
	if err != nil {
		log.Printf("local Bedrock UDP server unavailable: %v", err)
		return
	}
	defer target.Close()
	done := make(chan struct{}, 2)
	go func() {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, maxDatagram)
		for {
			n, err := target.Read(buf)
			if err != nil {
				return
			}
			if err = writeDatagram(stream, buf[:n]); err != nil {
				return
			}
		}
	}()
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			packet, err := readDatagram(stream)
			if err != nil {
				return
			}
			if _, err = target.Write(packet); err != nil {
				return
			}
		}
	}()
	<-done
}

func writeDatagram(w io.Writer, p []byte) error {
	if len(p) == 0 || len(p) > maxDatagram {
		return fmt.Errorf("invalid UDP datagram length %d", len(p))
	}
	var header [2]byte
	binary.BigEndian.PutUint16(header[:], uint16(len(p)))
	if err := writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, p)
}
func writeAll(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		p = p[n:]
	}
	return nil
}
func readDatagram(r io.Reader) ([]byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(header[:]))
	if n == 0 || n > maxDatagram {
		return nil, fmt.Errorf("invalid framed UDP length %d", n)
	}
	p := make([]byte, n)
	_, err := io.ReadFull(r, p)
	return p, err
}
func readControlLine(conn net.Conn, limit int) (string, error) {
	buf := make([]byte, 0, 16)
	one := []byte{0}
	for len(buf) < limit {
		if _, err := io.ReadFull(conn, one); err != nil {
			return "", err
		}
		if one[0] == '\n' {
			return string(buf), nil
		}
		if one[0] != '\r' {
			buf = append(buf, one[0])
		}
	}
	return "", fmt.Errorf("control line exceeds %d bytes", limit)
}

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
	flag.Parse()

	if *token == "" || *hostname == "" {
		log.Fatal("-token and -hostname are required")
	}
	selectedRegion := "custom"
	if *relay == "" {
		candidates := regions.Configured(nil)
		selected, err := regions.Select(*regionID, candidates, *probeTimeout)
		if err != nil {
			log.Fatal(err)
		}
		*relay = selected.Endpoint
		selectedRegion = selected.ID
		log.Printf("selected relay region=%s name=%q tcp_probe=%s endpoint=%s", selected.ID, selected.Name, selected.Latency.Round(time.Millisecond), selected.Endpoint)
	} else if *regionID != "" && *regionID != "auto" {
		selectedRegion = *regionID
	}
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

	for {
		relayAddr, selectedRegion, tlsName, err := resolveRelay(*relay, *regionID, *serverName, *probeTimeout)
		if err != nil {
			log.Printf("region selection failed: %v; retrying in 5s", err)
			time.Sleep(5 * time.Second)
			continue
		}
		log.Printf("Blanc agent starting: region=%s relay=%s tls_server_name=%s", selectedRegion, relayAddr, tlsName)
		if err := connect(relayAddr, *local, *bedrockLocal, tlsName, *hostname, *token); err != nil {
			log.Printf("tunnel disconnected: %v", err)
		}
		time.Sleep(3 * time.Second)
	}
}


func resolveRelay(relayOverride, regionID, serverNameOverride string, probeTimeout time.Duration) (string, string, string, error) {
	relayAddr := strings.TrimSpace(relayOverride)
	selectedRegion := "custom"
	if relayAddr == "" {
		selected, err := regions.Select(regionID, regions.Configured(nil), probeTimeout)
		if err != nil {
			return "", "", "", err
		}
		relayAddr = selected.Endpoint
		selectedRegion = selected.ID
		log.Printf("selected relay region=%s name=%q tcp_probe=%s", selected.ID, selected.Name, selected.Latency.Round(time.Millisecond))
	}

	tlsName := strings.TrimSpace(serverNameOverride)
	if tlsName == "" {
		host, _, err := net.SplitHostPort(relayAddr)
		if err != nil || host == "" {
			return "", "", "", fmt.Errorf("invalid relay address %q; use host:port or set -server-name", relayAddr)
		}
		tlsName = host
	}
	return relayAddr, selectedRegion, tlsName, nil
}

func connect(relay, local, bedrockLocal, serverName, hostname, token string) error {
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
		go proxyStream(stream, local, bedrockLocal)
	}
}

func proxyStream(stream net.Conn, javaLocal, bedrockLocal string) {
	defer stream.Close()
	prefix := make([]byte, len(udpMagic))
	if _, err := io.ReadFull(stream, prefix); err != nil {
		return
	}
	if string(prefix) == udpMagic {
		proxyBedrockStream(stream, bedrockLocal)
		return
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

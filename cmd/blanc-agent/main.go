package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"time"

	"github.com/hashicorp/yamux"
)

func main() {
	relay := flag.String("relay", "", "relay host:control-port")
	local := flag.String("server", "127.0.0.1:25565", "local Minecraft Java server")
	serverName := flag.String("server-name", "", "TLS certificate DNS name (defaults to relay host)")
	hostname := flag.String("hostname", "", "public Minecraft hostname assigned to this tunnel")
	token := flag.String("token", "", "shared relay authentication token")
	flag.Parse()
	if *relay == "" || *token == "" || *hostname == "" {
		log.Fatal("-relay, -hostname and -token are required")
	}
	name := *serverName
	if name == "" { name, _, _ = net.SplitHostPort(*relay) }
	if name == "" { log.Fatal("could not determine TLS server name; set -server-name") }

	for {
		if err := connect(*relay, *local, name, *hostname, *token); err != nil {
			log.Printf("tunnel disconnected: %v", err)
		}
		time.Sleep(3 * time.Second)
	}
}

func connect(relay, local, serverName, hostname, token string) error {
	raw, err := net.DialTimeout("tcp", relay, 10*time.Second)
	if err != nil { return fmt.Errorf("dial relay: %w", err) }
	conn := tls.Client(raw, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12})
	if err := conn.Handshake(); err != nil { _ = conn.Close(); return fmt.Errorf("TLS: %w", err) }
	if _, err := fmt.Fprintf(conn, "%s\n%s\n", token, strings.TrimSpace(hostname)); err != nil {
		_ = conn.Close()
		return err
	}
	line, err := readControlLine(conn, 64)
	if err != nil { _ = conn.Close(); return err }
	if strings.TrimSpace(line) != "OK" { _ = conn.Close(); return fmt.Errorf("relay rejected authentication or hostname") }

	session, err := yamux.Client(conn, nil)
	if err != nil { _ = conn.Close(); return fmt.Errorf("start multiplexing: %w", err) }
	log.Printf("connected: %s -> %s via Blanc Relay", hostname, local)
	for {
		stream, err := session.Accept()
		if err != nil { return fmt.Errorf("relay session: %w", err) }
		go proxyStream(stream, local)
	}
}

func proxyStream(stream net.Conn, local string) {
	defer stream.Close()
	target, err := net.DialTimeout("tcp", local, 5*time.Second)
	if err != nil { log.Printf("local Minecraft server unavailable: %v", err); return }
	defer target.Close()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(target, stream); done <- struct{}{} }()
	go func() { _, _ = io.Copy(stream, target); done <- struct{}{} }()
	<-done
}

func readControlLine(conn net.Conn, limit int) (string, error) {
	buf := make([]byte, 0, 16)
	one := []byte{0}
	for len(buf) < limit {
		if _, err := io.ReadFull(conn, one); err != nil { return "", err }
		if one[0] == '\n' { return string(buf), nil }
		if one[0] != '\r' { buf = append(buf, one[0]) }
	}
	return "", fmt.Errorf("control line exceeds %d bytes", limit)
}

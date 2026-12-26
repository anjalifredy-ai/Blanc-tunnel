package main

import (
	"crypto/subtle"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

type registry struct {
	mu sync.RWMutex
	sessions map[string]*yamux.Session
}

func newRegistry() *registry { return &registry{sessions: make(map[string]*yamux.Session)} }

func (r *registry) set(host string, s *yamux.Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[normalizeHost(host)] = s
}

func (r *registry) remove(host string, s *yamux.Session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := normalizeHost(host)
	if r.sessions[key] == s { delete(r.sessions, key) }
}

func (r *registry) get(host string) *yamux.Session {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s := r.sessions[normalizeHost(host)]
	if s == nil || s.IsClosed() { return nil }
	return s
}

func normalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if i := strings.IndexByte(host, 0); i >= 0 { host = host[:i] }
	return strings.TrimSuffix(host, ".")
}

func main() {
	controlAddr := flag.String("control", ":7000", "agent control listen address")
	publicAddr := flag.String("public", ":25565", "public Minecraft Java TCP listen address")
	token := flag.String("token", "", "shared agent authentication token")
	certFile := flag.String("tls-cert", "", "TLS certificate PEM")
	keyFile := flag.String("tls-key", "", "TLS private key PEM")
	flag.Parse()
	if *token == "" || *certFile == "" || *keyFile == "" {
		log.Fatal("-token, -tls-cert and -tls-key are required")
	}

	cert, err := tls.LoadX509KeyPair(*certFile, *keyFile)
	if err != nil { log.Fatalf("load TLS certificate: %v", err) }
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	control, err := net.Listen("tcp", *controlAddr)
	if err != nil { log.Fatalf("listen control: %v", err) }
	defer control.Close()
	public, err := net.Listen("tcp", *publicAddr)
	if err != nil { log.Fatalf("listen public: %v", err) }
	defer public.Close()

	routes := newRegistry()
	go acceptPlayers(public, routes)
	log.Printf("Blanc Relay listening: control=%s public=%s", *controlAddr, *publicAddr)

	for {
		raw, err := control.Accept()
		if err != nil { log.Printf("control accept: %v", err); continue }
		go handleAgent(raw, tlsConfig, *token, routes)
	}
}

func handleAgent(raw net.Conn, config *tls.Config, token string, routes *registry) {
	conn := tls.Server(raw, config)
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := conn.Handshake(); err != nil { log.Printf("TLS handshake: %v", err); return }

	tokenLine, err := readControlLine(conn, 512)
	if err != nil || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(tokenLine)), []byte(token)) != 1 {
		_, _ = io.WriteString(conn, "DENIED\n")
		return
	}
	hostLine, err := readControlLine(conn, 256)
	if err != nil { _, _ = io.WriteString(conn, "DENIED\n"); return }
	host := normalizeHost(hostLine)
	if host == "" || len(host) > 253 {
		_, _ = io.WriteString(conn, "DENIED\n")
		return
	}
	_, _ = io.WriteString(conn, "OK\n")
	_ = conn.SetDeadline(time.Time{})

	session, err := yamux.Server(conn, nil)
	if err != nil { log.Printf("yamux session for %s: %v", host, err); return }
	routes.set(host, session)
	log.Printf("agent registered hostname=%s remote=%s", host, raw.RemoteAddr())
	<-session.CloseChan()
	routes.remove(host, session)
	log.Printf("agent disconnected hostname=%s", host)
}

func acceptPlayers(listener net.Listener, routes *registry) {
	for {
		conn, err := listener.Accept()
		if err != nil { log.Printf("public accept: %v", err); continue }
		go routePlayer(conn, routes)
	}
}

func routePlayer(player net.Conn, routes *registry) {
	defer player.Close()
	_ = player.SetDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReader(player)
	handshake, host, err := readHandshake(reader)
	if err != nil { return }
	session := routes.get(host)
	if session == nil {
		log.Printf("no active tunnel for hostname=%s", host)
		return
	}
	_ = player.SetDeadline(time.Time{})
	stream, err := session.Open()
	if err != nil { log.Printf("open stream for %s: %v", host, err); return }
	defer stream.Close()
	if _, err := stream.Write(handshake); err != nil { return }
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(stream, reader); _ = stream.Close(); done <- struct{}{} }()
	go func() { _, _ = io.Copy(player, stream); done <- struct{}{} }()
	<-done
}

// readHandshake reads one Minecraft Java handshake packet and returns the exact
// packet bytes so the local server receives the original protocol unchanged.
func readHandshake(r *bufio.Reader) ([]byte, string, error) {
	packetLength, prefix, err := readVarInt(r)
	if err != nil { return nil, "", err }
	if packetLength < 1 || packetLength > 8192 { return nil, "", fmt.Errorf("invalid handshake packet length %d", packetLength) }
	payload := make([]byte, packetLength)
	if _, err := io.ReadFull(r, payload); err != nil { return nil, "", err }
	offset := 0
	packetID, n, err := decodeVarInt(payload)
	if err != nil || packetID != 0 { return nil, "", fmt.Errorf("not a Minecraft handshake") }
	offset += n
	_, n, err = decodeVarInt(payload[offset:])
	if err != nil { return nil, "", err }
	offset += n
	hostLength, n, err := decodeVarInt(payload[offset:])
	if err != nil { return nil, "", err }
	offset += n
	if hostLength < 1 || hostLength > 255 || offset+hostLength > len(payload) { return nil, "", fmt.Errorf("invalid handshake hostname") }
	host := string(payload[offset:offset+hostLength])
	return append(prefix, payload...), normalizeHost(host), nil
}

func readVarInt(r *bufio.Reader) (int, []byte, error) {
	var value int
	var raw []byte
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil { return 0, nil, err }
		raw = append(raw, b)
		value |= int(b&0x7f) << (7 * i)
		if b&0x80 == 0 { return value, raw, nil }
	}
	return 0, nil, fmt.Errorf("VarInt too long")
}

func decodeVarInt(data []byte) (int, int, error) {
	var value int
	for i := 0; i < 5 && i < len(data); i++ {
		b := data[i]
		value |= int(b&0x7f) << (7 * i)
		if b&0x80 == 0 { return value, i + 1, nil }
	}
	return 0, 0, fmt.Errorf("invalid VarInt")
}


func readControlLine(conn net.Conn, limit int) (string, error) {
	buf := make([]byte, 0, 64)
	one := []byte{0}
	for len(buf) < limit {
		if _, err := io.ReadFull(conn, one); err != nil { return "", err }
		if one[0] == '\n' { return string(buf), nil }
		if one[0] != '\r' { buf = append(buf, one[0]) }
	}
	return "", fmt.Errorf("control line exceeds %d bytes", limit)
}

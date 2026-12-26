package main

import (
	"crypto/subtle"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"bufio"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

func main() {
	controlAddr := flag.String("control", ":7000", "agent control listen address")
	publicAddr := flag.String("public", ":25565", "public Minecraft TCP listen address")
	token := flag.String("token", "", "shared agent authentication token")
	certFile := flag.String("tls-cert", "", "TLS certificate PEM")
	keyFile := flag.String("tls-key", "", "TLS private key PEM")
	flag.Parse()
	if *token == "" || *certFile == "" || *keyFile == "" {
		log.Fatal(" -token, -tls-cert and -tls-key are required")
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

	var active atomic.Pointer[yamux.Session]
	go func() {
		for {
			conn, err := public.Accept()
			if err != nil { log.Printf("public accept: %v", err); continue }
			session := active.Load()
			if session == nil || session.IsClosed() {
				_ = conn.Close()
				continue
			}
			go proxyPlayer(conn, session)
		}
	}()

	log.Printf("Blanc Relay listening: control=%s public=%s", *controlAddr, *publicAddr)
	for {
		raw, err := control.Accept()
		if err != nil { log.Printf("control accept: %v", err); continue }
		go func(raw net.Conn) {
			conn := tls.Server(raw, tlsConfig)
			_ = conn.SetDeadline(time.Now().Add(15*time.Second))
			if err := conn.Handshake(); err != nil { log.Printf("TLS handshake: %v", err); _ = conn.Close(); return }
			reader := bufio.NewReader(conn)
			line, err := reader.ReadString('\n')
			if err != nil || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(line)), []byte(*token)) != 1 {
				_, _ = io.WriteString(conn, "DENIED\n")
				_ = conn.Close()
				return
			}
			_, _ = io.WriteString(conn, "OK\n")
			_ = conn.SetDeadline(time.Time{})
			session, err := yamux.Server(conn, nil)
			if err != nil { log.Printf("yamux session: %v", err); _ = conn.Close(); return }
			active.Store(session)
			log.Printf("agent connected from %s", raw.RemoteAddr())
			<-session.CloseChan()
			active.CompareAndSwap(session, nil)
			log.Printf("agent disconnected: %s", raw.RemoteAddr())
		}(raw)
	}
}

func proxyPlayer(player net.Conn, session *yamux.Session) {
	defer player.Close()
	stream, err := session.Open()
	if err != nil { log.Printf("open agent stream: %v", err); return }
	defer stream.Close()
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(stream, player); _ = stream.Close(); done <- struct{}{} }()
	go func() { _, _ = io.Copy(player, stream); done <- struct{}{} }()
	<-done
}

var _ = fmt.Sprintf

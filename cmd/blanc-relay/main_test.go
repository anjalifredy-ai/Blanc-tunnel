package main

import (
	"bufio"
	"bytes"
	"testing"
)

func appendVarInt(dst []byte, value int) []byte {
	for {
		if value&^0x7f == 0 { return append(dst, byte(value)) }
		dst = append(dst, byte(value&0x7f)|0x80)
		value >>= 7
	}
}

func TestReadHandshakePreservesPacketAndExtractsHostname(t *testing.T) {
	host := "Play.Example.NET"
	payload := []byte{0} // handshake packet ID
	payload = appendVarInt(payload, 767)
	payload = appendVarInt(payload, len(host))
	payload = append(payload, host...)
	payload = append(payload, 0x63, 0xdd) // server port
	payload = appendVarInt(payload, 2) // login state
	packet := appendVarInt(nil, len(payload))
	packet = append(packet, payload...)

	gotPacket, gotHost, err := readHandshake(bufio.NewReader(bytes.NewReader(packet)))
	if err != nil { t.Fatalf("readHandshake: %v", err) }
	if gotHost != "play.example.net" { t.Fatalf("hostname = %q", gotHost) }
	if !bytes.Equal(gotPacket, packet) { t.Fatal("handshake bytes were not preserved exactly") }
}

func TestReadHandshakeRejectsNonHandshake(t *testing.T) {
	payload := []byte{1, 0}
	packet := appendVarInt(nil, len(payload))
	packet = append(packet, payload...)
	if _, _, err := readHandshake(bufio.NewReader(bytes.NewReader(packet))); err == nil {
		t.Fatal("expected invalid handshake error")
	}
}

func TestNormalizeHost(t *testing.T) {
	if got := normalizeHost("  PLAY.EXAMPLE.NET.  "); got != "play.example.net" {
		t.Fatalf("normalizeHost = %q", got)
	}
	if got := normalizeHost("play.example.net\x00FML"); got != "play.example.net" {
		t.Fatalf("normalizeHost with Forge suffix = %q", got)
	}
}

func TestValidHostname(t *testing.T) {
	for _,host:=range []string{"play.blanc.example","a1.example-2.net"} {
		if !validHostname(host) { t.Errorf("valid hostname rejected: %q",host) }
	}
	for _,host:=range []string{"","-bad.example","bad-.example","bad..example","bad_name.example","bad:25565","a"} {
		if validHostname(host) { t.Errorf("invalid hostname accepted: %q",host) }
	}
}

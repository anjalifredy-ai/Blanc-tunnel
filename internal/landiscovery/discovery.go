package landiscovery

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	announcementGroup = "224.0.2.60:4445"
	staleAfter = 15 * time.Second
)

var advertisedPort = regexp.MustCompile(`\[AD\]([0-9]{1,5})\[/AD\]`)

// Discovery listens for the standard Minecraft Java LAN advertisement packets.
type Discovery struct {
	mu       sync.RWMutex
	address  string
	lastSeen time.Time
	conn     *net.UDPConn
}

func Start() (*Discovery, error) {
	group, err := net.ResolveUDPAddr("udp4", announcementGroup)
	if err != nil {
		return nil, fmt.Errorf("resolve Minecraft LAN multicast group: %w", err)
	}
	conn, err := net.ListenMulticastUDP("udp4", nil, group)
	if err != nil {
		return nil, fmt.Errorf("listen for Minecraft LAN announcements on %s: %w", announcementGroup, err)
	}
	d := &Discovery{conn: conn}
	go d.readLoop()
	return d, nil
}

func (d *Discovery) Close() error { return d.conn.Close() }

// Current returns the most recently advertised LAN world while its announcement is fresh.
func (d *Discovery) Current() (string, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.address == "" || time.Since(d.lastSeen) > staleAfter {
		return "", false
	}
	return d.address, true
}

func (d *Discovery) readLoop() {
	buf := make([]byte, 2048)
	for {
		n, source, err := d.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		address, ok := ParseAnnouncement(string(buf[:n]), source.IP)
		if !ok {
			continue
		}
		d.mu.Lock()
		d.address = address
		d.lastSeen = time.Now()
		d.mu.Unlock()
	}
}

// ParseAnnouncement extracts the host IP and TCP port from a Java LAN advertisement.
func ParseAnnouncement(message string, sourceIP net.IP) (string, bool) {
	if sourceIP == nil || sourceIP.To4() == nil {
		return "", false
	}
	match := advertisedPort.FindStringSubmatch(message)
	if len(match) != 2 {
		return "", false
	}
	port, err := strconv.Atoi(match[1])
	if err != nil || port < 1 || port > 65535 {
		return "", false
	}
	return net.JoinHostPort(sourceIP.String(), strconv.Itoa(port)), true
}

// IsAnnouncement is a small helper for validating expected LAN advertisement framing.
func IsAnnouncement(message string) bool {
	return strings.Contains(message, "[MOTD]") && strings.Contains(message, "[/MOTD]") &&
		strings.Contains(message, "[AD]") && strings.Contains(message, "[/AD]")
}

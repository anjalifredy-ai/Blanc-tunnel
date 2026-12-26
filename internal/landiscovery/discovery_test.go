package landiscovery

import (
	"net"
	"testing"
)

func TestParseAnnouncement(t *testing.T) {
	got, ok := ParseAnnouncement("[MOTD]My World[/MOTD][AD]51234[/AD]", net.ParseIP("192.168.1.20"))
	if !ok || got != "192.168.1.20:51234" {
		t.Fatalf("ParseAnnouncement() = %q, %v", got, ok)
	}
}

func TestParseAnnouncementRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		message string
		ip      net.IP
	}{
		{"hello", net.ParseIP("192.168.1.20")},
		{"[MOTD]x[/MOTD][AD]0[/AD]", net.ParseIP("192.168.1.20")},
		{"[MOTD]x[/MOTD][AD]65536[/AD]", net.ParseIP("192.168.1.20")},
		{"[MOTD]x[/MOTD][AD]1234[/AD]", nil},
		{"[MOTD]x[/MOTD][AD]1234[/AD]", net.ParseIP("2001:db8::1")},
	}
	for _, tc := range cases {
		if got, ok := ParseAnnouncement(tc.message, tc.ip); ok {
			t.Errorf("ParseAnnouncement(%q, %v) unexpectedly returned %q", tc.message, tc.ip, got)
		}
	}
}

func TestIsAnnouncement(t *testing.T) {
	if !IsAnnouncement("[MOTD]world[/MOTD][AD]25565[/AD]") {
		t.Fatal("expected valid announcement framing")
	}
	if IsAnnouncement("not a LAN announcement") {
		t.Fatal("unexpected announcement framing")
	}
}

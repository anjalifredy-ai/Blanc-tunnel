package main

import "testing"

func TestHostnameBuildsFreeWildcardDNSName(t *testing.T) {
	got, err := hostname("My-World", "203.0.113.7", "sslip.io")
	if err != nil { t.Fatal(err) }
	if got != "my-world.203.0.113.7.sslip.io" { t.Fatalf("hostname = %q", got) }
}

func TestHostnameRejectsInvalidInputs(t *testing.T) {
	cases := [][3]string{
		{"bad_name", "203.0.113.7", "sslip.io"},
		{"server", "not-an-ip", "sslip.io"},
		{"server", "203.0.113.7", "bad zone"},
		{"-bad", "203.0.113.7", "sslip.io"},
	}
	for _, tc := range cases {
		if _, err := hostname(tc[0], tc[1], tc[2]); err == nil { t.Errorf("expected invalid input rejected: %v", tc) }
	}
}

func TestDuckDNSHostname(t *testing.T) {
	if got := duckDNSHostname("Blanc-Survival"); got != "blanc-survival.duckdns.org" { t.Fatalf("hostname = %q", got) }
	if got := duckDNSHostname("blanc-survival.duckdns.org"); got != "blanc-survival.duckdns.org" { t.Fatalf("hostname = %q", got) }
}

func TestDuckDNSValidation(t *testing.T) {
	if err := updateDuckDNS("bad_name", "token", ""); err == nil { t.Fatal("invalid subdomain should fail") }
	if err := updateDuckDNS("survival", "", ""); err == nil { t.Fatal("missing token should fail") }
	if err := updateDuckDNS("survival", "token", "not-an-ip"); err == nil { t.Fatal("invalid IPv4 should fail") }
	if !validDuckDNSLabel("blanc-1") || validDuckDNSLabel("-bad") || validDuckDNSLabel("bad_name") { t.Fatal("DuckDNS label validation failed") }
}

package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	name := flag.String("name", "", "short server name, e.g. survival")
	ip := flag.String("ip", "", "public IPv4 address of the Blanc relay")
	zone := flag.String("zone", "sslip.io", "wildcard DNS zone (default: sslip.io)")
	provider := flag.String("provider", "sslip", "DNS provider: sslip or duckdns")
	domain := flag.String("domain", "", "DuckDNS subdomain, e.g. blanc-survival.duckdns.org")
	token := flag.String("token", "", "DuckDNS token (prefer BLANC_DUCKDNS_TOKEN environment variable)")
	flag.Parse()

	if *provider == "duckdns" {
		secret := *token
		if secret == "" {
			secret = os.Getenv("BLANC_DUCKDNS_TOKEN")
		}
		if err := updateDuckDNS(*domain, secret, *ip); err != nil {
			fmt.Fprintln(os.Stderr, "blanc-hostname:", err)
			os.Exit(2)
		}
		fmt.Println(duckDNSHostname(*domain))
		return
	}
	if *provider != "sslip" {
		fmt.Fprintln(os.Stderr, "blanc-hostname: provider must be sslip or duckdns")
		os.Exit(2)
	}
	host, err := hostname(*name, *ip, *zone)
	if err != nil {
		fmt.Fprintln(os.Stderr, "blanc-hostname:", err)
		os.Exit(2)
	}
	fmt.Println(host)
}

func hostname(name, ip, zone string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	zone = strings.ToLower(strings.Trim(strings.TrimSpace(zone), "."))
	if len(name) < 1 || len(name) > 40 {
		return "", fmt.Errorf("name must be 1-40 characters")
	}
	for i, c := range name {
		if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && !(c == '-' && i > 0 && i < len(name)-1) {
			return "", fmt.Errorf("name must contain only letters, numbers and interior hyphens")
		}
	}
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil || parsed.To4() == nil {
		return "", fmt.Errorf("a public IPv4 address is required")
	}
	if !validDNSZone(zone) {
		return "", fmt.Errorf("invalid DNS zone")
	}
	return name + "." + parsed.To4().String() + "." + zone, nil
}

func validDNSZone(zone string) bool {
	if len(zone) < 3 || len(zone) > 200 || !strings.Contains(zone, ".") {
		return false
	}
	for _, label := range strings.Split(zone, ".") {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

func duckDNSHostname(domain string) string {
	domain = strings.TrimSpace(strings.ToLower(domain))
	if !strings.HasSuffix(domain, ".duckdns.org") {
		domain += ".duckdns.org"
	}
	return domain
}

func updateDuckDNS(domain, token, ip string) error {
	domain = strings.TrimSpace(strings.ToLower(domain))
	domain = strings.TrimSuffix(domain, ".duckdns.org")
	if !validDuckDNSLabel(domain) {
		return fmt.Errorf("domain must be a DuckDNS subdomain label, e.g. blanc-survival")
	}
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("DuckDNS token required via -token or BLANC_DUCKDNS_TOKEN")
	}
	if strings.TrimSpace(ip) != "" {
		parsed := net.ParseIP(strings.TrimSpace(ip))
		if parsed == nil || parsed.To4() == nil {
			return fmt.Errorf("ip must be a valid IPv4 address")
		}
		ip = parsed.To4().String()
	}

	endpoint, _ := url.Parse("https://www.duckdns.org/update")
	query := endpoint.Query()
	query.Set("domains", domain)
	query.Set("token", token)
	if ip != "" {
		query.Set("ip", ip)
	}
	endpoint.RawQuery = query.Encode()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("DuckDNS request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("DuckDNS returned HTTP %s", resp.Status)
	}
	var result strings.Builder
	if _, err := fmt.Fscan(resp.Body, &result); err != nil {
		return fmt.Errorf("read DuckDNS response: %w", err)
	}
	if strings.TrimSpace(result.String()) != "OK" {
		return fmt.Errorf("DuckDNS update rejected (response %q); check subdomain and token", strings.TrimSpace(result.String()))
	}
	return nil
}

func validDuckDNSLabel(label string) bool {
	if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' {
			return false
		}
	}
	return true
}

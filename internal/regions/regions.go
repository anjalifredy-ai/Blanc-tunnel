package regions

import (
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"time"
)

type Region struct {
	ID          string
	Name        string
	Env         string
	Endpoint    string
	Priority    int
	Latency     time.Duration
}

var catalog = []Region{
	{ID: "in-mum", Name: "India (Mumbai)", Env: "BLANC_RELAY_IN_MUM", Priority: 1},
	{ID: "in-hyd", Name: "India (Hyderabad)", Env: "BLANC_RELAY_IN_HYD", Priority: 2},
	{ID: "in-maa", Name: "India (Chennai)", Env: "BLANC_RELAY_IN_MAA", Priority: 3},
	{ID: "sg-sin", Name: "Asia Pacific (Singapore)", Env: "BLANC_RELAY_SG_SIN", Priority: 4},
	{ID: "ae-dxb", Name: "Middle East (Dubai)", Env: "BLANC_RELAY_AE_DXB", Priority: 5},
}

func Catalog() []Region {
	out := make([]Region, len(catalog))
	copy(out, catalog)
	return out
}

func Configured(getenv func(string) string) []Region {
	if getenv == nil {
		getenv = os.Getenv
	}
	var out []Region
	for _, item := range catalog {
		endpoint := strings.TrimSpace(getenv(item.Env))
		if endpoint == "" {
			continue
		}
		item.Endpoint = endpoint
		out = append(out, item)
	}
	return out
}

// Select probes configured relay endpoints concurrently and returns the
// endpoint with the lowest TCP connection time. It does not imply that the
// relay is authenticated or that a Minecraft route is registered.
func Select(regionID string, candidates []Region, timeout time.Duration) (Region, error) {
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	if regionID != "" && regionID != "auto" {
		for _, item := range candidates {
			if item.ID == regionID {
				latency, err := probe(item.Endpoint, timeout)
				if err != nil {
					return Region{}, fmt.Errorf("region %s (%s) is unreachable: %w", item.ID, item.Endpoint, err)
				}
				item.Latency = latency
				return item, nil
			}
		}
		return Region{}, fmt.Errorf("region %q is not configured; set %s", regionID, envFor(regionID))
	}
	if len(candidates) == 0 {
		return Region{}, fmt.Errorf("no relay regions configured; set BLANC_RELAY_IN_MUM (preferred) or another BLANC_RELAY_* endpoint")
	}

	type result struct {
		region Region
		err    error
	}
	results := make(chan result, len(candidates))
	for _, candidate := range candidates {
		go func(item Region) {
			latency, err := probe(item.Endpoint, timeout)
			item.Latency = latency
			results <- result{region: item, err: err}
		}(candidate)
	}
	var reachable []Region
	for range candidates {
		r := <-results
		if r.err == nil {
			reachable = append(reachable, r.region)
		}
	}
	if len(reachable) == 0 {
		return Region{}, fmt.Errorf("no configured Blanc relay region is reachable")
	}
	sort.SliceStable(reachable, func(i, j int) bool {
		if reachable[i].Latency == reachable[j].Latency {
			return reachable[i].Priority < reachable[j].Priority
		}
		return reachable[i].Latency < reachable[j].Latency
	})
	return reachable[0], nil
}

func probe(endpoint string, timeout time.Duration) (time.Duration, error) {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", endpoint, timeout)
	if err != nil {
		return 0, err
	}
	_ = conn.Close()
	return time.Since(start), nil
}

func envFor(id string) string {
	for _, item := range catalog {
		if item.ID == id {
			return item.Env
		}
	}
	return "BLANC_RELAY_*"
}

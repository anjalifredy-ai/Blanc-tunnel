package regions

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestConfiguredUsesOnlyAvailableEndpoints(t *testing.T) {
	values := map[string]string{
		"BLANC_RELAY_IN_MUM": "mumbai.example.net:7000",
		"BLANC_RELAY_SG_SIN": "singapore.example.net:7000",
	}
	got := Configured(func(key string) string { return values[key] })
	if len(got) != 2 {
		t.Fatalf("got %d configured regions, want 2", len(got))
	}
	if got[0].ID != "in-mum" || got[1].ID != "sg-sin" {
		t.Fatalf("unexpected configured order: %+v", got)
	}
}

func TestSelectRequiresConfiguredEndpoint(t *testing.T) {
	_, err := Select("in-mum", nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "BLANC_RELAY_IN_MUM") {
		t.Fatalf("expected Mumbai configuration error, got %v", err)
	}
}

func TestSelectRejectsUnknownRegion(t *testing.T) {
	_, err := Select("eu-lon", nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "eu-lon") {
		t.Fatalf("expected unknown-region error, got %v", err)
	}
}

func TestSelectAutoChoosesReachableEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	candidates := []Region{
		{ID: "in-mum", Name: "Mumbai", Endpoint: "127.0.0.1:1", Priority: 1},
		{ID: "in-hyd", Name: "Hyderabad", Endpoint: listener.Addr().String(), Priority: 2},
	}
	got, err := Select("auto", candidates, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("Select returned error: %v", err)
	}
	if got.ID != "in-hyd" {
		t.Fatalf("selected %q, want reachable region in-hyd", got.ID)
	}
	if got.Latency <= 0 {
		t.Fatalf("expected measured TCP latency, got %s", got.Latency)
	}
}

func TestSelectForcedRegionUsesRequestedEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	candidates := []Region{
		{ID: "in-mum", Endpoint: "127.0.0.1:1"},
		{ID: "in-hyd", Endpoint: listener.Addr().String()},
	}
	got, err := Select("in-hyd", candidates, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("Select returned error: %v", err)
	}
	if got.ID != "in-hyd" {
		t.Fatalf("selected %q, want in-hyd", got.ID)
	}
}

func TestRankReturnsAllReachableInLatencyOrder(t *testing.T) {
 fast,err:=net.Listen("tcp","127.0.0.1:0"); if err!=nil { t.Fatal(err) }; defer fast.Close()
 slow,err:=net.Listen("tcp","127.0.0.1:0"); if err!=nil { t.Fatal(err) }; defer slow.Close()
 // Both loopback endpoints are reachable. Their measured times may tie,
 // so priority provides a deterministic tie-breaker.
 got,err:=Rank("auto",[]Region{
  {ID:"in-hyd",Endpoint:slow.Addr().String(),Priority:2},
  {ID:"in-mum",Endpoint:fast.Addr().String(),Priority:1},
 },time.Second)
 if err!=nil { t.Fatal(err) }
 if len(got)!=2 { t.Fatalf("got %d ranked endpoints, want 2",len(got)) }
 if got[0].Latency>got[1].Latency { t.Fatalf("regions are not latency sorted: %+v",got) }
}

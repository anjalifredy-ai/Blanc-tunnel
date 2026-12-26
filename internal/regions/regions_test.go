package regions

import (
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

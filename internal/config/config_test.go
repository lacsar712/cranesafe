package config_test

import (
	"testing"

	"github.com/lacsar712/cranesafe/internal/config"
)

func TestDefaultValidates(t *testing.T) {
	cfg := config.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestProfileApply(t *testing.T) {
	p := config.Profile{Name: "dam-test", Overrides: map[string]string{"gateId": "RG-99"}}
	cfg, err := p.Apply(config.Default())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CounterID != "RG-99" {
		t.Fatalf("gate id = %s", cfg.CounterID)
	}
}

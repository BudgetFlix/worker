package config

import "testing"

func TestLoadReadsLogEnabled(t *testing.T) {
	t.Setenv("LOG_ENABLED", "true")
	if !Load().LogEnabled {
		t.Fatal("expected LOG_ENABLED=true to enable logging")
	}

	t.Setenv("LOG_ENABLED", "false")
	if Load().LogEnabled {
		t.Fatal("expected LOG_ENABLED=false to disable logging")
	}

	t.Setenv("LOG_ENABLED", "")
	if Load().LogEnabled {
		t.Fatal("expected LOG_ENABLED to default to false")
	}
}

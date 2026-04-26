package apiserver

import (
	"testing"
)

func TestNewConfig_Defaults(t *testing.T) {
	cfg := NewConfig()
	if cfg.BindAddr != ":8082" {
		t.Errorf("BindAddr = %q, want %q", cfg.BindAddr, ":8082")
	}
	if cfg.DbAddr != ":8080" {
		t.Errorf("DbAddr = %q, want %q", cfg.DbAddr, ":8080")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
	if cfg.Store == nil {
		t.Fatal("Store config must not be nil")
	}
	const wantURL = "postgres://postgres:password@localhost:5432/cloudservice"
	if cfg.Store.DatabaseURL != wantURL {
		t.Errorf("Store.DatabaseURL = %q, want %q", cfg.Store.DatabaseURL, wantURL)
	}
}

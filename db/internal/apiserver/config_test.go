package apiserver

import (
	"testing"
)

func TestNewConfig_Defaults(t *testing.T) {
	cfg := NewConfig()
	if cfg.BindAddr != ":8080" {
		t.Errorf("BindAddr = %q, want %q", cfg.BindAddr, ":8080")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
	if cfg.Store == nil {
		t.Fatal("Store config must not be nil")
	}
	const wantURL = "postgres://postgres:password@localhost:5432/dbservice"
	if cfg.Store.DatabaseURL != wantURL {
		t.Errorf("Store.DatabaseURL = %q, want %q", cfg.Store.DatabaseURL, wantURL)
	}
}

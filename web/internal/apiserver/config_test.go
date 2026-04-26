package apiserver

import (
	"testing"
)

func TestNewConfig_Defaults(t *testing.T) {
	cfg := NewConfig()
	if cfg.BindAddres != ":8081" {
		t.Errorf("BindAddres = %q, want %q", cfg.BindAddres, ":8081")
	}
	if cfg.GrpcAddr != ":8080" {
		t.Errorf("GrpcAddr = %q, want %q", cfg.GrpcAddr, ":8080")
	}
	if cfg.CloudAddr != ":8082" {
		t.Errorf("CloudAddr = %q, want %q", cfg.CloudAddr, ":8082")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
}

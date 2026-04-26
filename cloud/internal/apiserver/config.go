package apiserver

import "cloud/internal/store"

type Config struct {
	BindAddr string `toml:"bind_addr"`
	LogLevel string `toml:"log_level"`
	DbAddr   string `toml:"db_addr"`
	Store    *store.Config
}

func NewConfig() *Config {
	return &Config{
		BindAddr: ":8082",
		LogLevel: "debug",
		DbAddr:   ":8080",
		Store:    store.NewConfig(),
	}
}

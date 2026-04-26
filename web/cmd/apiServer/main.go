package main

import (
	"flag"
	"log/slog"
	"os"
	"web/internal/apiserver"

	"github.com/BurntSushi/toml"
)

var (
	configPath string
)

func init() {
	flag.StringVar(&configPath, "config-path", "configs/apiserver.toml", "path to config file")
}

//TODO: посмотреть чтобы конфиги не пересекались

func main() {
	flag.Parse()

	config := apiserver.NewConfig()
	_, err := toml.DecodeFile(configPath, config)
	if err != nil {
		slog.Error("cant decoded config", "error", err)
		os.Exit(1)
	}

	s := apiserver.New(config)
	if err := s.Start(); err != nil {
		slog.Error("cant start server", "error", err)
	}
}

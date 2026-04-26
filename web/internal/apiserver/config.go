package apiserver

type Config struct {
	BindAddres string `toml:"bind_addr"`
	GrpcAddr   string `toml:"grpc_addr"`
	CloudAddr  string `toml:"cloud_addr"`
	LogLevel   string `toml:"log_level"`
}

func NewConfig() *Config {
	return &Config{
		BindAddres: ":8081",
		GrpcAddr:   ":8080",
		CloudAddr:  ":8082",
		LogLevel:   "debug",
	}
}

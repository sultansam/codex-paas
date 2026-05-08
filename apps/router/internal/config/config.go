package config

import "os"

type Config struct {
	Addr        string
	DatabaseURL string
}

func Load() Config {
	return Config{
		Addr:        getenv("ROUTER_ADDR", ":8088"),
		DatabaseURL: getenv("DATABASE_URL", "postgres://paas:paas@localhost:15432/paas?sslmode=disable"),
	}
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

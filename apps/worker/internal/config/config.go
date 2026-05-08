package config

import "os"

type Config struct {
	Addr          string
	DatabaseURL   string
	RedisURL      string
	WorkspaceRoot string
}

func Load() Config {
	return Config{
		Addr:          getenv("WORKER_ADDR", ":8090"),
		DatabaseURL:   getenv("DATABASE_URL", "postgres://paas:paas@localhost:15432/paas?sslmode=disable"),
		RedisURL:      getenv("REDIS_URL", "redis://localhost:6379"),
		WorkspaceRoot: getenv("WORKSPACE_ROOT", "../.."),
	}
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	MimoAPIKey         string
	MimoBaseURL        string
	MimoModel          string
	MimoEmbedModel     string
	Port               string
	GinMode            string
	DailyTokenBudget   int
	TopKNeighbours     int
}

func Load() *Config {
	_ = godotenv.Load()

	c := &Config{
		MimoAPIKey:     getEnv("MIMO_API_KEY", ""),
		MimoBaseURL:    getEnv("MIMO_BASE_URL", "https://api.xiaomimimo.com/v1"),
		MimoModel:      getEnv("MIMO_MODEL", "mimo-v2.5"),
		MimoEmbedModel: getEnv("MIMO_EMBED_MODEL", "mimo-embedding-v2"),
		Port:           getEnv("PORT", "7700"),
		GinMode:        getEnv("GIN_MODE", "debug"),
	}
	c.DailyTokenBudget = getEnvInt("DAILY_TOKEN_BUDGET", 12_000_000)
	c.TopKNeighbours = getEnvInt("TOP_K_NEIGHBOURS", 8)
	return c
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

package config

import (
	"os"
	"strings"
)

// Config holds runtime settings for garimpo-publico loaded from environment variables.
type Config struct {
	Addr             string
	DatabaseURL      string
	CacheDir         string
	OllamaHost       string
	OllamaChatModel  string
	OllamaEmbedModel string
	CGUAPIKey        string
}

// LoadFromEnv reads configuration from environment variables with local-first defaults.
func LoadFromEnv() Config {
	return Config{
		Addr:             envOr("GARIMPO_ADDR", ":8080"),
		DatabaseURL:      envOr("DATABASE_URL", "postgres://garimpo:garimpo@localhost:5432/garimpo?sslmode=disable"),
		CacheDir:         envOr("GARIMPO_CACHE_DIR", "./data/cache"),
		OllamaHost:       strings.TrimRight(envOr("OLLAMA_HOST", "http://localhost:11434"), "/"),
		OllamaChatModel:  envOr("OLLAMA_CHAT_MODEL", "qwen2.5:7b"),
		OllamaEmbedModel: envOr("OLLAMA_EMBED_MODEL", "bge-m3"),
		CGUAPIKey:        strings.TrimSpace(os.Getenv("CGU_API_KEY")),
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

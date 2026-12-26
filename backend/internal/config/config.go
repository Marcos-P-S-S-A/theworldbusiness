// Package config carrega a configuração do backend a partir de variáveis de ambiente.
package config

import (
	"os"
	"strings"
)

// Config reúne os parâmetros de execução do backend.
type Config struct {
	Env           string
	HTTPAddr      string
	DatabaseURL   string
	OllamaURL     string
	OllamaModel   string
	FrontendURL   string
	MetaAppID     string
	MetaAppSecret string
	JWTSecret     string
}

// Load lê as variáveis de ambiente e aplica os padrões de desenvolvimento.
func Load() Config {
	return Config{
		Env:           env("APP_ENV", "development"),
		HTTPAddr:      env("HTTP_ADDR", ":8080"),
		DatabaseURL:   env("DATABASE_URL", "postgres://theworldbusiness:theworldbusiness@localhost:5433/theworldbusiness?sslmode=disable"),
		OllamaURL:     env("OLLAMA_URL", "http://localhost:11434"),
		OllamaModel:   env("OLLAMA_MODEL", ""),
		FrontendURL:   env("FRONTEND_URL", "http://localhost:8080"),
		MetaAppID:     env("META_APP_ID", ""),
		MetaAppSecret: env("META_APP_SECRET", ""),
		JWTSecret:     env("JWT_SECRET", ""),
	}
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

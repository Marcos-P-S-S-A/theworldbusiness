// Package config carrega a configuração do backend a partir de variáveis de ambiente.
package config

import (
	"os"
	"strings"
)

// ChaveCifraDesenvolvimento é usada apenas quando TOKEN_ENCRYPTION_KEY não está
// definida em desenvolvimento (api e worker precisam decifrar os mesmos dados).
// É uma chave hex de 64 caracteres (32 bytes) reconhecida por internal/canais.
const ChaveCifraDesenvolvimento = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// Config reúne os parâmetros de execução do backend.
type Config struct {
	Env                    string
	HTTPAddr               string
	DatabaseURL            string
	OllamaURL              string
	OllamaModel            string
	FrontendURL            string
	APIPublicURL           string
	MetaAppID              string
	MetaAppSecret          string
	MetaWebhookVerifyToken string
	MetaGraphVersion       string
	MetaGraphURL           string
	MetaOAuthURL           string
	JWTSecret              string
	TokenEncryptionKey     string
	EfiClientID            string
	EfiClientSecret        string
	EfiWebhookToken        string
	EfiAmbiente            string
	EfiPixChave            string
	EfiCertPEM             string
	EfiKeyPEM              string
	FCMProjectID           string
	FCMServiceAccount      string
	FCMAPIURL              string
}

// Load lê as variáveis de ambiente e aplica os padrões de desenvolvimento.
func Load() Config {
	return Config{
		Env:                    env("APP_ENV", "development"),
		HTTPAddr:               env("HTTP_ADDR", ":8080"),
		DatabaseURL:            env("DATABASE_URL", "postgres://theworldbusiness:theworldbusiness@localhost:5433/theworldbusiness?sslmode=disable"),
		OllamaURL:              env("OLLAMA_URL", "http://localhost:11434"),
		OllamaModel:            env("OLLAMA_MODEL", ""),
		FrontendURL:            env("FRONTEND_URL", "http://localhost:8080"),
		APIPublicURL:           strings.TrimRight(env("API_PUBLIC_URL", "http://localhost:8080"), "/"),
		MetaAppID:              env("META_APP_ID", ""),
		MetaAppSecret:          env("META_APP_SECRET", ""),
		MetaWebhookVerifyToken: env("META_WEBHOOK_VERIFY_TOKEN", ""),
		MetaGraphVersion:       env("META_GRAPH_VERSION", "v21.0"),
		MetaGraphURL:           env("META_GRAPH_URL", "https://graph.facebook.com"),
		MetaOAuthURL:           env("META_OAUTH_URL", "https://www.facebook.com"),
		JWTSecret:              env("JWT_SECRET", ""),
		TokenEncryptionKey:     env("TOKEN_ENCRYPTION_KEY", ""),
		EfiClientID:            env("EFIPAY_CLIENT_ID", ""),
		EfiClientSecret:        env("EFIPAY_CLIENT_SECRET", ""),
		EfiWebhookToken:        env("EFIPAY_WEBHOOK_TOKEN", ""),
		EfiAmbiente:            env("EFIPAY_AMBIENTE", "homologacao"),
		EfiPixChave:            env("EFIPAY_PIX_CHAVE", ""),
		EfiCertPEM:             env("EFIPAY_CERT_PEM", ""),
		EfiKeyPEM:              env("EFIPAY_KEY_PEM", ""),
		FCMProjectID:           env("FIREBASE_PROJECT_ID", ""),
		FCMServiceAccount:      env("FIREBASE_SERVICE_ACCOUNT_JSON", ""),
		FCMAPIURL:              env("FCM_API_URL", "https://fcm.googleapis.com"),
	}
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Comando api: servidor HTTP do backend do TheWorldBusiness.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/config"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/httpapi"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/motor"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	segredo, err := segredoJWT(cfg.JWTSecret, cfg.Env, logger)
	if err != nil {
		logger.Error("configuracao invalida", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("falha ao configurar o pool do postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	pingCtx, cancelarPing := context.WithTimeout(ctx, 10*time.Second)
	if err := pool.Ping(pingCtx); err != nil {
		cancelarPing()
		logger.Error("postgres indisponivel", "err", err)
		os.Exit(1)
	}
	cancelarPing()

	st := store.Novo(pool)

	authSvc, err := auth.Novo(st.Auth(), auth.Opcoes{Secret: segredo})
	if err != nil {
		logger.Error("falha ao criar servico de autenticacao", "err", err)
		os.Exit(1)
	}
	empresaSvc := empresa.Novo(st.Empresas())
	assinaturaSvc := assinatura.Novo(st.Assinaturas())
	agenteSvc := agente.Novo(st.Agentes(), empresaSvc, assinaturaSvc)
	catalogoSvc := catalogo.Novo(st.Catalogo(), agenteSvc)
	motorSvc := motor.Novo(agenteSvc, catalogoSvc, nil)

	handler := httpapi.NewRouter(httpapi.Deps{
		Logger:      logger,
		Ready:       st.Ping,
		Auth:        authSvc,
		Empresa:     empresaSvc,
		Agente:      agenteSvc,
		Catalogo:    catalogoSvc,
		Assinatura:  assinaturaSvc,
		Motor:       motorSvc,
		FrontendURL: cfg.FrontendURL,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("api ouvindo", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("falha no servidor http", "err", err)
			stop()
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("falha no shutdown", "err", err)
		os.Exit(1)
	}
	logger.Info("api encerrada")
}

// segredoJWT usa JWT_SECRET; em desenvolvimento aceita um segredo aleatório temporário.
func segredoJWT(configurado, env string, logger *slog.Logger) (string, error) {
	if configurado != "" {
		return configurado, nil
	}
	if env == "production" {
		return "", errors.New("JWT_SECRET é obrigatório em produção")
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	logger.Warn("JWT_SECRET não definido; usando segredo aleatório temporário (sessões expiram ao reiniciar)")
	return hex.EncodeToString(bytes), nil
}

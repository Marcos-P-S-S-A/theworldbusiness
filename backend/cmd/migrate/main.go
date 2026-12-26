// Comando migrate: aplica as migrações SQL versionadas no PostgreSQL.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/config"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/database"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	ctx, cancelar := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelar()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("falha ao configurar o pool do postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Error("postgres indisponivel", "err", err)
		os.Exit(1)
	}
	if err := database.Migrar(ctx, pool); err != nil {
		logger.Error("falha ao aplicar migracoes", "err", err)
		os.Exit(1)
	}
	logger.Info("migracoes aplicadas")
}

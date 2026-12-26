// Package database abre a conexão com o PostgreSQL e aplica as migrações.
package database

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/migrations"
)

const travaMigracoes int64 = 0x7477625f6d6967 // "twb_mig"

// Migrar aplica, em ordem de nome, as migrações ainda não aplicadas.
// Cada arquivo roda em transação própria e fica registrado em schema_migrations.
func Migrar(ctx context.Context, pool *pgxpool.Pool) error {
	conexao, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("database: adquirir conexao: %w", err)
	}
	defer conexao.Release()

	if _, err := conexao.Exec(ctx, "SELECT pg_advisory_lock($1)", travaMigracoes); err != nil {
		return fmt.Errorf("database: travar migracoes: %w", err)
	}
	defer func() {
		_, _ = conexao.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", travaMigracoes)
	}()

	if _, err := conexao.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			versao text PRIMARY KEY,
			aplicada_em timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("database: criar schema_migrations: %w", err)
	}

	entradas, err := migrations.FS.ReadDir(".")
	if err != nil {
		return fmt.Errorf("database: ler migracoes: %w", err)
	}
	versoes := make([]string, 0, len(entradas))
	for _, entrada := range entradas {
		if !entrada.IsDir() && strings.HasSuffix(entrada.Name(), ".sql") {
			versoes = append(versoes, entrada.Name())
		}
	}
	sort.Strings(versoes)

	for _, versao := range versoes {
		if err := aplicarMigracao(ctx, conexao, versao); err != nil {
			return err
		}
	}
	return nil
}

func aplicarMigracao(ctx context.Context, conexao *pgxpool.Conn, versao string) error {
	var aplicada bool
	if err := conexao.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE versao = $1)", versao,
	).Scan(&aplicada); err != nil {
		return fmt.Errorf("database: verificar migracao %s: %w", versao, err)
	}
	if aplicada {
		return nil
	}

	sql, err := migrations.FS.ReadFile(versao)
	if err != nil {
		return fmt.Errorf("database: ler migracao %s: %w", versao, err)
	}

	tx, err := conexao.Begin(ctx)
	if err != nil {
		return fmt.Errorf("database: iniciar transacao da migracao %s: %w", versao, err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	// O protocolo simples aceita vários comandos no mesmo arquivo.
	if _, err := tx.Conn().PgConn().Exec(ctx, string(sql)).ReadAll(); err != nil {
		return fmt.Errorf("database: aplicar migracao %s: %w", versao, err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (versao) VALUES ($1)", versao); err != nil {
		return fmt.Errorf("database: registrar migracao %s: %w", versao, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("database: confirmar migracao %s: %w", versao, err)
	}
	return nil
}

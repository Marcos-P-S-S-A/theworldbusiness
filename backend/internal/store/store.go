// Package store implementa os repositórios sobre PostgreSQL (pgxpool).
package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store reúne todos os repositórios do sistema sobre um pool do PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// Novo cria o Store sobre o pool informado.
func Novo(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping verifica a conectividade com o banco (usado pelo /readyz).
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// Auth devolve o repositório de autenticação.
func (s *Store) Auth() *Auth { return &Auth{s} }

// Empresas devolve o repositório de empresas.
func (s *Store) Empresas() *Empresas { return &Empresas{s} }

// Agentes devolve o repositório de agentes.
func (s *Store) Agentes() *Agentes { return &Agentes{s} }

// Catalogo devolve o repositório do catálogo.
func (s *Store) Catalogo() *Catalogo { return &Catalogo{s} }

// Assinaturas devolve o repositório de assinaturas.
func (s *Store) Assinaturas() *Assinaturas { return &Assinaturas{s} }

// Conversas devolve o repositório de conversas.
func (s *Store) Conversas() *Conversas { return &Conversas{s} }

// Canais devolve o repositório de canais (Meta e widget).
func (s *Store) Canais() *Canais { return &Canais{s} }

// Agendamentos devolve o repositório de agendamentos (agenda do cliente).
func (s *Store) Agendamentos() *Agendamentos { return &Agendamentos{s} }

// Dispositivos devolve o repositório de dispositivos de push.
func (s *Store) Dispositivos() *Dispositivos { return &Dispositivos{s} }

// Webhooks devolve o repositório de eventos de webhook (idempotência).
func (s *Store) Webhooks() *Webhooks { return &Webhooks{s} }

// Contas devolve o repositório de contas (exclusão da conta do usuário).
func (s *Store) Contas() *Contas { return &Contas{s} }

func violacaoUnica(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func naoNuloTexto(lista []string) []string {
	if lista == nil {
		return []string{}
	}
	return lista
}

func naoNuloInt(lista []int) []int {
	if lista == nil {
		return []int{}
	}
	return lista
}

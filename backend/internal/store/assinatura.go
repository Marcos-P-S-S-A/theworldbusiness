package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
)

// Tipo Assinaturas adapta o Store ao repositório de assinaturas.
type Assinaturas struct{ *Store }

var _ assinatura.Repository = (*Assinaturas)(nil)

const camposAssinatura = `id, agente_id, plano, status, inicio_em, fim_em, gateway_id, criado_em, atualizado_em`

type linhaAssinatura interface {
	Scan(dest ...any) error
}

func scanAssinatura(linha linhaAssinatura) (*assinatura.Assinatura, error) {
	a := &assinatura.Assinatura{}
	err := linha.Scan(
		&a.ID, &a.AgenteID, &a.Plano, &a.Status, &a.InicioEm, &a.FimEm,
		&a.GatewayID, &a.CriadoEm, &a.AtualizadoEm,
	)
	if err != nil {
		return nil, err
	}
	return a, nil
}

// ListarPlanos devolve os planos comerciais ordenados pela periodicidade.
func (s *Assinaturas) ListarPlanos(ctx context.Context) ([]assinatura.Plano, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT codigo, preco_centavos, periodicidade_meses
		FROM planos ORDER BY periodicidade_meses`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()

	planos := make([]assinatura.Plano, 0)
	for linhas.Next() {
		p := assinatura.Plano{}
		if err := linhas.Scan(&p.Codigo, &p.PrecoCentavos, &p.PeriodicidadeMeses); err != nil {
			return nil, err
		}
		planos = append(planos, p)
	}
	return planos, linhas.Err()
}

// BuscarPlano procura o plano pelo código.
func (s *Assinaturas) BuscarPlano(ctx context.Context, codigo string) (*assinatura.Plano, error) {
	p := &assinatura.Plano{}
	err := s.pool.QueryRow(ctx, `
		SELECT codigo, preco_centavos, periodicidade_meses FROM planos WHERE codigo = $1`, codigo,
	).Scan(&p.Codigo, &p.PrecoCentavos, &p.PeriodicidadeMeses)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrPlanoNaoEncontrado
		}
		return nil, err
	}
	return p, nil
}

// BuscarRecentePorAgente devolve a assinatura mais recente do agente.
func (s *Assinaturas) BuscarRecentePorAgente(ctx context.Context, agenteID string) (*assinatura.Assinatura, error) {
	a, err := scanAssinatura(s.pool.QueryRow(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas
		WHERE agente_id = $1 ORDER BY criado_em DESC, id DESC LIMIT 1`, agenteID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrNaoEncontrada
		}
		return nil, err
	}
	return a, nil
}

// BuscarAtivaPorAgente devolve a assinatura ativa e vigente do agente.
func (s *Assinaturas) BuscarAtivaPorAgente(ctx context.Context, agenteID string, agora time.Time) (*assinatura.Assinatura, error) {
	a, err := scanAssinatura(s.pool.QueryRow(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas
		WHERE agente_id = $1 AND status = 'ativa'
		  AND (fim_em IS NULL OR fim_em > $2)
		ORDER BY criado_em DESC, id DESC LIMIT 1`, agenteID, agora))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrNaoEncontrada
		}
		return nil, err
	}
	return a, nil
}

// BuscarPorID devolve a assinatura pelo ID.
func (s *Assinaturas) BuscarPorID(ctx context.Context, id string) (*assinatura.Assinatura, error) {
	a, err := scanAssinatura(s.pool.QueryRow(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas WHERE id = $1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrNaoEncontrada
		}
		return nil, err
	}
	return a, nil
}

// Criar insere a assinatura.
func (s *Assinaturas) Criar(ctx context.Context, a *assinatura.Assinatura) error {
	return s.pool.QueryRow(ctx, `
		INSERT INTO assinaturas (id, agente_id, plano, status, inicio_em, fim_em, gateway_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING criado_em, atualizado_em`,
		a.ID, a.AgenteID, a.Plano, a.Status, a.InicioEm, a.FimEm, a.GatewayID,
	).Scan(&a.CriadoEm, &a.AtualizadoEm)
}

// Atualizar grava as alterações da assinatura.
func (s *Assinaturas) Atualizar(ctx context.Context, a *assinatura.Assinatura) error {
	err := s.pool.QueryRow(ctx, `
		UPDATE assinaturas SET
			plano = $2, status = $3, inicio_em = $4, fim_em = $5,
			gateway_id = $6, atualizado_em = now()
		WHERE id = $1
		RETURNING atualizado_em`,
		a.ID, a.Plano, a.Status, a.InicioEm, a.FimEm, a.GatewayID,
	).Scan(&a.AtualizadoEm)
	if err != nil && errors.Is(err, pgx.ErrNoRows) {
		return assinatura.ErrNaoEncontrada
	}
	return err
}

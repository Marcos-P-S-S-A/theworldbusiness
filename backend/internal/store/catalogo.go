package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
)

// Tipo Catalogo adapta o Store ao repositório do catálogo.
type Catalogo struct{ *Store }

var _ catalogo.Repository = (*Catalogo)(nil)

const camposItem = `id, agente_id, nome, nome_normalizado, tipo, preco_centavos, duracao, duracao_unidade, link, ativo, criado_em, atualizado_em`

type linhaItem interface {
	Scan(dest ...any) error
}

func scanItem(linha linhaItem) (*catalogo.Item, error) {
	item := &catalogo.Item{}
	err := linha.Scan(
		&item.ID, &item.AgenteID, &item.Nome, &item.NomeNormalizado, &item.Tipo,
		&item.PrecoCentavos, &item.Duracao, &item.DuracaoUnidade, &item.Link, &item.Ativo,
		&item.CriadoEm, &item.AtualizadoEm,
	)
	if err != nil {
		return nil, err
	}
	return item, nil
}

// ListarPorAgente devolve os itens do catálogo em ordem de criação.
func (s *Catalogo) ListarPorAgente(ctx context.Context, agenteID string) ([]catalogo.Item, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT `+camposItem+` FROM catalogo_itens
		WHERE agente_id = $1 ORDER BY criado_em, id`, agenteID)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()

	lista := make([]catalogo.Item, 0)
	for linhas.Next() {
		item, err := scanItem(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *item)
	}
	return lista, linhas.Err()
}

// BuscarPorID devolve o item ou catalogo.ErrNaoEncontrado.
func (s *Catalogo) BuscarPorID(ctx context.Context, id string) (*catalogo.Item, error) {
	item, err := scanItem(s.pool.QueryRow(ctx, `
		SELECT `+camposItem+` FROM catalogo_itens WHERE id = $1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, catalogo.ErrNaoEncontrado
		}
		return nil, err
	}
	return item, nil
}

// Criar insere o item; nome repetido no agente devolve catalogo.ErrNomeDuplicado.
func (s *Catalogo) Criar(ctx context.Context, item *catalogo.Item) error {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO catalogo_itens (id, agente_id, nome, nome_normalizado, tipo, preco_centavos, duracao, duracao_unidade, link, ativo)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING criado_em, atualizado_em`,
		item.ID, item.AgenteID, item.Nome, item.NomeNormalizado, item.Tipo,
		item.PrecoCentavos, item.Duracao, item.DuracaoUnidade, item.Link, item.Ativo,
	).Scan(&item.CriadoEm, &item.AtualizadoEm)
	if err != nil {
		if violacaoUnica(err) {
			return catalogo.ErrNomeDuplicado
		}
		return err
	}
	return nil
}

// Atualizar grava as alterações do item.
func (s *Catalogo) Atualizar(ctx context.Context, item *catalogo.Item) error {
	err := s.pool.QueryRow(ctx, `
		UPDATE catalogo_itens SET
			nome = $2, nome_normalizado = $3, tipo = $4, preco_centavos = $5,
			duracao = $6, duracao_unidade = $7, link = $8, ativo = $9,
			atualizado_em = now()
		WHERE id = $1
		RETURNING atualizado_em`,
		item.ID, item.Nome, item.NomeNormalizado, item.Tipo, item.PrecoCentavos,
		item.Duracao, item.DuracaoUnidade, item.Link, item.Ativo,
	).Scan(&item.AtualizadoEm)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return catalogo.ErrNaoEncontrado
		}
		if violacaoUnica(err) {
			return catalogo.ErrNomeDuplicado
		}
		return err
	}
	return nil
}

// Excluir remove o item do catálogo.
func (s *Catalogo) Excluir(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM catalogo_itens WHERE id = $1`, id)
	return err
}

// ContarPorAgente conta os itens do catálogo do agente.
func (s *Catalogo) ContarPorAgente(ctx context.Context, agenteID string) (int, error) {
	var total int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM catalogo_itens WHERE agente_id = $1`, agenteID).Scan(&total)
	return total, err
}

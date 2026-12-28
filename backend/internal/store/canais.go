package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/canais"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Tipo Canais adapta o Store ao repositório de canais.
type Canais struct{ *Store }

var _ canais.Repository = (*Canais)(nil)

const camposCanal = `id, agente_id, tipo, status, identificador_externo, credenciais_cifradas, criado_em, atualizado_em`

type linhaCanal interface {
	Scan(dest ...any) error
}

func scanCanal(linha linhaCanal) (*canais.Canal, error) {
	c := &canais.Canal{}
	err := linha.Scan(
		&c.ID, &c.AgenteID, &c.Tipo, &c.Status, &c.IdentificadorExterno,
		&c.CredenciaisCifradas, &c.CriadoEm, &c.AtualizadoEm,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// ListarPorAgente devolve os canais do agente em ordem de criação.
func (s *Canais) ListarPorAgente(ctx context.Context, agenteID string) ([]canais.Canal, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT `+camposCanal+`
		FROM canais
		WHERE agente_id = $1
		ORDER BY criado_em, id`, agenteID)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()

	lista := make([]canais.Canal, 0)
	for linhas.Next() {
		c, err := scanCanal(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *c)
	}
	return lista, linhas.Err()
}

// BuscarPorID devolve o canal ou canais.ErrNaoEncontrado.
func (s *Canais) BuscarPorID(ctx context.Context, id string) (*canais.Canal, error) {
	c, err := scanCanal(s.pool.QueryRow(ctx, `
		SELECT `+camposCanal+` FROM canais WHERE id = $1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, canais.ErrNaoEncontrado
		}
		return nil, err
	}
	return c, nil
}

// BuscarPorExterno devolve o canal pelo par (tipo, identificador_externo).
func (s *Canais) BuscarPorExterno(ctx context.Context, tipo, identificadorExterno string) (*canais.Canal, error) {
	identificadorExterno = strings.TrimSpace(identificadorExterno)
	if identificadorExterno == "" {
		return nil, canais.ErrNaoEncontrado
	}
	c, err := scanCanal(s.pool.QueryRow(ctx, `
		SELECT `+camposCanal+`
		FROM canais
		WHERE tipo = $1 AND identificador_externo = $2`, tipo, identificadorExterno))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, canais.ErrNaoEncontrado
		}
		return nil, err
	}
	return c, nil
}

// Conectar grava os canais descobertos no OAuth numa única transação. Canais já
// existentes do mesmo agente são atualizados (reconexão); identificadores de
// outro agente abortam tudo com canais.ErrCanalEmUso (nada é gravado).
func (s *Canais) Conectar(ctx context.Context, agenteID string, lista []canais.Canal) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	for _, c := range lista {
		var donoAtual string
		err := tx.QueryRow(ctx, `
			SELECT agente_id FROM canais
			WHERE tipo = $1 AND identificador_externo = $2
			FOR UPDATE`, c.Tipo, c.IdentificadorExterno).Scan(&donoAtual)
		switch {
		case err == nil && donoAtual != agenteID:
			return canais.ErrCanalEmUso
		case err == nil:
			// Reconexão do mesmo agente: renova credenciais, status e nome do canal.
			if _, err := tx.Exec(ctx, `
				UPDATE canais SET status = $3, credenciais_cifradas = $4, atualizado_em = now()
				WHERE tipo = $1 AND identificador_externo = $2`,
				c.Tipo, c.IdentificadorExterno, c.Status, c.CredenciaisCifradas); err != nil {
				return err
			}
		case errors.Is(err, pgx.ErrNoRows):
			if _, err := tx.Exec(ctx, `
				INSERT INTO canais (id, agente_id, tipo, status, identificador_externo, credenciais_cifradas)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				c.ID, agenteID, c.Tipo, c.Status, c.IdentificadorExterno, c.CredenciaisCifradas); err != nil {
				if violacaoUnica(err) {
					return canais.ErrCanalEmUso
				}
				return err
			}
		default:
			return err
		}
	}
	return tx.Commit(ctx)
}

// Excluir remove o canal (conversas e mensagens caem em cascata).
func (s *Canais) Excluir(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM canais WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return canais.ErrNaoEncontrado
	}
	return nil
}

// chaveWidget gera a chave pública do widget (32 bytes em hexadecimal).
func chaveWidget() string {
	return strings.ReplaceAll(uid.Novo(), "-", "") + strings.ReplaceAll(uid.Novo(), "-", "")
}

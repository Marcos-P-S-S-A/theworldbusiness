package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
)

// Tipo Empresas adapta o Store ao repositório de empresas.
type Empresas struct{ *Store }

var _ empresa.Repository = (*Empresas)(nil)

// BuscarPorUsuario busca a empresa do usuário (uma por usuário).
func (s *Empresas) BuscarPorUsuario(ctx context.Context, usuarioID string) (*empresa.Empresa, error) {
	e := &empresa.Empresa{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, usuario_id, nome, segmento_cnae, estado, municipios, criado_em, atualizado_em
		FROM empresas WHERE usuario_id = $1`, usuarioID,
	).Scan(&e.ID, &e.UsuarioID, &e.Nome, &e.SegmentoCNAE, &e.Estado, &e.Municipios, &e.CriadoEm, &e.AtualizadoEm)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, empresa.ErrNaoEncontrada
		}
		return nil, err
	}
	if e.Municipios == nil {
		e.Municipios = []string{}
	}
	return e, nil
}

// NomePorID devolve o nome da empresa pelo id (vazio se não existir).
// Usado pelos canais para montar o contexto do motor a partir do agente.
func (s *Empresas) NomePorID(ctx context.Context, empresaID string) (string, error) {
	var nome string
	err := s.pool.QueryRow(ctx, `SELECT nome FROM empresas WHERE id = $1`, empresaID).Scan(&nome)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return nome, nil
}

// Salvar insere ou atualiza a empresa pelo usuario_id.
func (s *Empresas) Salvar(ctx context.Context, e *empresa.Empresa) error {
	return s.pool.QueryRow(ctx, `
		INSERT INTO empresas (id, usuario_id, nome, segmento_cnae, estado, municipios)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (usuario_id) DO UPDATE SET
			nome = EXCLUDED.nome,
			segmento_cnae = EXCLUDED.segmento_cnae,
			estado = EXCLUDED.estado,
			municipios = EXCLUDED.municipios,
			atualizado_em = now()
		RETURNING id, criado_em, atualizado_em`,
		e.ID, e.UsuarioID, e.Nome, e.SegmentoCNAE, e.Estado, naoNuloTexto(e.Municipios),
	).Scan(&e.ID, &e.CriadoEm, &e.AtualizadoEm)
}

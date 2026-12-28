package store

import (
	"context"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/push"
)

// Tipo Dispositivos adapta o Store ao repositório de dispositivos de push.
type Dispositivos struct{ *Store }

var _ push.Repository = (*Dispositivos)(nil)

// Registrar insere o token ou atualiza/transfere o registro existente (upsert por token).
func (s *Dispositivos) Registrar(ctx context.Context, d *push.Dispositivo) error {
	return s.pool.QueryRow(ctx, `
		INSERT INTO dispositivos_push (id, usuario_id, token, plataforma)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (token) DO UPDATE SET
			usuario_id = EXCLUDED.usuario_id,
			plataforma = EXCLUDED.plataforma,
			atualizado_em = now()
		RETURNING id, criado_em, atualizado_em`,
		d.ID, d.UsuarioID, d.Token, d.Plataforma,
	).Scan(&d.ID, &d.CriadoEm, &d.AtualizadoEm)
}

// Remover desregistra o token do usuário informado (token de outro usuário não é afetado).
func (s *Dispositivos) Remover(ctx context.Context, usuarioID, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM dispositivos_push WHERE usuario_id = $1 AND token = $2`, usuarioID, token)
	return err
}

// ListarPorUsuario devolve os dispositivos do usuário em ordem de criação.
func (s *Dispositivos) ListarPorUsuario(ctx context.Context, usuarioID string) ([]push.Dispositivo, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT id, usuario_id, token, plataforma, criado_em, atualizado_em
		FROM dispositivos_push WHERE usuario_id = $1 ORDER BY criado_em, id`, usuarioID)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	lista := make([]push.Dispositivo, 0)
	for linhas.Next() {
		var d push.Dispositivo
		if err := linhas.Scan(&d.ID, &d.UsuarioID, &d.Token, &d.Plataforma, &d.CriadoEm, &d.AtualizadoEm); err != nil {
			return nil, err
		}
		lista = append(lista, d)
	}
	return lista, linhas.Err()
}

// RemoverPorToken remove o token de qualquer usuário (token inválido recusado pelo FCM).
func (s *Dispositivos) RemoverPorToken(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM dispositivos_push WHERE token = $1`, token)
	return err
}

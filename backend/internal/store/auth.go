package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
)

// Tipo Auth adapta o Store ao repositório de autenticação.
type Auth struct{ *Store }

var _ auth.Repository = (*Auth)(nil)

// CriarUsuario insere o usuário e preenche os timestamps gerados pelo banco.
func (s *Auth) CriarUsuario(ctx context.Context, u *auth.Usuario) error {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO usuarios (id, email, senha_hash, nome, papel)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING criado_em, atualizado_em`,
		u.ID, u.Email, u.SenhaHash, u.Nome, u.Papel,
	).Scan(&u.CriadoEm, &u.AtualizadoEm)
	if err != nil {
		if violacaoUnica(err) {
			return auth.ErrEmailEmUso
		}
		return err
	}
	return nil
}

// BuscarUsuarioPorEmail procura o usuário pelo e-mail normalizado.
func (s *Auth) BuscarUsuarioPorEmail(ctx context.Context, email string) (*auth.Usuario, error) {
	return s.buscarUsuario(ctx, "WHERE email = $1", email)
}

// BuscarUsuarioPorID procura o usuário pelo ID.
func (s *Auth) BuscarUsuarioPorID(ctx context.Context, id string) (*auth.Usuario, error) {
	return s.buscarUsuario(ctx, "WHERE id = $1", id)
}

func (s *Auth) buscarUsuario(ctx context.Context, filtro string, valor string) (*auth.Usuario, error) {
	usuario := &auth.Usuario{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, senha_hash, nome, papel, criado_em, atualizado_em
		FROM usuarios `+filtro, valor,
	).Scan(&usuario.ID, &usuario.Email, &usuario.SenhaHash, &usuario.Nome, &usuario.Papel, &usuario.CriadoEm, &usuario.AtualizadoEm)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.ErrUsuarioNaoEncontrado
		}
		return nil, err
	}
	return usuario, nil
}

// CriarRefreshToken persiste o hash do refresh token.
func (s *Auth) CriarRefreshToken(ctx context.Context, t *auth.RefreshToken) error {
	return s.pool.QueryRow(ctx, `
		INSERT INTO auth_refresh_tokens (id, usuario_id, token_hash, expira_em)
		VALUES ($1, $2, $3, $4)
		RETURNING criado_em`,
		t.ID, t.UsuarioID, t.TokenHash, t.ExpiraEm,
	).Scan(&t.CriadoEm)
}

// BuscarRefreshTokenPorHash procura o refresh token pelo hash SHA-256.
func (s *Auth) BuscarRefreshTokenPorHash(ctx context.Context, hash string) (*auth.RefreshToken, error) {
	token := &auth.RefreshToken{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, usuario_id, token_hash, expira_em, revogado_em, criado_em
		FROM auth_refresh_tokens WHERE token_hash = $1`, hash,
	).Scan(&token.ID, &token.UsuarioID, &token.TokenHash, &token.ExpiraEm, &token.RevogadoEm, &token.CriadoEm)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.ErrRefreshNaoEncontrado
		}
		return nil, err
	}
	return token, nil
}

// RevogarRefreshToken marca o token como revogado se ainda estiver ativo.
func (s *Auth) RevogarRefreshToken(ctx context.Context, id string, em time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE auth_refresh_tokens SET revogado_em = $2
		WHERE id = $1 AND revogado_em IS NULL`, id, em)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

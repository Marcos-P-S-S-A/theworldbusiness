package store

import (
	"context"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conta"
)

// Tipo Contas adapta o Store ao repositório de contas (exclusão da conta do usuário).
type Contas struct{ *Store }

var _ conta.Repositorio = (*Contas)(nil)

// BuscarUsuarioPorID procura o usuário pelo ID.
func (s *Contas) BuscarUsuarioPorID(ctx context.Context, id string) (*auth.Usuario, error) {
	return s.Auth().BuscarUsuarioPorID(ctx, id)
}

// ListarAssinaturasComGatewayDoUsuario devolve as assinaturas ativas ou pendentes dos
// agentes do usuário que têm assinatura recorrente no gateway (gateway_id preenchido).
func (s *Contas) ListarAssinaturasComGatewayDoUsuario(ctx context.Context, usuarioID string) ([]assinatura.Assinatura, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT a.id, a.agente_id, a.plano, a.status, a.inicio_em, a.fim_em, a.gateway_id, a.criado_em, a.atualizado_em
		FROM assinaturas a
		JOIN agentes ag ON ag.id = a.agente_id
		JOIN empresas e ON e.id = ag.empresa_id
		WHERE e.usuario_id = $1 AND a.status IN ('ativa', 'pendente') AND a.gateway_id <> ''
		ORDER BY a.criado_em`, usuarioID)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()

	lista := make([]assinatura.Assinatura, 0)
	for linhas.Next() {
		a, err := scanAssinatura(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *a)
	}
	return lista, linhas.Err()
}

// ExcluirUsuario apaga o usuário; os dados vinculados (empresa, agentes, catálogo, canais,
// conversas, mensagens, assinaturas, pagamentos, agendamentos, dispositivos de push e
// refresh tokens) são removidos em cascata pelas chaves estrangeiras.
func (s *Contas) ExcluirUsuario(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM usuarios WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return auth.ErrUsuarioNaoEncontrado
	}
	return nil
}

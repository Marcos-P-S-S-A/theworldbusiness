package store

import (
	"context"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Tipo Conversas adapta o Store ao repositório de conversas.
type Conversas struct{ *Store }

var _ conversa.Repository = (*Conversas)(nil)

// BuscarOuCriarConversa devolve a conversa do contato no agente/canal, criando se preciso.
func (s *Conversas) BuscarOuCriarConversa(ctx context.Context, agenteID, canalID, contatoExterno string) (*conversa.Conversa, error) {
	c := &conversa.Conversa{
		ID:             uid.Novo(),
		AgenteID:       agenteID,
		CanalID:        canalID,
		ContatoExterno: contatoExterno,
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO conversas (id, agente_id, canal_id, contato_externo)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (agente_id, canal_id, contato_externo) DO UPDATE SET atualizado_em = now()
		RETURNING id, criado_em, atualizado_em`,
		c.ID, agenteID, canalID, contatoExterno,
	).Scan(&c.ID, &c.CriadoEm, &c.AtualizadoEm)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// RegistrarMensagem insere a mensagem na conversa.
func (s *Conversas) RegistrarMensagem(ctx context.Context, m *conversa.Mensagem) error {
	return s.pool.QueryRow(ctx, `
		INSERT INTO mensagens (id, conversa_id, direcao, conteudo, status_envio)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING criado_em`,
		m.ID, m.ConversaID, m.Direcao, m.Conteudo, m.StatusEnvio,
	).Scan(&m.CriadoEm)
}

// AtualizarStatusMensagem altera o status_envio da mensagem (ex.: enviada, entregue, erro).
func (s *Conversas) AtualizarStatusMensagem(ctx context.Context, id, status string) error {
	_, err := s.pool.Exec(ctx, `UPDATE mensagens SET status_envio = $2 WHERE id = $1`, id, status)
	return err
}

// ListarUltimasMensagens devolve as últimas mensagens em ordem cronológica.
func (s *Conversas) ListarUltimasMensagens(ctx context.Context, conversaID string, limite int) ([]conversa.Mensagem, error) {
	if limite <= 0 {
		return []conversa.Mensagem{}, nil
	}
	linhas, err := s.pool.Query(ctx, `
		SELECT id, conversa_id, direcao, conteudo, status_envio, criado_em
		FROM (
			SELECT id, conversa_id, direcao, conteudo, status_envio, criado_em
			FROM mensagens
			WHERE conversa_id = $1
			ORDER BY criado_em DESC, id DESC
			LIMIT $2
		) AS recentes
		ORDER BY criado_em ASC, id ASC`, conversaID, limite)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()

	lista := make([]conversa.Mensagem, 0)
	for linhas.Next() {
		m := conversa.Mensagem{}
		if err := linhas.Scan(&m.ID, &m.ConversaID, &m.Direcao, &m.Conteudo, &m.StatusEnvio, &m.CriadoEm); err != nil {
			return nil, err
		}
		lista = append(lista, m)
	}
	return lista, linhas.Err()
}

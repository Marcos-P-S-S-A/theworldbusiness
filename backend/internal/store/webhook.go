package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/canais"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Tipo Webhooks adapta o Store ao repositório de eventos de webhook (idempotência).
type Webhooks struct{ *Store }

var _ canais.EventoRepository = (*Webhooks)(nil)

// RegistrarEvento insere o evento em webhook_eventos; se (origem, chave) já existir,
// devolve novo=false sem erro (entrega duplicada).
func (s *Webhooks) RegistrarEvento(ctx context.Context, origem, chave string, payload []byte) (string, bool, error) {
	id := uid.Novo()
	var idGravado string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO webhook_eventos (id, origem, chave, payload)
		VALUES ($1, $2, $3, $4::jsonb)
		ON CONFLICT (origem, chave) DO NOTHING
		RETURNING id`, id, origem, chave, string(payload)).Scan(&idGravado)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	return idGravado, true, nil
}

// MarcarProcessado registra o fim do processamento do evento.
func (s *Webhooks) MarcarProcessado(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE webhook_eventos SET processado_em = now() WHERE id = $1`, id)
	return err
}

// RemoverEvento apaga o evento (usado quando o processamento falha e a Meta deve reenviar).
func (s *Webhooks) RemoverEvento(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM webhook_eventos WHERE id = $1`, id)
	return err
}

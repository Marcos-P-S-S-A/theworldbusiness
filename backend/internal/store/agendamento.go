package store

import (
	"context"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agendamento"
)

// Tipo Agendamentos adapta o Store ao repositório de agendamentos do cliente.
type Agendamentos struct{ *Store }

var _ agendamento.Repository = (*Agendamentos)(nil)

// Criar insere o agendamento; conflito com outro horário confirmado do mesmo
// agente/data vira agendamento.ErrHorarioOcupado.
func (s *Agendamentos) Criar(ctx context.Context, a *agendamento.Agendamento) error {
	var itemID any
	if a.ItemID != "" {
		itemID = a.ItemID
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO agendamentos (id, agente_id, item_id, item_nome, cliente_nome, cliente_contato, data, hora_inicio, hora_fim, status, observacao)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10, $11)
		RETURNING criado_em`,
		a.ID, a.AgenteID, itemID, a.ItemNome, a.ClienteNome, a.ClienteContato, a.Data, a.HoraInicio, a.HoraFim, a.Status, a.Observacao,
	).Scan(&a.CriadoEm)
	if err != nil {
		if violacaoUnica(err) {
			return agendamento.ErrHorarioOcupado
		}
		return err
	}
	return nil
}

// ListarConfirmadosNoDia devolve os agendamentos confirmados do agente na data (AAAA-MM-DD).
func (s *Agendamentos) ListarConfirmadosNoDia(ctx context.Context, agenteID, data string) ([]agendamento.Agendamento, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT id, agente_id, COALESCE(item_id::text, ''), item_nome, cliente_nome, cliente_contato,
		       to_char(data, 'YYYY-MM-DD'), hora_inicio, hora_fim, status, observacao, criado_em
		FROM agendamentos
		WHERE agente_id = $1 AND data = $2::date AND status = 'confirmado'
		ORDER BY hora_inicio, id`, agenteID, data)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	lista := make([]agendamento.Agendamento, 0)
	for linhas.Next() {
		var a agendamento.Agendamento
		if err := linhas.Scan(
			&a.ID, &a.AgenteID, &a.ItemID, &a.ItemNome, &a.ClienteNome, &a.ClienteContato,
			&a.Data, &a.HoraInicio, &a.HoraFim, &a.Status, &a.Observacao, &a.CriadoEm,
		); err != nil {
			return nil, err
		}
		lista = append(lista, a)
	}
	return lista, linhas.Err()
}

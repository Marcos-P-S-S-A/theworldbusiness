package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Tipo Agentes adapta o Store ao repositório de agentes.
type Agentes struct{ *Store }

var _ agente.Repository = (*Agentes)(nil)

const consultaAgente = `
SELECT a.id, a.empresa_id, a.nome, a.apresentacao, a.manual_pdf_nome,
       a.nome_responsavel, a.whatsapp_responsavel, a.whatsapp_transferencia,
       a.status, a.criado_em, a.atualizado_em,
       COALESCE(r.realiza_agendamentos, false),
       COALESCE(r.modalidades, '{}'),
       COALESCE(r.gerencia_agenda, false),
       COALESCE(r.dias_funcionamento, '{}'),
       COALESCE(r.horarios_por_dia, '{}'::jsonb)::text,
       COALESCE(r.vende_produtos, false),
       COALESCE(r.tipos_produto, '{}'),
       COALESCE(r.regras_limite, '')
FROM agentes a
LEFT JOIN agente_regras r ON r.agente_id = a.id`

type linhaAgente interface {
	Scan(dest ...any) error
}

func scanAgente(linha linhaAgente) (*agente.Agente, error) {
	a := &agente.Agente{}
	var horariosJSON string
	err := linha.Scan(
		&a.ID, &a.EmpresaID, &a.Nome, &a.Apresentacao, &a.ManualPDFNome,
		&a.NomeResponsavel, &a.WhatsAppResponsavel, &a.WhatsAppTransferencia,
		&a.Status, &a.CriadoEm, &a.AtualizadoEm,
		&a.Regras.RealizaAgendamentos, &a.Regras.Modalidades, &a.Regras.GerenciaAgenda,
		&a.Regras.DiasFuncionamento, &horariosJSON, &a.Regras.VendeProdutos,
		&a.Regras.TiposProduto, &a.Regras.RegrasLimite,
	)
	if err != nil {
		return nil, err
	}
	a.Regras.HorariosPorDia = map[string]agente.HorarioDia{}
	if texto := strings.TrimSpace(horariosJSON); texto != "" && texto != "null" {
		if err := json.Unmarshal([]byte(texto), &a.Regras.HorariosPorDia); err != nil {
			return nil, fmt.Errorf("store: horarios_por_dia invalido para o agente %s: %w", a.ID, err)
		}
	}
	if a.Regras.Modalidades == nil {
		a.Regras.Modalidades = []string{}
	}
	if a.Regras.DiasFuncionamento == nil {
		a.Regras.DiasFuncionamento = []int{}
	}
	if a.Regras.TiposProduto == nil {
		a.Regras.TiposProduto = []string{}
	}
	return a, nil
}

// ListarPorEmpresa devolve os agentes da empresa em ordem de criação.
func (s *Agentes) ListarPorEmpresa(ctx context.Context, empresaID string) ([]agente.Agente, error) {
	linhas, err := s.pool.Query(ctx, consultaAgente+`
		WHERE a.empresa_id = $1
		ORDER BY a.criado_em, a.id`, empresaID)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()

	lista := make([]agente.Agente, 0)
	for linhas.Next() {
		a, err := scanAgente(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *a)
	}
	return lista, linhas.Err()
}

// BuscarPorID devolve o agente com as regras ou agente.ErrNaoEncontrado.
func (s *Agentes) BuscarPorID(ctx context.Context, id string) (*agente.Agente, error) {
	a, err := scanAgente(s.pool.QueryRow(ctx, consultaAgente+` WHERE a.id = $1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, agente.ErrNaoEncontrado
		}
		return nil, err
	}
	return a, nil
}

// Criar grava agente + regras + canal widget conectado na mesma transação.
func (s *Agentes) Criar(ctx context.Context, a *agente.Agente) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO agentes (id, empresa_id, nome, apresentacao, nome_responsavel, whatsapp_responsavel, whatsapp_transferencia, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		a.ID, a.EmpresaID, a.Nome, a.Apresentacao, a.NomeResponsavel,
		a.WhatsAppResponsavel, a.WhatsAppTransferencia, a.Status,
	); err != nil {
		return err
	}
	if err := salvarRegras(ctx, tx, a); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO canais (id, agente_id, tipo, status, identificador_externo)
		VALUES ($1, $2, 'widget', 'conectado', $3)`, uid.Novo(), a.ID, chaveWidget()); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// Recarrega timestamps gerados pelo banco.
	atualizado, err := s.BuscarPorID(ctx, a.ID)
	if err != nil {
		return err
	}
	a.CriadoEm, a.AtualizadoEm = atualizado.CriadoEm, atualizado.AtualizadoEm
	return nil
}

// Atualizar grava os dados do agente e faz upsert das regras na mesma transação.
func (s *Agentes) Atualizar(ctx context.Context, a *agente.Agente) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if _, err := tx.Exec(ctx, `
		UPDATE agentes SET
			nome = $2, apresentacao = $3, nome_responsavel = $4,
			whatsapp_responsavel = $5, whatsapp_transferencia = $6,
			atualizado_em = now()
		WHERE id = $1`,
		a.ID, a.Nome, a.Apresentacao, a.NomeResponsavel,
		a.WhatsAppResponsavel, a.WhatsAppTransferencia,
	); err != nil {
		return err
	}
	if err := salvarRegras(ctx, tx, a); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.pool.QueryRow(ctx, `SELECT atualizado_em FROM agentes WHERE id = $1`, a.ID).Scan(&a.AtualizadoEm)
}

func salvarRegras(ctx context.Context, tx pgx.Tx, a *agente.Agente) error {
	horarios := a.Regras.HorariosPorDia
	if horarios == nil {
		horarios = map[string]agente.HorarioDia{}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO agente_regras (
			id, agente_id, realiza_agendamentos, modalidades, gerencia_agenda,
			dias_funcionamento, horarios_por_dia, vende_produtos, tipos_produto, regras_limite
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (agente_id) DO UPDATE SET
			realiza_agendamentos = EXCLUDED.realiza_agendamentos,
			modalidades = EXCLUDED.modalidades,
			gerencia_agenda = EXCLUDED.gerencia_agenda,
			dias_funcionamento = EXCLUDED.dias_funcionamento,
			horarios_por_dia = EXCLUDED.horarios_por_dia,
			vende_produtos = EXCLUDED.vende_produtos,
			tipos_produto = EXCLUDED.tipos_produto,
			regras_limite = EXCLUDED.regras_limite,
			atualizado_em = now()`,
		uid.Novo(), a.ID, a.Regras.RealizaAgendamentos, naoNuloTexto(a.Regras.Modalidades),
		a.Regras.GerenciaAgenda, naoNuloInt(a.Regras.DiasFuncionamento), horarios,
		a.Regras.VendeProdutos, naoNuloTexto(a.Regras.TiposProduto), a.Regras.RegrasLimite,
	)
	return err
}

// Excluir remove o agente (regras, canais, catálogo e conversas caem em cascata).
func (s *Agentes) Excluir(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM agentes WHERE id = $1`, id)
	return err
}

// AtualizarStatus altera somente o status do agente.
func (s *Agentes) AtualizarStatus(ctx context.Context, id, status string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE agentes SET status = $2, atualizado_em = now() WHERE id = $1`, id, status)
	return err
}

// SalvarManualPDF guarda o PDF de instruções do agente.
func (s *Agentes) SalvarManualPDF(ctx context.Context, id, nome string, conteudo []byte) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE agentes SET manual_pdf = $2, manual_pdf_nome = $3, atualizado_em = now()
		WHERE id = $1`, id, conteudo, nome)
	return err
}

// RemoverManualPDF apaga o PDF de instruções do agente.
func (s *Agentes) RemoverManualPDF(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE agentes SET manual_pdf = NULL, manual_pdf_nome = '', atualizado_em = now()
		WHERE id = $1`, id)
	return err
}

// BuscarManualPDF devolve nome e conteúdo do PDF ou agente.ErrManualNaoEncontrado.
func (s *Agentes) BuscarManualPDF(ctx context.Context, id string) (string, []byte, error) {
	var nome string
	var conteudo []byte
	err := s.pool.QueryRow(ctx, `
		SELECT manual_pdf_nome, manual_pdf FROM agentes WHERE id = $1`, id,
	).Scan(&nome, &conteudo)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, agente.ErrManualNaoEncontrado
		}
		return "", nil, err
	}
	if len(conteudo) == 0 {
		return "", nil, agente.ErrManualNaoEncontrado
	}
	return nome, conteudo, nil
}

// UsuarioDoAgente devolve o id do usuário dono do agente (via empresa).
func (s *Agentes) UsuarioDoAgente(ctx context.Context, agenteID string) (string, error) {
	var usuarioID string
	err := s.pool.QueryRow(ctx, `
		SELECT e.usuario_id FROM agentes a JOIN empresas e ON e.id = a.empresa_id
		WHERE a.id = $1`, agenteID).Scan(&usuarioID)
	if err != nil {
		return "", err
	}
	return usuarioID, nil
}

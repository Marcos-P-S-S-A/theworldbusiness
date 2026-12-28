package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
)

// Tipo Assinaturas adapta o Store ao repositório de assinaturas.
type Assinaturas struct{ *Store }

var _ assinatura.Repository = (*Assinaturas)(nil)

const camposAssinatura = `id, agente_id, plano, status, inicio_em, fim_em, gateway_id, criado_em, atualizado_em`

type linhaAssinatura interface {
	Scan(dest ...any) error
}

func scanAssinatura(linha linhaAssinatura) (*assinatura.Assinatura, error) {
	a := &assinatura.Assinatura{}
	err := linha.Scan(
		&a.ID, &a.AgenteID, &a.Plano, &a.Status, &a.InicioEm, &a.FimEm,
		&a.GatewayID, &a.CriadoEm, &a.AtualizadoEm,
	)
	if err != nil {
		return nil, err
	}
	return a, nil
}

// ListarPlanos devolve os planos comerciais ordenados pela periodicidade.
func (s *Assinaturas) ListarPlanos(ctx context.Context) ([]assinatura.Plano, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT codigo, preco_centavos, periodicidade_meses
		FROM planos ORDER BY periodicidade_meses`)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()

	planos := make([]assinatura.Plano, 0)
	for linhas.Next() {
		p := assinatura.Plano{}
		if err := linhas.Scan(&p.Codigo, &p.PrecoCentavos, &p.PeriodicidadeMeses); err != nil {
			return nil, err
		}
		planos = append(planos, p)
	}
	return planos, linhas.Err()
}

// BuscarPlano procura o plano pelo código.
func (s *Assinaturas) BuscarPlano(ctx context.Context, codigo string) (*assinatura.Plano, error) {
	p := &assinatura.Plano{}
	err := s.pool.QueryRow(ctx, `
		SELECT codigo, preco_centavos, periodicidade_meses FROM planos WHERE codigo = $1`, codigo,
	).Scan(&p.Codigo, &p.PrecoCentavos, &p.PeriodicidadeMeses)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrPlanoNaoEncontrado
		}
		return nil, err
	}
	return p, nil
}

// BuscarRecentePorAgente devolve a assinatura mais recente do agente.
func (s *Assinaturas) BuscarRecentePorAgente(ctx context.Context, agenteID string) (*assinatura.Assinatura, error) {
	a, err := scanAssinatura(s.pool.QueryRow(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas
		WHERE agente_id = $1 ORDER BY criado_em DESC, id DESC LIMIT 1`, agenteID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrNaoEncontrada
		}
		return nil, err
	}
	return a, nil
}

// BuscarAtivaPorAgente devolve a assinatura ativa e vigente do agente.
func (s *Assinaturas) BuscarAtivaPorAgente(ctx context.Context, agenteID string, agora time.Time) (*assinatura.Assinatura, error) {
	a, err := scanAssinatura(s.pool.QueryRow(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas
		WHERE agente_id = $1 AND status = 'ativa'
		  AND (fim_em IS NULL OR fim_em > $2)
		ORDER BY criado_em DESC, id DESC LIMIT 1`, agenteID, agora))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrNaoEncontrada
		}
		return nil, err
	}
	return a, nil
}

// BuscarPorID devolve a assinatura pelo ID.
func (s *Assinaturas) BuscarPorID(ctx context.Context, id string) (*assinatura.Assinatura, error) {
	a, err := scanAssinatura(s.pool.QueryRow(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas WHERE id = $1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrNaoEncontrada
		}
		return nil, err
	}
	return a, nil
}

// BuscarPorGatewayID devolve a assinatura pela assinatura recorrente no gateway (cartão).
func (s *Assinaturas) BuscarPorGatewayID(ctx context.Context, gatewayID string) (*assinatura.Assinatura, error) {
	if gatewayID == "" {
		return nil, assinatura.ErrNaoEncontrada
	}
	a, err := scanAssinatura(s.pool.QueryRow(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas
		WHERE gateway_id = $1 ORDER BY criado_em DESC, id DESC LIMIT 1`, gatewayID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrNaoEncontrada
		}
		return nil, err
	}
	return a, nil
}

// ListarVencidas devolve as assinaturas ativas com fim_em <= agora.
func (s *Assinaturas) ListarVencidas(ctx context.Context, agora time.Time) ([]assinatura.Assinatura, error) {
	return s.listarPorFim(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas
		WHERE status = 'ativa' AND fim_em IS NOT NULL AND fim_em <= $1
		ORDER BY fim_em, id`, agora)
}

// ListarVencendo devolve as assinaturas ativas com agora < fim_em <= limite.
func (s *Assinaturas) ListarVencendo(ctx context.Context, agora, limite time.Time) ([]assinatura.Assinatura, error) {
	return s.listarPorFim(ctx, `
		SELECT `+camposAssinatura+` FROM assinaturas
		WHERE status = 'ativa' AND fim_em IS NOT NULL AND fim_em > $1 AND fim_em <= $2
		ORDER BY fim_em, id`, agora, limite)
}

func (s *Assinaturas) listarPorFim(ctx context.Context, consulta string, args ...any) ([]assinatura.Assinatura, error) {
	linhas, err := s.pool.Query(ctx, consulta, args...)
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

// Criar insere a assinatura.
func (s *Assinaturas) Criar(ctx context.Context, a *assinatura.Assinatura) error {
	return s.pool.QueryRow(ctx, `
		INSERT INTO assinaturas (id, agente_id, plano, status, inicio_em, fim_em, gateway_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING criado_em, atualizado_em`,
		a.ID, a.AgenteID, a.Plano, a.Status, a.InicioEm, a.FimEm, a.GatewayID,
	).Scan(&a.CriadoEm, &a.AtualizadoEm)
}

// Atualizar grava as alterações da assinatura.
func (s *Assinaturas) Atualizar(ctx context.Context, a *assinatura.Assinatura) error {
	err := s.pool.QueryRow(ctx, `
		UPDATE assinaturas SET
			plano = $2, status = $3, inicio_em = $4, fim_em = $5,
			gateway_id = $6, atualizado_em = now()
		WHERE id = $1
		RETURNING atualizado_em`,
		a.ID, a.Plano, a.Status, a.InicioEm, a.FimEm, a.GatewayID,
	).Scan(&a.AtualizadoEm)
	if err != nil && errors.Is(err, pgx.ErrNoRows) {
		return assinatura.ErrNaoEncontrada
	}
	return err
}

// ---------------------------------------------------------------------------
// Pagamentos (cobranças do gateway vinculadas à assinatura)
// ---------------------------------------------------------------------------

var _ assinatura.PagamentoRepository = (*Assinaturas)(nil)

const camposPagamento = `id, assinatura_id, gateway, gateway_id, tipo, valor_centavos, status, pago_em, payload, criado_em, atualizado_em`

func scanPagamento(linha linhaAssinatura) (*assinatura.Pagamento, error) {
	p := &assinatura.Pagamento{}
	var payload []byte
	err := linha.Scan(
		&p.ID, &p.AssinaturaID, &p.Gateway, &p.GatewayID, &p.Tipo, &p.ValorCentavos,
		&p.Status, &p.PagoEm, &payload, &p.CriadoEm, &p.AtualizadoEm,
	)
	if err != nil {
		return nil, err
	}
	if len(payload) > 0 {
		p.Payload = append([]byte(nil), payload...)
	}
	return p, nil
}

func payloadJSON(p *assinatura.Pagamento) string {
	if len(p.Payload) == 0 {
		return "{}"
	}
	return string(p.Payload)
}

// CriarPagamento insere a cobrança do gateway.
func (s *Assinaturas) CriarPagamento(ctx context.Context, p *assinatura.Pagamento) error {
	return s.pool.QueryRow(ctx, `
		INSERT INTO pagamentos (id, assinatura_id, gateway, gateway_id, tipo, valor_centavos, status, pago_em, payload)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb)
		RETURNING criado_em, atualizado_em`,
		p.ID, p.AssinaturaID, p.Gateway, p.GatewayID, p.Tipo, p.ValorCentavos, p.Status, p.PagoEm, payloadJSON(p),
	).Scan(&p.CriadoEm, &p.AtualizadoEm)
}

// AtualizarPagamento grava as alterações da cobrança (status, pago_em, payload).
func (s *Assinaturas) AtualizarPagamento(ctx context.Context, p *assinatura.Pagamento) error {
	err := s.pool.QueryRow(ctx, `
		UPDATE pagamentos SET
			gateway_id = $2, tipo = $3, valor_centavos = $4, status = $5, pago_em = $6,
			payload = $7::jsonb, atualizado_em = now()
		WHERE id = $1
		RETURNING atualizado_em`,
		p.ID, p.GatewayID, p.Tipo, p.ValorCentavos, p.Status, p.PagoEm, payloadJSON(p),
	).Scan(&p.AtualizadoEm)
	if err != nil && errors.Is(err, pgx.ErrNoRows) {
		return assinatura.ErrPagamentoNaoEncontrado
	}
	return err
}

// BuscarPagamentoPorGatewayID procura a cobrança pelo par (gateway, gateway_id).
func (s *Assinaturas) BuscarPagamentoPorGatewayID(ctx context.Context, gateway, gatewayID string) (*assinatura.Pagamento, error) {
	p, err := scanPagamento(s.pool.QueryRow(ctx, `
		SELECT `+camposPagamento+` FROM pagamentos
		WHERE gateway = $1 AND gateway_id = $2`, gateway, gatewayID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, assinatura.ErrPagamentoNaoEncontrado
		}
		return nil, err
	}
	return p, nil
}

// ListarPendentesPorAssinatura devolve as cobranças pendentes da assinatura (mais recentes primeiro).
func (s *Assinaturas) ListarPendentesPorAssinatura(ctx context.Context, assinaturaID string) ([]assinatura.Pagamento, error) {
	linhas, err := s.pool.Query(ctx, `
		SELECT `+camposPagamento+` FROM pagamentos
		WHERE assinatura_id = $1 AND status = 'pendente'
		ORDER BY criado_em DESC, id DESC`, assinaturaID)
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	lista := make([]assinatura.Pagamento, 0)
	for linhas.Next() {
		p, err := scanPagamento(linhas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *p)
	}
	return lista, linhas.Err()
}

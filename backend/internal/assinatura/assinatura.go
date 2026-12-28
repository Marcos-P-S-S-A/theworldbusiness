// Package assinatura modela os planos, a assinatura de cada agente, a cobrança
// recorrente pelo gateway (Efí Pay: PIX e cartão) e o gating de status.
package assinatura

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/pagamento"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Status possíveis de uma assinatura.
const (
	StatusPendente  = "pendente"
	StatusAtiva     = "ativa"
	StatusExpirada  = "expirada"
	StatusCancelada = "cancelada"
)

// Códigos dos planos comerciais.
const (
	PlanoMensal = "mensal"
	PlanoAnual  = "anual"
)

// Tipos de pagamento (pagamentos.tipo).
const (
	TipoPagamentoAssinatura = "assinatura"
	TipoPagamentoRenovacao  = "renovacao"
	TipoPagamentoUpgrade    = "upgrade"
)

// Origem dos eventos de webhook do gateway em webhook_eventos.origem.
const OrigemWebhookEfi = "efipay"

// Status do agente usados pelo gating (espelham agente.StatusPublicado/Suspenso).
const (
	statusAgentePublicado = "publicado"
	statusAgenteSuspenso  = "suspenso"
)

const (
	diasAntecedenciaRenovacao = 3
	expiracaoPixPadrao        = time.Hour
	limiteTokenPagamento      = 300
)

// Erros de repositório do pacote assinatura.
var (
	ErrPlanoNaoEncontrado     = errors.New("assinatura: plano nao encontrado")
	ErrNaoEncontrada          = errors.New("assinatura: nao encontrada")
	ErrPagamentoNaoEncontrado = errors.New("assinatura: pagamento nao encontrado")
)

// Plano é um dos planos comerciais do TheWorldBusiness.
type Plano struct {
	Codigo             string `json:"codigo"`
	PrecoCentavos      int64  `json:"preco_centavos"`
	PeriodicidadeMeses int    `json:"periodicidade_meses"`
}

// Assinatura vincula um agente a um plano e a um ciclo de cobrança.
type Assinatura struct {
	ID           string     `json:"id"`
	AgenteID     string     `json:"agente_id"`
	Plano        string     `json:"plano"`
	Status       string     `json:"status"`
	InicioEm     *time.Time `json:"inicio_em,omitempty"`
	FimEm        *time.Time `json:"fim_em,omitempty"`
	GatewayID    string     `json:"gateway_id,omitempty"`
	CriadoEm     time.Time  `json:"criado_em"`
	AtualizadoEm time.Time  `json:"atualizado_em"`
	// PagamentoPendente é preenchido na consulta (não é coluna): cobrança PIX
	// aguardando pagamento (copia-e-cola) ou cartão aguardando confirmação.
	PagamentoPendente *Pagamento `json:"pagamento_pendente,omitempty"`
}

// Pagamento é uma cobrança do gateway vinculada a uma assinatura.
type Pagamento struct {
	ID            string          `json:"id"`
	AssinaturaID  string          `json:"assinatura_id"`
	Gateway       string          `json:"gateway"`
	GatewayID     string          `json:"gateway_id"`
	Tipo          string          `json:"tipo"`
	ValorCentavos int64           `json:"valor_centavos"`
	Status        string          `json:"status"`
	PagoEm        *time.Time      `json:"pago_em,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
	CriadoEm      time.Time       `json:"criado_em"`
	AtualizadoEm  time.Time       `json:"atualizado_em"`
}

// payloadPagamento é o JSON guardado em pagamentos.payload.
type payloadPagamento struct {
	FormaPagamento      string     `json:"forma_pagamento,omitempty"`
	Plano               string     `json:"plano,omitempty"`
	CreditoCentavos     int64      `json:"credito_centavos,omitempty"`
	TxID                string     `json:"txid,omitempty"`
	CopiaECola          string     `json:"copia_e_cola,omitempty"`
	ExpiraEm            *time.Time `json:"expira_em,omitempty"`
	AssinaturaGatewayID string     `json:"assinatura_gateway_id,omitempty"`
	Motivo              string     `json:"motivo,omitempty"`
}

func (p *Pagamento) payload() payloadPagamento {
	var dados payloadPagamento
	if p != nil && len(p.Payload) > 0 {
		_ = json.Unmarshal(p.Payload, &dados)
	}
	return dados
}

func marshalPayload(p payloadPagamento) json.RawMessage {
	dados, _ := json.Marshal(p)
	return dados
}

// Repository persiste planos e assinaturas.
type Repository interface {
	ListarPlanos(ctx context.Context) ([]Plano, error)
	BuscarPlano(ctx context.Context, codigo string) (*Plano, error)
	BuscarRecentePorAgente(ctx context.Context, agenteID string) (*Assinatura, error)
	BuscarAtivaPorAgente(ctx context.Context, agenteID string, agora time.Time) (*Assinatura, error)
	BuscarPorID(ctx context.Context, id string) (*Assinatura, error)
	// BuscarPorGatewayID procura assinatura pela assinatura recorrente no gateway (cartão).
	BuscarPorGatewayID(ctx context.Context, gatewayID string) (*Assinatura, error)
	// ListarVencidas devolve assinaturas ativas com fim_em <= agora.
	ListarVencidas(ctx context.Context, agora time.Time) ([]Assinatura, error)
	// ListarVencendo devolve assinaturas ativas com agora < fim_em <= limite.
	ListarVencendo(ctx context.Context, agora, limite time.Time) ([]Assinatura, error)
	Criar(ctx context.Context, a *Assinatura) error
	Atualizar(ctx context.Context, a *Assinatura) error
}

// PagamentoRepository persiste as cobranças do gateway.
type PagamentoRepository interface {
	CriarPagamento(ctx context.Context, p *Pagamento) error
	AtualizarPagamento(ctx context.Context, p *Pagamento) error
	BuscarPagamentoPorGatewayID(ctx context.Context, gateway, gatewayID string) (*Pagamento, error)
	// ListarPendentesPorAssinatura devolve pagamentos com status pendente (mais recentes primeiro).
	ListarPendentesPorAssinatura(ctx context.Context, assinaturaID string) ([]Pagamento, error)
}

// EventoRepository persiste os eventos de webhook para idempotência.
type EventoRepository interface {
	RegistrarEvento(ctx context.Context, origem, chave string, payload []byte) (id string, novo bool, err error)
	MarcarProcessado(ctx context.Context, id string) error
	RemoverEvento(ctx context.Context, id string) error
}

// AgenteResumo são os dados do agente usados pelo gating.
type AgenteResumo struct {
	ID     string
	Status string
}

// Dependencias reúne o que o serviço de assinaturas usa.
type Dependencias struct {
	Repo       Repository
	Pagamentos PagamentoRepository
	Eventos    EventoRepository
	Gateway    pagamento.Gateway
	// ObterAgente valida a posse (usuário + agente) e devolve o resumo do agente.
	ObterAgente func(ctx context.Context, usuarioID, agenteID string) (*AgenteResumo, error)
	// ObterAgentePorID busca o agente sem checar posse (webhook, renovação, gating).
	ObterAgentePorID func(ctx context.Context, agenteID string) (*AgenteResumo, error)
	// DefinirStatusAgente altera o status do agente (suspenso/publicado/rascunho).
	DefinirStatusAgente func(ctx context.Context, agenteID, status string) error
	// AvisarAssinatura é chamado (best-effort) quando um pagamento confirma a assinatura (ex.: push).
	AvisarAssinatura func(ctx context.Context, agenteID string, a *Assinatura)
	WebhookToken     string
	Logger           *slog.Logger
	Agora            func() time.Time
}

// Service expõe a consulta de planos/assinaturas, o gating, a cobrança recorrente
// (Efí Pay), o webhook de pagamentos e a manutenção periódica.
type Service struct {
	repo                Repository
	pagamentos          PagamentoRepository
	eventos             EventoRepository
	gateway             pagamento.Gateway
	obterAgente         func(ctx context.Context, usuarioID, agenteID string) (*AgenteResumo, error)
	obterAgentePorID    func(ctx context.Context, agenteID string) (*AgenteResumo, error)
	definirStatusAgente func(ctx context.Context, agenteID, status string) error
	webhookToken        string
	logger              *slog.Logger
	agora               func() time.Time
	avisarAssinatura    func(ctx context.Context, agenteID string, a *Assinatura)
}

// Novo cria o serviço de assinaturas.
func Novo(d Dependencias) *Service {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	agora := d.Agora
	if agora == nil {
		agora = time.Now
	}
	return &Service{
		repo:                d.Repo,
		pagamentos:          d.Pagamentos,
		eventos:             d.Eventos,
		gateway:             d.Gateway,
		obterAgente:         d.ObterAgente,
		obterAgentePorID:    d.ObterAgentePorID,
		definirStatusAgente: d.DefinirStatusAgente,
		webhookToken:        strings.TrimSpace(d.WebhookToken),
		logger:              logger,
		agora:               agora,
		avisarAssinatura:    d.AvisarAssinatura,
	}
}

func erroPagamentoNaoConfigurado() *apperr.Error {
	return apperr.Novo(http.StatusServiceUnavailable, "pagamento_nao_configurado", "Pagamento online (Efí Pay) não configurado.")
}

// ListarPlanos devolve os planos cadastrados.
func (s *Service) ListarPlanos(ctx context.Context) ([]Plano, error) {
	planos, err := s.repo.ListarPlanos(ctx)
	if err != nil {
		return nil, err
	}
	if planos == nil {
		planos = []Plano{}
	}
	return planos, nil
}

// ConsultarDoAgente devolve a assinatura mais recente do agente, com o eventual
// pagamento pendente (ex.: PIX aguardando pagamento) já carregado.
func (s *Service) ConsultarDoAgente(ctx context.Context, agenteID string) (*Assinatura, error) {
	assinatura, err := s.repo.BuscarRecentePorAgente(ctx, agenteID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return nil, apperr.NaoEncontrado("assinatura_nao_encontrada", "Este agente ainda não possui assinatura.")
		}
		return nil, err
	}
	if s.pagamentos != nil {
		agora := s.agora()
		if pendentes, err := s.pagamentos.ListarPendentesPorAssinatura(ctx, assinatura.ID); err == nil {
			for i := range pendentes {
				p := &pendentes[i]
				dados := p.payload()
				if dados.FormaPagamento == pagamento.FormaPix && dados.ExpiraEm != nil && !dados.ExpiraEm.After(agora) {
					continue
				}
				assinatura.PagamentoPendente = p
				break
			}
		}
	}
	return assinatura, nil
}

// TemAtiva informa se o agente tem assinatura ativa e dentro do prazo.
func (s *Service) TemAtiva(ctx context.Context, agenteID string) (bool, error) {
	_, err := s.repo.BuscarAtivaPorAgente(ctx, agenteID, s.agora())
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// EntradaIniciar é o corpo de POST /v1/agentes/{id}/assinatura.
type EntradaIniciar struct {
	Plano          string             `json:"plano"`
	FormaPagamento string             `json:"forma_pagamento"`
	PaymentToken   string             `json:"payment_token,omitempty"`
	Cliente        pagamento.Cliente  `json:"cliente,omitempty"`
	Endereco       pagamento.Endereco `json:"endereco,omitempty"`
}

// PixCobranca é o PIX copia-e-cola devolvido ao cliente para pagamento.
type PixCobranca struct {
	TxID       string     `json:"txid"`
	CopiaECola string     `json:"copia_e_cola"`
	ExpiraEm   *time.Time `json:"expira_em,omitempty"`
}

// ResultadoIniciar é o retorno de POST /v1/agentes/{id}/assinatura.
type ResultadoIniciar struct {
	Assinatura *Assinatura  `json:"assinatura"`
	Pagamento  *Pagamento   `json:"pagamento"`
	Pix        *PixCobranca `json:"pix,omitempty"`
}

// Iniciar contrata uma assinatura (PIX ou cartão recorrente) ou faz upgrade do plano
// (mensal → anual) com crédito proporcional pelo tempo já pago.
func (s *Service) Iniciar(ctx context.Context, usuarioID, agenteID string, entrada EntradaIniciar) (*ResultadoIniciar, error) {
	if s == nil || s.repo == nil || s.pagamentos == nil || s.gateway == nil || !s.gateway.Configurado() || s.obterAgente == nil {
		return nil, erroPagamentoNaoConfigurado()
	}
	if _, err := s.obterAgente(ctx, usuarioID, agenteID); err != nil {
		return nil, err
	}

	campos := map[string]string{}
	entrada.Plano = strings.ToLower(strings.TrimSpace(entrada.Plano))
	entrada.FormaPagamento = strings.ToLower(strings.TrimSpace(entrada.FormaPagamento))
	forma := entrada.FormaPagamento

	var plano *Plano
	if entrada.Plano == "" {
		campos["plano"] = "Informe o plano (mensal ou anual)."
	} else {
		encontrado, err := s.repo.BuscarPlano(ctx, entrada.Plano)
		if err != nil {
			if errors.Is(err, ErrPlanoNaoEncontrado) {
				campos["plano"] = "Plano inválido (use mensal ou anual)."
			} else {
				return nil, err
			}
		} else {
			plano = encontrado
		}
	}
	if forma != pagamento.FormaPix && forma != pagamento.FormaCartao {
		campos["forma_pagamento"] = "Forma de pagamento inválida (use pix ou cartao)."
	}

	cartao := pagamento.CartaoTokenizado{}
	if forma == pagamento.FormaCartao {
		entrada.PaymentToken = strings.TrimSpace(entrada.PaymentToken)
		switch {
		case entrada.PaymentToken == "":
			campos["payment_token"] = "Informe o payment_token gerado pela biblioteca da Efí."
		case len(entrada.PaymentToken) > limiteTokenPagamento:
			campos["payment_token"] = "payment_token inválido."
		}
		cliente := pagamento.Cliente{
			Nome:       strings.TrimSpace(entrada.Cliente.Nome),
			CPF:        apenasDigitos(entrada.Cliente.CPF),
			Email:      strings.ToLower(strings.TrimSpace(entrada.Cliente.Email)),
			Telefone:   apenasDigitos(entrada.Cliente.Telefone),
			Nascimento: strings.TrimSpace(entrada.Cliente.Nascimento),
		}
		if cliente.Nome == "" {
			campos["cliente.nome"] = "Informe o nome do pagador."
		}
		if len(cliente.CPF) != 11 {
			campos["cliente.cpf"] = "Informe um CPF com 11 dígitos."
		}
		if !emailPareceValido(cliente.Email) {
			campos["cliente.email"] = "Informe um e-mail válido."
		}
		if len(cliente.Telefone) < 10 || len(cliente.Telefone) > 13 {
			campos["cliente.telefone"] = "Informe um telefone com DDD."
		}
		if _, err := time.Parse("2006-01-02", cliente.Nascimento); err != nil {
			campos["cliente.nascimento"] = "Informe a data de nascimento (AAAA-MM-DD)."
		}
		endereco := pagamento.Endereco{
			Rua:    strings.TrimSpace(entrada.Endereco.Rua),
			Numero: strings.TrimSpace(entrada.Endereco.Numero),
			Bairro: strings.TrimSpace(entrada.Endereco.Bairro),
			CEP:    apenasDigitos(entrada.Endereco.CEP),
			Cidade: strings.TrimSpace(entrada.Endereco.Cidade),
			Estado: strings.ToUpper(strings.TrimSpace(entrada.Endereco.Estado)),
		}
		if endereco.Preenchido() {
			if endereco.Rua == "" {
				campos["endereco.rua"] = "Informe a rua."
			}
			if endereco.Numero == "" {
				campos["endereco.numero"] = "Informe o número."
			}
			if endereco.Bairro == "" {
				campos["endereco.bairro"] = "Informe o bairro."
			}
			if len(endereco.CEP) != 8 {
				campos["endereco.cep"] = "Informe um CEP com 8 dígitos."
			}
			if endereco.Cidade == "" {
				campos["endereco.cidade"] = "Informe a cidade."
			}
			if len(endereco.Estado) != 2 {
				campos["endereco.estado"] = "Informe a UF (2 letras)."
			}
		}
		cartao = pagamento.CartaoTokenizado{PaymentToken: entrada.PaymentToken, Cliente: cliente, Endereco: endereco}
	}
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}

	agora := s.agora()
	tipo := TipoPagamentoAssinatura
	criarAssinatura := false
	var alvo *Assinatura
	var credito int64

	ativa, err := s.repo.BuscarAtivaPorAgente(ctx, agenteID, agora)
	switch {
	case err == nil && ativa != nil:
		if ativa.Plano == plano.Codigo {
			return nil, apperr.Conflito("assinatura_ja_ativa", "Já existe uma assinatura ativa deste plano para o agente.")
		}
		if !(ativa.Plano == PlanoMensal && plano.Codigo == PlanoAnual) {
			return nil, apperr.Conflito("plano_nao_suportado", "A troca desse plano não é suportada; cancele a assinatura e contrate o novo plano.")
		}
		tipo = TipoPagamentoUpgrade
		alvo = ativa
		if existente := s.pendenteValido(ctx, alvo.ID, tipo, plano.Codigo, forma, agora); existente != nil {
			return s.resultadoDePagamento(existente, alvo), nil
		}
		credito = s.creditoProporcional(ctx, ativa, agora)
	case err != nil && !errors.Is(err, ErrNaoEncontrada):
		return nil, err
	default:
		recente, errRec := s.repo.BuscarRecentePorAgente(ctx, agenteID)
		switch {
		case errRec == nil && recente != nil && recente.Status == StatusPendente:
			alvo = recente
			if existente := s.pendenteValido(ctx, alvo.ID, tipo, plano.Codigo, forma, agora); existente != nil {
				return s.resultadoDePagamento(existente, alvo), nil
			}
			if recente.Plano != plano.Codigo {
				recente.Plano = plano.Codigo
				if err := s.repo.Atualizar(ctx, recente); err != nil {
					return nil, err
				}
			}
		case errRec != nil && !errors.Is(errRec, ErrNaoEncontrada):
			return nil, errRec
		default:
			alvo = &Assinatura{ID: uid.Novo(), AgenteID: agenteID, Plano: plano.Codigo, Status: StatusPendente}
			criarAssinatura = true
		}
	}

	valor := plano.PrecoCentavos - credito
	if valor < 1 {
		valor = 1
	}
	if err := s.descartarPendentes(ctx, alvo.ID); err != nil {
		return nil, err
	}

	payload := payloadPagamento{FormaPagamento: forma, Plano: plano.Codigo, CreditoCentavos: credito}
	var gatewayID string
	pago := false
	switch forma {
	case pagamento.FormaPix:
		txid := strings.ReplaceAll(uid.Novo(), "-", "")
		descricao := "TheWorldBusiness - plano " + plano.Codigo
		if tipo == TipoPagamentoUpgrade {
			descricao = "TheWorldBusiness - upgrade para o plano " + plano.Codigo
		}
		criada, err := s.gateway.CriarCobrancaPix(ctx, pagamento.CobrancaPix{
			TxID: txid, ValorCentavos: valor, Descricao: descricao, Expiracao: expiracaoPixPadrao,
		})
		if err != nil {
			s.logger.Warn("efi: criacao de cobranca pix falhou", "agente_id", agenteID, "err", err)
			return nil, apperr.Novo(http.StatusBadGateway, "pagamento_gateway_falhou", "Não foi possível gerar a cobrança PIX. Tente novamente.")
		}
		gatewayID = criada.TxID
		payload.TxID = criada.TxID
		payload.CopiaECola = criada.CopiaECola
		payload.ExpiraEm = criada.ExpiraEm
	case pagamento.FormaCartao:
		criada, err := s.gateway.CriarAssinaturaCartao(ctx, pagamento.AssinaturaCartao{
			Nome:           "TheWorldBusiness " + plano.Codigo,
			ValorCentavos:  valor,
			IntervaloMeses: plano.PeriodicidadeMeses,
			Repeticoes:     repeticoesCartao(plano),
			CustomID:       alvo.ID,
			Cartao:         cartao,
		})
		if err != nil {
			s.logger.Warn("efi: criacao de assinatura no cartao falhou", "agente_id", agenteID, "err", err)
			return nil, apperr.Novo(http.StatusBadGateway, "pagamento_gateway_falhou", "Não foi possível criar a assinatura no cartão. Verifique os dados e tente novamente.")
		}
		gatewayID = criada.CobrancaID
		if gatewayID == "" {
			gatewayID = "sub:" + criada.AssinaturaID
		}
		payload.AssinaturaGatewayID = criada.AssinaturaID
		pago = criada.Pago
	}

	if criarAssinatura {
		alvo.GatewayID = ""
		if forma == pagamento.FormaCartao {
			alvo.GatewayID = payload.AssinaturaGatewayID
		}
		if err := s.repo.Criar(ctx, alvo); err != nil {
			return nil, err
		}
	} else if !tipoEhUpgrade(tipo) && forma == pagamento.FormaCartao && payload.AssinaturaGatewayID != "" {
		// assinatura pendente reaproveitada: guarda o id da assinatura no gateway.
		alvo.GatewayID = payload.AssinaturaGatewayID
		if err := s.repo.Atualizar(ctx, alvo); err != nil {
			return nil, err
		}
	}

	novoPag := &Pagamento{
		ID:            uid.Novo(),
		AssinaturaID:  alvo.ID,
		Gateway:       pagamento.GatewayEfi,
		GatewayID:     gatewayID,
		Tipo:          tipo,
		ValorCentavos: valor,
		Status:        pagamento.StatusPendente,
		Payload:       marshalPayload(payload),
	}
	if pago {
		novoPag.Status = pagamento.StatusPago
		novoPag.PagoEm = &agora
	}
	if err := s.pagamentos.CriarPagamento(ctx, novoPag); err != nil {
		// cartão: não deixa uma assinatura cobrando no gateway sem registro local.
		if forma == pagamento.FormaCartao && payload.AssinaturaGatewayID != "" {
			_ = s.gateway.CancelarAssinaturaCartao(ctx, payload.AssinaturaGatewayID)
		}
		return nil, err
	}
	if pago {
		if err := s.aplicarPagamentoPago(ctx, alvo, novoPag, plano, agora); err != nil {
			return nil, err
		}
	}

	alvo.PagamentoPendente = nil
	resultado := &ResultadoIniciar{Assinatura: alvo, Pagamento: novoPag}
	if forma == pagamento.FormaPix && !pago {
		resultado.Pix = &PixCobranca{TxID: payload.TxID, CopiaECola: payload.CopiaECola, ExpiraEm: payload.ExpiraEm}
	}
	return resultado, nil
}

func tipoEhUpgrade(tipo string) bool { return tipo == TipoPagamentoUpgrade }

// resultadoDePagamento monta o retorno de Iniciar quando já existe cobrança pendente válida.
func (s *Service) resultadoDePagamento(p *Pagamento, a *Assinatura) *ResultadoIniciar {
	dados := p.payload()
	resultado := &ResultadoIniciar{Assinatura: a, Pagamento: p}
	if dados.FormaPagamento == pagamento.FormaPix && p.Status == pagamento.StatusPendente {
		resultado.Pix = &PixCobranca{TxID: dados.TxID, CopiaECola: dados.CopiaECola, ExpiraEm: dados.ExpiraEm}
	}
	return resultado
}

// pendenteValido procura um pagamento pendente do mesmo tipo/plano/forma ainda válido.
func (s *Service) pendenteValido(ctx context.Context, assinaturaID, tipo, plano, forma string, agora time.Time) *Pagamento {
	pendentes, err := s.pagamentos.ListarPendentesPorAssinatura(ctx, assinaturaID)
	if err != nil {
		return nil
	}
	for i := range pendentes {
		p := &pendentes[i]
		if p.Tipo != tipo {
			continue
		}
		dados := p.payload()
		if dados.Plano != "" && dados.Plano != plano {
			continue
		}
		if dados.FormaPagamento != forma {
			continue
		}
		if forma == pagamento.FormaPix && dados.ExpiraEm != nil && !dados.ExpiraEm.After(agora) {
			continue
		}
		return p
	}
	return nil
}

// descartarPendentes marca como falhou as cobranças pendentes substituídas por uma nova.
func (s *Service) descartarPendentes(ctx context.Context, assinaturaID string) error {
	pendentes, err := s.pagamentos.ListarPendentesPorAssinatura(ctx, assinaturaID)
	if err != nil {
		return err
	}
	for i := range pendentes {
		p := &pendentes[i]
		dados := p.payload()
		dados.Motivo = "substituido_por_nova_cobranca"
		p.Payload = marshalPayload(dados)
		p.Status = pagamento.StatusFalhou
		if err := s.pagamentos.AtualizarPagamento(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// creditoProporcional calcula o valor do tempo restante já pago na assinatura ativa.
func (s *Service) creditoProporcional(ctx context.Context, a *Assinatura, agora time.Time) int64 {
	if a.FimEm == nil || !a.FimEm.After(agora) {
		return 0
	}
	plano, err := s.repo.BuscarPlano(ctx, a.Plano)
	if err != nil || plano.PrecoCentavos <= 0 || plano.PeriodicidadeMeses <= 0 {
		return 0
	}
	inicioCiclo := a.FimEm.AddDate(0, -plano.PeriodicidadeMeses, 0)
	if a.InicioEm != nil && a.InicioEm.After(inicioCiclo) {
		inicioCiclo = *a.InicioEm
	}
	total := a.FimEm.Sub(inicioCiclo)
	if total <= 0 {
		return 0
	}
	restante := a.FimEm.Sub(agora)
	if restante >= total {
		return plano.PrecoCentavos
	}
	if restante <= 0 {
		return 0
	}
	credito := (plano.PrecoCentavos*restante.Milliseconds() + total.Milliseconds()/2) / total.Milliseconds()
	if credito > plano.PrecoCentavos {
		credito = plano.PrecoCentavos
	}
	if credito < 0 {
		credito = 0
	}
	return credito
}

// aplicarPagamentoPago ativa/renova a assinatura (ou aplica o upgrade) após a
// confirmação do pagamento e regulariza o agente que estava suspenso pelo gating.
func (s *Service) aplicarPagamentoPago(ctx context.Context, a *Assinatura, p *Pagamento, plano *Plano, agora time.Time) error {
	dados := p.payload()
	planoCodigo := dados.Plano
	if planoCodigo == "" {
		planoCodigo = a.Plano
	}
	if plano == nil || plano.Codigo != planoCodigo {
		encontrado, err := s.repo.BuscarPlano(ctx, planoCodigo)
		if err != nil {
			return err
		}
		plano = encontrado
	}
	pagoEm := agora
	if p.PagoEm != nil {
		pagoEm = *p.PagoEm
	}
	antigoGateway := a.GatewayID
	novoGateway := a.GatewayID
	if dados.FormaPagamento == pagamento.FormaCartao && dados.AssinaturaGatewayID != "" {
		novoGateway = dados.AssinaturaGatewayID
	}
	if p.Tipo == TipoPagamentoUpgrade {
		a.Plano = plano.Codigo
		a.InicioEm = &pagoEm
		fim := pagoEm.AddDate(0, plano.PeriodicidadeMeses, 0)
		a.FimEm = &fim
		a.GatewayID = novoGateway
	} else {
		if a.InicioEm == nil {
			a.InicioEm = &pagoEm
		}
		base := pagoEm
		if a.FimEm != nil && a.FimEm.After(pagoEm) {
			base = *a.FimEm
		}
		fim := base.AddDate(0, plano.PeriodicidadeMeses, 0)
		a.FimEm = &fim
		a.GatewayID = novoGateway
	}
	a.Status = StatusAtiva
	if err := s.repo.Atualizar(ctx, a); err != nil {
		return err
	}
	if p.Tipo == TipoPagamentoUpgrade && dados.FormaPagamento == pagamento.FormaCartao &&
		antigoGateway != "" && antigoGateway != novoGateway && s.gateway != nil && s.gateway.Configurado() {
		if err := s.gateway.CancelarAssinaturaCartao(ctx, antigoGateway); err != nil {
			s.logger.Warn("efi: cancelar assinatura antiga apos upgrade falhou", "assinatura_id", a.ID, "err", err)
		}
	}
	// Pagamento confirmado regulariza o agente que o gating havia suspenso.
	s.mudarStatusAgente(ctx, a.AgenteID, statusAgentePublicado, statusAgenteSuspenso)
	if s.avisarAssinatura != nil {
		s.avisarAssinatura(ctx, a.AgenteID, a)
	}
	return nil
}

// Cancelar cancela a assinatura do agente do usuário, encerra a recorrência no
// gateway (quando houver), invalida cobranças pendentes e suspende o agente publicado.
func (s *Service) Cancelar(ctx context.Context, usuarioID, assinaturaID string) (*Assinatura, error) {
	if s == nil || s.repo == nil || s.obterAgente == nil {
		return nil, apperr.Novo(http.StatusServiceUnavailable, "servico_indisponivel", "Serviço de assinatura indisponível.")
	}
	a, err := s.repo.BuscarPorID(ctx, assinaturaID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return nil, apperr.NaoEncontrado("assinatura_nao_encontrada", "Assinatura não encontrada.")
		}
		return nil, err
	}
	if _, err := s.obterAgente(ctx, usuarioID, a.AgenteID); err != nil {
		var erroApp *apperr.Error
		if errors.As(err, &erroApp) && erroApp.Status == http.StatusNotFound {
			return nil, apperr.NaoEncontrado("assinatura_nao_encontrada", "Assinatura não encontrada.")
		}
		return nil, err
	}
	if a.Status != StatusAtiva && a.Status != StatusPendente {
		return nil, apperr.Conflito("assinatura_nao_cancelavel", "Esta assinatura não pode ser cancelada (status atual: "+a.Status+").")
	}
	if a.GatewayID != "" && s.gateway != nil && s.gateway.Configurado() {
		if err := s.gateway.CancelarAssinaturaCartao(ctx, a.GatewayID); err != nil {
			s.logger.Warn("efi: cancelar assinatura no gateway falhou", "assinatura_id", a.ID, "err", err)
		}
	}
	if s.pagamentos != nil {
		pendentes, err := s.pagamentos.ListarPendentesPorAssinatura(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		for i := range pendentes {
			p := &pendentes[i]
			dados := p.payload()
			dados.Motivo = "assinatura_cancelada"
			p.Payload = marshalPayload(dados)
			p.Status = pagamento.StatusFalhou
			if err := s.pagamentos.AtualizarPagamento(ctx, p); err != nil {
				return nil, err
			}
		}
	}
	a.Status = StatusCancelada
	if err := s.repo.Atualizar(ctx, a); err != nil {
		return nil, err
	}
	s.mudarStatusAgente(ctx, a.AgenteID, statusAgenteSuspenso, statusAgentePublicado)
	return a, nil
}

// ResultadoWebhook resume o processamento de um POST do webhook da Efí.
type ResultadoWebhook struct {
	Recebidos   int `json:"recebidos"`
	Processados int `json:"processados"`
	Duplicados  int `json:"duplicados"`
	Ignorados   int `json:"ignorados"`
}

// ProcessarWebhook recebe a notificação da Efí (POST /webhooks/efipay?token=...),
// valida o token, deduplica eventos em webhook_eventos (origem "efipay") e consulta
// o gateway para confirmar pagamentos/assinaturas com segurança.
func (s *Service) ProcessarWebhook(ctx context.Context, corpo []byte, form url.Values, tokenRecebido string) (*ResultadoWebhook, error) {
	if s == nil || s.gateway == nil || !s.gateway.Configurado() || s.eventos == nil || s.pagamentos == nil {
		return nil, erroPagamentoNaoConfigurado()
	}
	informado := strings.TrimSpace(tokenRecebido)
	if s.webhookToken == "" || subtle.ConstantTimeCompare([]byte(informado), []byte(s.webhookToken)) != 1 {
		return nil, apperr.Novo(http.StatusForbidden, "webhook_invalido", "Token do webhook inválido.")
	}
	webhook, err := pagamento.InterpretarWebhook(corpo, form)
	if err != nil {
		return nil, apperr.BadRequest("payload_invalido", "Payload do webhook inválido.")
	}
	payloadEvento := corpo
	if !json.Valid(payloadEvento) {
		payloadEvento, _ = json.Marshal(map[string]string{"corpo": string(corpo)})
	}
	agora := s.agora()
	resultado := &ResultadoWebhook{}

	if webhook.Notificacao != "" {
		resultado.Recebidos = 1
		idEvento, novo, err := s.eventos.RegistrarEvento(ctx, OrigemWebhookEfi, "notif:"+webhook.Notificacao, payloadEvento)
		if err != nil {
			return nil, err
		}
		if !novo {
			resultado.Duplicados = 1
			return resultado, nil
		}
		notificacao, err := s.gateway.ConsultarNotificacao(ctx, webhook.Notificacao)
		if err != nil {
			_ = s.eventos.RemoverEvento(ctx, idEvento)
			s.logger.Warn("efi: consultar notificacao falhou", "err", err)
			return nil, apperr.Novo(http.StatusBadGateway, "pagamento_gateway_falhou", "Não foi possível consultar a notificação no gateway.")
		}
		for _, evento := range notificacao.Eventos {
			processado, err := s.processarEventoNotificacao(ctx, evento, agora)
			if err != nil {
				_ = s.eventos.RemoverEvento(ctx, idEvento)
				return nil, err
			}
			if processado {
				resultado.Processados++
			} else {
				resultado.Ignorados++
			}
		}
		if resultado.Processados > 0 {
			if err := s.eventos.MarcarProcessado(ctx, idEvento); err != nil {
				return nil, err
			}
		} else if err := s.eventos.RemoverEvento(ctx, idEvento); err != nil {
			// Nada foi alterado (ex.: notificação ainda sem pagamento): libera a chave para
			// que uma entrega posterior, já com o pagamento confirmado, possa ser processada.
			return nil, err
		}
		return resultado, nil
	}

	resultado.Recebidos = len(webhook.TxIDs)
	for _, txid := range webhook.TxIDs {
		idEvento, novo, err := s.eventos.RegistrarEvento(ctx, OrigemWebhookEfi, "pix:"+txid, payloadEvento)
		if err != nil {
			return nil, err
		}
		if !novo {
			resultado.Duplicados++
			continue
		}
		processado, err := s.processarEventoPix(ctx, txid, agora)
		if err != nil {
			_ = s.eventos.RemoverEvento(ctx, idEvento)
			return nil, err
		}
		if processado {
			if err := s.eventos.MarcarProcessado(ctx, idEvento); err != nil {
				return nil, err
			}
			resultado.Processados++
			continue
		}
		// PIX ainda não pago (ou desconhecido): não fixa a chave, para que o aviso
		// posterior de pagamento do mesmo txid seja processado.
		if err := s.eventos.RemoverEvento(ctx, idEvento); err != nil {
			return nil, err
		}
		resultado.Ignorados++
	}
	return resultado, nil
}

func (s *Service) processarEventoPix(ctx context.Context, txid string, agora time.Time) (bool, error) {
	status, err := s.gateway.ConsultarCobrancaPix(ctx, txid)
	if err != nil {
		s.logger.Warn("efi: consultar cobranca pix falhou", "txid", txid, "err", err)
		return false, fmt.Errorf("assinatura: consultar cobranca pix %s: %w", txid, err)
	}
	if !status.Pago {
		return false, nil
	}
	alvoTx := status.TxID
	if alvoTx == "" {
		alvoTx = txid
	}
	pag, err := s.pagamentos.BuscarPagamentoPorGatewayID(ctx, pagamento.GatewayEfi, alvoTx)
	if err != nil {
		if errors.Is(err, ErrPagamentoNaoEncontrado) {
			s.logger.Warn("efi: pix pago sem pagamento local", "txid", alvoTx)
			return false, nil
		}
		return false, err
	}
	if pag.Status != pagamento.StatusPendente {
		return false, nil
	}
	pagoEm := agora
	if status.PagoEm != nil {
		pagoEm = *status.PagoEm
	}
	pag.Status = pagamento.StatusPago
	pag.PagoEm = &pagoEm
	if err := s.pagamentos.AtualizarPagamento(ctx, pag); err != nil {
		return false, err
	}
	a, err := s.repo.BuscarPorID(ctx, pag.AssinaturaID)
	if err != nil {
		return false, err
	}
	if err := s.aplicarPagamentoPago(ctx, a, pag, nil, agora); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) processarEventoNotificacao(ctx context.Context, ev pagamento.EventoNotificacao, agora time.Time) (bool, error) {
	if ev.Tipo == "subscription" {
		return s.processarEventoAssinaturaGateway(ctx, ev)
	}
	if ev.CobrancaID == "" {
		return false, nil
	}
	pag, err := s.pagamentos.BuscarPagamentoPorGatewayID(ctx, pagamento.GatewayEfi, ev.CobrancaID)
	if err == nil {
		return s.processarStatusPagamento(ctx, pag, ev.Status, agora)
	}
	if !errors.Is(err, ErrPagamentoNaoEncontrado) {
		return false, err
	}
	if ev.AssinaturaID != "" && ev.Status == "paid" {
		return s.processarRenovacaoCartao(ctx, ev, agora)
	}
	return false, nil
}

func (s *Service) processarStatusPagamento(ctx context.Context, pag *Pagamento, status string, agora time.Time) (bool, error) {
	if pag.Status != pagamento.StatusPendente {
		return false, nil
	}
	switch status {
	case "paid", "approved", "settled":
		pagoEm := agora
		pag.Status = pagamento.StatusPago
		pag.PagoEm = &pagoEm
		if err := s.pagamentos.AtualizarPagamento(ctx, pag); err != nil {
			return false, err
		}
		a, err := s.repo.BuscarPorID(ctx, pag.AssinaturaID)
		if err != nil {
			return false, err
		}
		if err := s.aplicarPagamentoPago(ctx, a, pag, nil, agora); err != nil {
			return false, err
		}
		return true, nil
	case "unpaid", "canceled", "cancelled", "refunded", "contested", "expired":
		if status == "refunded" || status == "contested" {
			pag.Status = pagamento.StatusEstornado
		} else {
			pag.Status = pagamento.StatusFalhou
		}
		dados := pag.payload()
		dados.Motivo = "gateway:" + status
		pag.Payload = marshalPayload(dados)
		if err := s.pagamentos.AtualizarPagamento(ctx, pag); err != nil {
			return false, err
		}
		return true, nil
	default:
		return false, nil
	}
}

// processarRenovacaoCartao trata uma cobrança de renovação gerada pela própria Efí
// (a assinatura recorrente no cartão é cobrada pelo gateway, sem pagamento local prévio).
func (s *Service) processarRenovacaoCartao(ctx context.Context, ev pagamento.EventoNotificacao, agora time.Time) (bool, error) {
	a, err := s.repo.BuscarPorGatewayID(ctx, ev.AssinaturaID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return false, nil
		}
		return false, err
	}
	if a.Status == StatusCancelada {
		return false, nil
	}
	plano, err := s.repo.BuscarPlano(ctx, a.Plano)
	if err != nil {
		return false, err
	}
	pagoEm := agora
	payload := payloadPagamento{FormaPagamento: pagamento.FormaCartao, Plano: a.Plano, AssinaturaGatewayID: ev.AssinaturaID}
	pag := &Pagamento{
		ID:            uid.Novo(),
		AssinaturaID:  a.ID,
		Gateway:       pagamento.GatewayEfi,
		GatewayID:     ev.CobrancaID,
		Tipo:          TipoPagamentoRenovacao,
		ValorCentavos: plano.PrecoCentavos,
		Status:        pagamento.StatusPago,
		PagoEm:        &pagoEm,
		Payload:       marshalPayload(payload),
	}
	if err := s.pagamentos.CriarPagamento(ctx, pag); err != nil {
		return false, err
	}
	if err := s.aplicarPagamentoPago(ctx, a, pag, plano, agora); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) processarEventoAssinaturaGateway(ctx context.Context, ev pagamento.EventoNotificacao) (bool, error) {
	if ev.AssinaturaID == "" {
		return false, nil
	}
	switch ev.Status {
	case "canceled", "cancelled", "expired":
	default:
		return false, nil
	}
	a, err := s.repo.BuscarPorGatewayID(ctx, ev.AssinaturaID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return false, nil
		}
		return false, err
	}
	if a.Status == StatusCancelada || a.Status == StatusExpirada {
		return false, nil
	}
	if ev.Status == "expired" {
		a.Status = StatusExpirada
	} else {
		a.Status = StatusCancelada
	}
	if err := s.repo.Atualizar(ctx, a); err != nil {
		return false, err
	}
	s.mudarStatusAgente(ctx, a.AgenteID, statusAgenteSuspenso, statusAgentePublicado)
	return true, nil
}

// RelatorioManutencao resume o ciclo de manutenção da cobrança recorrente.
type RelatorioManutencao struct {
	Expiradas         int `json:"expiradas"`
	RenovacoesCriadas int `json:"renovacoes_criadas"`
}

// Manutencao é o ciclo periódico do worker: expira assinaturas vencidas (suspende o
// agente publicado pelo gating) e gera a próxima cobrança PIX das assinaturas que
// vencem em até 3 dias (o cartão é renovado automaticamente pela Efí).
func (s *Service) Manutencao(ctx context.Context) (*RelatorioManutencao, error) {
	if s == nil || s.repo == nil {
		return nil, errors.New("assinatura: servico nao configurado")
	}
	agora := s.agora()
	relatorio := &RelatorioManutencao{}

	vencidas, err := s.repo.ListarVencidas(ctx, agora)
	if err != nil {
		return nil, err
	}
	for i := range vencidas {
		a := &vencidas[i]
		if a.Status != StatusAtiva {
			continue
		}
		a.Status = StatusExpirada
		if err := s.repo.Atualizar(ctx, a); err != nil {
			return nil, err
		}
		s.mudarStatusAgente(ctx, a.AgenteID, statusAgenteSuspenso, statusAgentePublicado)
		relatorio.Expiradas++
	}

	if s.gateway == nil || !s.gateway.Configurado() || s.pagamentos == nil {
		return relatorio, nil
	}
	vencendo, err := s.repo.ListarVencendo(ctx, agora, agora.Add(diasAntecedenciaRenovacao*24*time.Hour))
	if err != nil {
		return nil, err
	}
	for i := range vencendo {
		a := &vencendo[i]
		if a.Status != StatusAtiva || a.GatewayID != "" {
			continue // cartão recorrente é renovado pela própria Efí
		}
		pendentes, err := s.pagamentos.ListarPendentesPorAssinatura(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		if len(pendentes) > 0 {
			continue
		}
		plano, err := s.repo.BuscarPlano(ctx, a.Plano)
		if err != nil {
			s.logger.Warn("assinatura: plano invalido na renovacao", "assinatura_id", a.ID, "plano", a.Plano, "err", err)
			continue
		}
		txid := strings.ReplaceAll(uid.Novo(), "-", "")
		criada, err := s.gateway.CriarCobrancaPix(ctx, pagamento.CobrancaPix{
			TxID:          txid,
			ValorCentavos: plano.PrecoCentavos,
			Descricao:     "TheWorldBusiness - renovação plano " + plano.Codigo,
			Expiracao:     expiracaoPixPadrao,
		})
		if err != nil {
			s.logger.Warn("efi: criacao de cobranca de renovacao falhou", "assinatura_id", a.ID, "err", err)
			continue
		}
		payload := payloadPagamento{
			FormaPagamento: pagamento.FormaPix,
			Plano:          plano.Codigo,
			TxID:           criada.TxID,
			CopiaECola:     criada.CopiaECola,
			ExpiraEm:       criada.ExpiraEm,
		}
		pag := &Pagamento{
			ID:            uid.Novo(),
			AssinaturaID:  a.ID,
			Gateway:       pagamento.GatewayEfi,
			GatewayID:     criada.TxID,
			Tipo:          TipoPagamentoRenovacao,
			ValorCentavos: plano.PrecoCentavos,
			Status:        pagamento.StatusPendente,
			Payload:       marshalPayload(payload),
		}
		if err := s.pagamentos.CriarPagamento(ctx, pag); err != nil {
			return nil, err
		}
		relatorio.RenovacoesCriadas++
	}
	return relatorio, nil
}

// mudarStatusAgente troca o status do agente somente se ele estiver no status "de".
// Falhas são registradas em log (o gating de atendimento continua valendo pela assinatura).
func (s *Service) mudarStatusAgente(ctx context.Context, agenteID, novo, de string) {
	if s.obterAgentePorID == nil || s.definirStatusAgente == nil {
		return
	}
	resumo, err := s.obterAgentePorID(ctx, agenteID)
	if err != nil {
		s.logger.Warn("assinatura: consultar agente para gating falhou", "agente_id", agenteID, "err", err)
		return
	}
	if resumo == nil || resumo.Status != de {
		return
	}
	if err := s.definirStatusAgente(ctx, agenteID, novo); err != nil {
		s.logger.Warn("assinatura: alterar status do agente pelo gating falhou", "agente_id", agenteID, "status", novo, "err", err)
	}
}

func repeticoesCartao(plano *Plano) int {
	if plano.PeriodicidadeMeses >= 12 {
		return 10 // 10 cobranças anuais
	}
	return 120 // 10 anos de cobranças mensais
}

func apenasDigitos(texto string) string {
	var b strings.Builder
	for _, r := range texto {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func emailPareceValido(texto string) bool {
	if texto == "" || strings.ContainsAny(texto, " \t\r\n") {
		return false
	}
	arroba := strings.Index(texto, "@")
	return arroba > 0 && arroba < len(texto)-1 && strings.Contains(texto[arroba+1:], ".")
}

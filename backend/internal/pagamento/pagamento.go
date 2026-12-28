// Package pagamento integra o backend ao gateway Efí Pay: cobranças PIX
// (API Pix), assinaturas recorrentes no cartão (API Cobranças/Assinaturas) e
// leitura das notificações (webhook) enviadas pela Efí.
package pagamento

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Identificadores usados em pagamentos.
const (
	GatewayEfi = "efipay"

	StatusPendente  = "pendente"
	StatusPago      = "pago"
	StatusFalhou    = "falhou"
	StatusEstornado = "estornado"

	FormaPix    = "pix"
	FormaCartao = "cartao"
)

// ErrNaoConfigurado indica credenciais Efí ausentes.
var ErrNaoConfigurado = errors.New("pagamento: gateway Efí não configurado")

// ErrPayloadInvalido indica um corpo de webhook sem token nem cobranças PIX.
var ErrPayloadInvalido = errors.New("pagamento: payload de webhook inválido")

// ErroAPI é a resposta de erro do gateway.
type ErroAPI struct {
	Status   int
	Codigo   string
	Mensagem string
}

func (e *ErroAPI) Error() string {
	if e.Codigo != "" {
		return fmt.Sprintf("pagamento: gateway respondeu %d (código %s): %s", e.Status, e.Codigo, e.Mensagem)
	}
	return fmt.Sprintf("pagamento: gateway respondeu %d: %s", e.Status, e.Mensagem)
}

// Gateway é a abstração do provedor de pagamentos (Efí Pay em produção, fakes nos testes).
type Gateway interface {
	// Configurado informa se as credenciais do gateway estão preenchidas.
	Configurado() bool
	// CriarCobrancaPix cria uma cobrança PIX imediata com o txid informado.
	CriarCobrancaPix(ctx context.Context, cobranca CobrancaPix) (*CobrancaPixCriada, error)
	// ConsultarCobrancaPix consulta a cobrança PIX (status e pagamento).
	ConsultarCobrancaPix(ctx context.Context, txid string) (*StatusCobrancaPix, error)
	// CriarAssinaturaCartao cria o plano (se necessário) e a assinatura recorrente no cartão.
	CriarAssinaturaCartao(ctx context.Context, assinatura AssinaturaCartao) (*AssinaturaCartaoCriada, error)
	// CancelarAssinaturaCartao cancela a assinatura recorrente no gateway.
	CancelarAssinaturaCartao(ctx context.Context, assinaturaGatewayID string) error
	// ConsultarNotificacao resolve o token de notificação da Efí.
	ConsultarNotificacao(ctx context.Context, token string) (*Notificacao, error)
}

// CobrancaPix descreve uma cobrança PIX imediata a criar.
type CobrancaPix struct {
	TxID          string
	ValorCentavos int64
	Descricao     string
	Expiracao     time.Duration
}

// CobrancaPixCriada é o retorno da criação da cobrança PIX.
type CobrancaPixCriada struct {
	TxID       string
	Status     string
	CopiaECola string
	ExpiraEm   *time.Time
}

// StatusCobrancaPix é o estado atual de uma cobrança PIX no gateway.
type StatusCobrancaPix struct {
	TxID          string
	Status        string
	Pago          bool
	ValorCentavos int64
	PagoEm        *time.Time
}

// Cliente identifica o pagador (dados enviados à Efí na assinatura no cartão).
type Cliente struct {
	Nome       string `json:"nome"`
	CPF        string `json:"cpf"`
	Email      string `json:"email"`
	Telefone   string `json:"telefone"`
	Nascimento string `json:"nascimento,omitempty"`
}

// Endereco é o endereço de cobrança do cartão (opcional, mas recomendado pela Efí).
type Endereco struct {
	Rua    string `json:"rua,omitempty"`
	Numero string `json:"numero,omitempty"`
	Bairro string `json:"bairro,omitempty"`
	CEP    string `json:"cep,omitempty"`
	Cidade string `json:"cidade,omitempty"`
	Estado string `json:"estado,omitempty"`
}

// Preenchido informa se algum campo do endereço foi informado.
func (e Endereco) Preenchido() bool {
	return e.Rua != "" || e.Numero != "" || e.Bairro != "" || e.CEP != "" || e.Cidade != "" || e.Estado != ""
}

// CartaoTokenizado reúne o payment_token (gerado no front-end com a biblioteca
// da Efí; o backend nunca recebe os dados crus do cartão) e os dados do pagador.
type CartaoTokenizado struct {
	PaymentToken string
	Cliente      Cliente
	Endereco     Endereco
}

// AssinaturaCartao descreve uma assinatura recorrente no cartão.
type AssinaturaCartao struct {
	Nome           string // nome do plano na Efí (ex.: "TheWorldBusiness mensal")
	ValorCentavos  int64
	IntervaloMeses int
	Repeticoes     int
	CustomID       string // id da assinatura local
	Cartao         CartaoTokenizado
}

// AssinaturaCartaoCriada é o retorno da criação da assinatura no cartão.
type AssinaturaCartaoCriada struct {
	PlanoID      string
	AssinaturaID string
	CobrancaID   string
	Status       string
	Pago         bool
}

// EventoNotificacao é um item do histórico de notificações da Efí.
type EventoNotificacao struct {
	Tipo         string // charge, subscription, subscription_charge...
	CobrancaID   string
	AssinaturaID string
	Status       string // paid, unpaid, canceled, expired, active...
}

// Notificacao é o histórico resolvido de um token de notificação.
type Notificacao struct {
	Eventos []EventoNotificacao
}

// Webhook é o conteúdo interpretado de um POST recebido em /webhooks/efipay.
type Webhook struct {
	Notificacao string   // token de notificação da API Cobranças (form ou {"notification": "..."})
	TxIDs       []string // txids do webhook da API Pix ({"pix": [{"txid": "..."}]})
}

// InterpretarWebhook lê o corpo (e o formulário, quando houver) de um webhook da Efí.
func InterpretarWebhook(corpo []byte, form url.Values) (*Webhook, error) {
	if form != nil {
		if token := strings.TrimSpace(form.Get("notification")); token != "" {
			return &Webhook{Notificacao: token}, nil
		}
	}
	texto := strings.TrimSpace(string(corpo))
	if texto == "" {
		return nil, ErrPayloadInvalido
	}
	var bruto map[string]json.RawMessage
	if err := json.Unmarshal([]byte(texto), &bruto); err != nil {
		return nil, ErrPayloadInvalido
	}
	if campo, ok := bruto["notification"]; ok {
		var token string
		if json.Unmarshal(campo, &token) == nil && strings.TrimSpace(token) != "" {
			return &Webhook{Notificacao: strings.TrimSpace(token)}, nil
		}
	}
	if campo, ok := bruto["pix"]; ok {
		var itens []struct {
			TxID idTexto `json:"txid"`
		}
		if err := json.Unmarshal(campo, &itens); err != nil {
			return nil, ErrPayloadInvalido
		}
		vistos := map[string]bool{}
		txids := make([]string, 0, len(itens))
		for _, item := range itens {
			txid := strings.TrimSpace(string(item.TxID))
			if txid == "" || vistos[txid] {
				continue
			}
			vistos[txid] = true
			txids = append(txids, txid)
		}
		if len(txids) > 0 {
			return &Webhook{TxIDs: txids}, nil
		}
	}
	return nil, ErrPayloadInvalido
}

// idTexto aceita identificadores JSON numéricos (Efí usa números) ou strings.
type idTexto string

func (v *idTexto) UnmarshalJSON(dados []byte) error {
	s := strings.TrimSpace(string(dados))
	if s == "" || s == "null" {
		*v = ""
		return nil
	}
	if len(s) >= 2 && s[0] == '"' {
		var texto string
		if err := json.Unmarshal(dados, &texto); err != nil {
			return err
		}
		*v = idTexto(strings.TrimSpace(texto))
		return nil
	}
	*v = idTexto(s)
	return nil
}

// formatarReais converte centavos em "199.90" (formato exigido pela API Pix).
func formatarReais(centavos int64) string {
	if centavos < 0 {
		centavos = 0
	}
	return fmt.Sprintf("%d.%02d", centavos/100, centavos%100)
}

// reaisParaCentavos converte "199.90" em 19990.
func reaisParaCentavos(texto string) int64 {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return 0
	}
	partes := strings.SplitN(texto, ".", 2)
	var inteiro, decimal int64
	if _, err := fmt.Sscanf(partes[0], "%d", &inteiro); err != nil {
		return 0
	}
	if len(partes) == 2 {
		dec := partes[1]
		if len(dec) == 1 {
			dec += "0"
		}
		if len(dec) > 2 {
			dec = dec[:2]
		}
		_, _ = fmt.Sscanf(dec, "%d", &decimal)
	}
	return inteiro*100 + decimal
}

// soDigitos mantém apenas os dígitos de um texto (CPF, telefone, CEP).
func soDigitos(texto string) string {
	var b strings.Builder
	for _, r := range texto {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

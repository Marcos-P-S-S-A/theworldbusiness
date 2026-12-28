package pagamento

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	efiCobrancasProducao  = "https://cobrancas.api.efipay.com.br"
	efiCobrancasHomolog   = "https://cobrancas-h.api.efipay.com.br"
	efiPixProducao        = "https://pix.api.efipay.com.br"
	efiPixHomolog         = "https://pix-h.api.efipay.com.br"
	efiTimeoutPadrao      = 20 * time.Second
	efiLimiteResposta     = 2 << 20
	efiExpiracaoPixPadrao = time.Hour
	efiMargemToken        = time.Minute
	formatoDataHoraEfiPix = time.RFC3339
)

// OpcoesEfi configura o cliente Efí Pay.
type OpcoesEfi struct {
	ClientID     string
	ClientSecret string
	// Ambiente: "producao" usa as URLs de produção; qualquer outro valor usa homologação.
	Ambiente string
	// CobrancasURL e PixURL sobrescrevem as URLs padrão (usado em testes).
	CobrancasURL string
	PixURL       string
	// CertPEM e KeyPEM são os caminhos dos arquivos PEM do certificado mTLS da Efí
	// (converta o .p12 com: openssl pkcs12 -in cert.p12 -nodes -out cert.pem).
	CertPEM string
	KeyPEM  string
	// PixChave é a chave PIX que recebe as cobranças.
	PixChave string
	// WebhookURL é a URL pública cadastrada na Efí para notificações e webhook PIX.
	WebhookURL string
	HTTPClient *http.Client
	Agora      func() time.Time
}

type tokenEfi struct {
	valor  string
	expira time.Time
}

// ClienteEfi implementa Gateway usando as APIs da Efí Pay (PIX e Cobranças/Assinaturas).
type ClienteEfi struct {
	clientID      string
	clientSecret  string
	cobrancasURL  string
	pixURL        string
	pixChave      string
	webhookURL    string
	httpCobrancas *http.Client
	httpPix       *http.Client
	agora         func() time.Time

	mu                sync.Mutex
	tokens            map[string]tokenEfi
	planos            map[string]string
	webhookRegistrado bool
}

var _ Gateway = (*ClienteEfi)(nil)

// NovoEfi cria o cliente Efí Pay. Sem certificado mTLS as chamadas usam HTTP simples
// (aceitável apenas em testes com servidor falso; a Efí exige mTLS em produção).
func NovoEfi(o OpcoesEfi) (*ClienteEfi, error) {
	producao := strings.EqualFold(strings.TrimSpace(o.Ambiente), "producao") || strings.EqualFold(strings.TrimSpace(o.Ambiente), "production")
	cobrancasURL := strings.TrimRight(strings.TrimSpace(o.CobrancasURL), "/")
	pixURL := strings.TrimRight(strings.TrimSpace(o.PixURL), "/")
	if cobrancasURL == "" {
		if producao {
			cobrancasURL = efiCobrancasProducao
		} else {
			cobrancasURL = efiCobrancasHomolog
		}
	}
	if pixURL == "" {
		if producao {
			pixURL = efiPixProducao
		} else {
			pixURL = efiPixHomolog
		}
	}

	clienteHTTP := o.HTTPClient
	if clienteHTTP == nil {
		transporte := http.DefaultTransport.(*http.Transport).Clone()
		certPEM := strings.TrimSpace(o.CertPEM)
		keyPEM := strings.TrimSpace(o.KeyPEM)
		if (certPEM == "") != (keyPEM == "") {
			return nil, errors.New("pagamento: informe EFIPAY_CERT_PEM e EFIPAY_KEY_PEM juntos")
		}
		if certPEM != "" {
			certificado, err := tls.LoadX509KeyPair(certPEM, keyPEM)
			if err != nil {
				return nil, fmt.Errorf("pagamento: carregar certificado mTLS da Efí: %w", err)
			}
			transporte.TLSClientConfig = &tls.Config{Certificates: []tls.Certificate{certificado}, MinVersion: tls.VersionTLS12}
		}
		clienteHTTP = &http.Client{Timeout: efiTimeoutPadrao, Transport: transporte}
	}

	agora := o.Agora
	if agora == nil {
		agora = time.Now
	}
	return &ClienteEfi{
		clientID:      strings.TrimSpace(o.ClientID),
		clientSecret:  strings.TrimSpace(o.ClientSecret),
		cobrancasURL:  cobrancasURL,
		pixURL:        pixURL,
		pixChave:      strings.TrimSpace(o.PixChave),
		webhookURL:    strings.TrimSpace(o.WebhookURL),
		httpCobrancas: clienteHTTP,
		httpPix:       clienteHTTP,
		agora:         agora,
		tokens:        map[string]tokenEfi{},
		planos:        map[string]string{},
	}, nil
}

// Configurado informa se CLIENT_ID e CLIENT_SECRET estão preenchidos.
func (c *ClienteEfi) Configurado() bool {
	return c != nil && c.clientID != "" && c.clientSecret != ""
}

// token obtém (ou reutiliza) o access_token OAuth do ambiente base informado.
func (c *ClienteEfi) token(ctx context.Context, base string, cliente *http.Client) (string, error) {
	c.mu.Lock()
	if t, ok := c.tokens[base]; ok && c.agora().Add(efiMargemToken).Before(t.expira) {
		c.mu.Unlock()
		return t.valor, nil
	}
	c.mu.Unlock()

	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("pagamento: montar oauth: %w", err)
	}
	req.SetBasicAuth(c.clientID, c.clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := cliente.Do(req)
	if err != nil {
		return "", fmt.Errorf("pagamento: oauth falhou: %w", err)
	}
	defer resp.Body.Close()
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, efiLimiteResposta))
	if err != nil {
		return "", fmt.Errorf("pagamento: ler oauth: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", erroDaResposta(resp.StatusCode, corpo)
	}
	var dados struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(corpo, &dados); err != nil {
		return "", fmt.Errorf("pagamento: oauth json invalido: %w", err)
	}
	if strings.TrimSpace(dados.AccessToken) == "" {
		return "", errors.New("pagamento: oauth sem access_token")
	}
	validade := time.Duration(dados.ExpiresIn) * time.Second
	if validade <= 0 {
		validade = 5 * time.Minute
	}
	c.mu.Lock()
	c.tokens[base] = tokenEfi{valor: dados.AccessToken, expira: c.agora().Add(validade)}
	c.mu.Unlock()
	return dados.AccessToken, nil
}

// executar faz a requisição autenticada e decodifica o JSON em destino.
func executarJSON(ctx context.Context, cliente *http.Client, metodo, urlCompleta, token string, corpo, destino any) error {
	var leitor io.Reader
	if corpo != nil {
		dados, err := json.Marshal(corpo)
		if err != nil {
			return fmt.Errorf("pagamento: serializar corpo: %w", err)
		}
		leitor = bytes.NewReader(dados)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, urlCompleta, leitor)
	if err != nil {
		return fmt.Errorf("pagamento: montar requisicao: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if corpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := cliente.Do(req)
	if err != nil {
		return fmt.Errorf("pagamento: requisicao falhou: %w", err)
	}
	defer resp.Body.Close()
	dados, err := io.ReadAll(io.LimitReader(resp.Body, efiLimiteResposta))
	if err != nil {
		return fmt.Errorf("pagamento: ler resposta: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return erroDaResposta(resp.StatusCode, dados)
	}
	if destino == nil || len(bytes.TrimSpace(dados)) == 0 {
		return nil
	}
	if err := json.Unmarshal(dados, destino); err != nil {
		return fmt.Errorf("pagamento: resposta json invalida: %w", err)
	}
	return nil
}

func erroDaResposta(status int, corpo []byte) error {
	var dados struct {
		Error            string          `json:"error"`
		ErrorDescription string          `json:"error_description"`
		Mensagem         string          `json:"mensagem"`
		Message          string          `json:"message"`
		Nome             string          `json:"nome"`
		Code             json.RawMessage `json:"code"`
		Codigo           json.RawMessage `json:"codigo"`
	}
	_ = json.Unmarshal(corpo, &dados)
	mensagem := primeiroNaoVazio(dados.ErrorDescription, dados.Error, dados.Mensagem, dados.Message, dados.Nome, strings.TrimSpace(string(corpo)))
	codigo := textoSimples(primeiroRaw(dados.Code, dados.Codigo))
	return &ErroAPI{Status: status, Codigo: codigo, Mensagem: mensagem}
}

func primeiroNaoVazio(valores ...string) string {
	for _, v := range valores {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func primeiroRaw(valores ...json.RawMessage) json.RawMessage {
	for _, v := range valores {
		if len(bytes.TrimSpace(v)) > 0 && string(bytes.TrimSpace(v)) != "null" {
			return v
		}
	}
	return nil
}

func textoSimples(bruto json.RawMessage) string {
	s := strings.TrimSpace(string(bruto))
	if len(s) >= 2 && s[0] == '"' {
		var texto string
		if json.Unmarshal(bruto, &texto) == nil {
			return texto
		}
	}
	return s
}

// garantirWebhookPix cadastra a URL de webhook da chave PIX uma vez por processo.
func (c *ClienteEfi) garantirWebhookPix(ctx context.Context) error {
	if c.webhookURL == "" || c.pixChave == "" {
		return nil
	}
	c.mu.Lock()
	if c.webhookRegistrado {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	token, err := c.token(ctx, c.pixURL, c.httpPix)
	if err != nil {
		return err
	}
	alvo := c.pixURL + "/v2/webhook/" + url.PathEscape(c.pixChave)
	if err := executarJSON(ctx, c.httpPix, http.MethodPut, alvo, token, map[string]string{"webhookUrl": c.webhookURL}, nil); err != nil {
		return err
	}
	c.mu.Lock()
	c.webhookRegistrado = true
	c.mu.Unlock()
	return nil
}

// CriarCobrancaPix cria a cobrança PIX imediata (PUT /v2/cob/{txid}) e devolve o copia-e-cola.
func (c *ClienteEfi) CriarCobrancaPix(ctx context.Context, cobranca CobrancaPix) (*CobrancaPixCriada, error) {
	if !c.Configurado() {
		return nil, ErrNaoConfigurado
	}
	txid := strings.TrimSpace(cobranca.TxID)
	if txid == "" {
		return nil, errors.New("pagamento: txid obrigatorio")
	}
	if err := c.garantirWebhookPix(ctx); err != nil {
		return nil, err
	}
	expiracao := int(cobranca.Expiracao / time.Second)
	if expiracao <= 0 {
		expiracao = int(efiExpiracaoPixPadrao / time.Second)
	}
	descricao := strings.TrimSpace(cobranca.Descricao)
	if runas := []rune(descricao); len(runas) > 140 {
		descricao = string(runas[:140])
	}
	corpo := map[string]any{
		"calendario":         map[string]any{"expiracao": expiracao},
		"valor":              map[string]any{"original": formatarReais(cobranca.ValorCentavos)},
		"solicitacaoPagador": descricao,
	}
	if c.pixChave != "" {
		corpo["chave"] = c.pixChave
	}
	token, err := c.token(ctx, c.pixURL, c.httpPix)
	if err != nil {
		return nil, err
	}
	var resp struct {
		TxID          idTexto `json:"txid"`
		Status        string  `json:"status"`
		PixCopiaECola string  `json:"pixCopiaECola"`
		Calendario    struct {
			Criacao   string `json:"criacao"`
			Expiracao int    `json:"expiracao"`
		} `json:"calendario"`
	}
	alvo := c.pixURL + "/v2/cob/" + url.PathEscape(txid)
	if err := executarJSON(ctx, c.httpPix, http.MethodPut, alvo, token, corpo, &resp); err != nil {
		return nil, err
	}
	if resp.TxID != "" {
		txid = string(resp.TxID)
	}
	expiraEm := c.agora().Add(time.Duration(expiracao) * time.Second)
	if resp.Calendario.Expiracao > 0 {
		base := c.agora()
		if criacao, err := time.Parse(formatoDataHoraEfiPix, resp.Calendario.Criacao); err == nil {
			base = criacao
		}
		expiraEm = base.Add(time.Duration(resp.Calendario.Expiracao) * time.Second)
	}
	return &CobrancaPixCriada{
		TxID:       txid,
		Status:     resp.Status,
		CopiaECola: resp.PixCopiaECola,
		ExpiraEm:   &expiraEm,
	}, nil
}

// ConsultarCobrancaPix consulta a cobrança (GET /v2/cob/{txid}).
func (c *ClienteEfi) ConsultarCobrancaPix(ctx context.Context, txid string) (*StatusCobrancaPix, error) {
	if !c.Configurado() {
		return nil, ErrNaoConfigurado
	}
	txid = strings.TrimSpace(txid)
	if txid == "" {
		return nil, errors.New("pagamento: txid obrigatorio")
	}
	token, err := c.token(ctx, c.pixURL, c.httpPix)
	if err != nil {
		return nil, err
	}
	var resp struct {
		TxID   idTexto `json:"txid"`
		Status string  `json:"status"`
		Valor  struct {
			Original string `json:"original"`
		} `json:"valor"`
		Pix []struct {
			EndToEndID string `json:"endToEndId"`
			TxID       string `json:"txid"`
			Valor      string `json:"valor"`
			Horario    string `json:"horario"`
		} `json:"pix"`
	}
	alvo := c.pixURL + "/v2/cob/" + url.PathEscape(txid)
	if err := executarJSON(ctx, c.httpPix, http.MethodGet, alvo, token, nil, &resp); err != nil {
		return nil, err
	}
	status := &StatusCobrancaPix{
		TxID:          txid,
		Status:        resp.Status,
		ValorCentavos: reaisParaCentavos(resp.Valor.Original),
	}
	if resp.TxID != "" {
		status.TxID = string(resp.TxID)
	}
	if len(resp.Pix) > 0 {
		status.Pago = true
		if valor := reaisParaCentavos(resp.Pix[0].Valor); valor > 0 {
			status.ValorCentavos = valor
		}
		if horario, err := time.Parse(formatoDataHoraEfiPix, strings.TrimSpace(resp.Pix[0].Horario)); err == nil {
			status.PagoEm = &horario
		}
	}
	if strings.EqualFold(resp.Status, "CONCLUIDA") {
		status.Pago = true
	}
	return status, nil
}

// garantirPlanoEfi cria (uma vez por processo) o plano de assinatura na Efí para o
// nome/intervalo/repetições informados e devolve o plan_id.
func (c *ClienteEfi) garantirPlanoEfi(ctx context.Context, s AssinaturaCartao) (string, error) {
	chave := fmt.Sprintf("%s|%d|%d", s.Nome, s.IntervaloMeses, s.Repeticoes)
	c.mu.Lock()
	if id, ok := c.planos[chave]; ok {
		c.mu.Unlock()
		return id, nil
	}
	c.mu.Unlock()

	token, err := c.token(ctx, c.cobrancasURL, c.httpCobrancas)
	if err != nil {
		return "", err
	}
	var resp struct {
		Data struct {
			PlanID idTexto `json:"plan_id"`
		} `json:"data"`
	}
	corpo := map[string]any{
		"name":     s.Nome,
		"interval": s.IntervaloMeses,
		"repeats":  s.Repeticoes,
	}
	if err := executarJSON(ctx, c.httpCobrancas, http.MethodPost, c.cobrancasURL+"/v1/plan", token, corpo, &resp); err != nil {
		return "", err
	}
	planoID := string(resp.Data.PlanID)
	if planoID == "" {
		return "", errors.New("pagamento: plano de assinatura criado sem plan_id")
	}
	c.mu.Lock()
	c.planos[chave] = planoID
	c.mu.Unlock()
	return planoID, nil
}

// CriarAssinaturaCartao cria o plano (se ainda não existir) e a assinatura recorrente
// em uma chamada (POST /v1/plan/{plan_id}/subscription/one-step).
func (c *ClienteEfi) CriarAssinaturaCartao(ctx context.Context, assinatura AssinaturaCartao) (*AssinaturaCartaoCriada, error) {
	if !c.Configurado() {
		return nil, ErrNaoConfigurado
	}
	if strings.TrimSpace(assinatura.Cartao.PaymentToken) == "" {
		return nil, errors.New("pagamento: payment_token obrigatorio")
	}
	planoID, err := c.garantirPlanoEfi(ctx, assinatura)
	if err != nil {
		return nil, err
	}
	token, err := c.token(ctx, c.cobrancasURL, c.httpCobrancas)
	if err != nil {
		return nil, err
	}
	cliente := assinatura.Cartao.Cliente
	creditCard := map[string]any{
		"customer": map[string]any{
			"name":         strings.TrimSpace(cliente.Nome),
			"cpf":          soDigitos(cliente.CPF),
			"email":        strings.TrimSpace(cliente.Email),
			"phone_number": soDigitos(cliente.Telefone),
		},
		"payment_token": strings.TrimSpace(assinatura.Cartao.PaymentToken),
	}
	if nascimento := strings.TrimSpace(cliente.Nascimento); nascimento != "" {
		creditCard["customer"].(map[string]any)["birth"] = nascimento
	}
	if endereco := assinatura.Cartao.Endereco; endereco.Preenchido() {
		creditCard["billing_address"] = map[string]any{
			"street":       strings.TrimSpace(endereco.Rua),
			"number":       strings.TrimSpace(endereco.Numero),
			"neighborhood": strings.TrimSpace(endereco.Bairro),
			"zipcode":      soDigitos(endereco.CEP),
			"city":         strings.TrimSpace(endereco.Cidade),
			"state":        strings.ToUpper(strings.TrimSpace(endereco.Estado)),
		}
	}
	metadata := map[string]any{}
	if strings.TrimSpace(assinatura.CustomID) != "" {
		metadata["custom_id"] = strings.TrimSpace(assinatura.CustomID)
	}
	if c.webhookURL != "" {
		metadata["notification_url"] = c.webhookURL
	}
	corpo := map[string]any{
		"items": []map[string]any{{
			"name":   assinatura.Nome,
			"value":  assinatura.ValorCentavos,
			"amount": 1,
		}},
		"payment": map[string]any{
			"credit_card": creditCard,
		},
	}
	if len(metadata) > 0 {
		corpo["metadata"] = metadata
	}
	var resp struct {
		Data struct {
			SubscriptionID idTexto `json:"subscription_id"`
			Status         string  `json:"status"`
			Charge         struct {
				ID     idTexto `json:"id"`
				Status string  `json:"status"`
			} `json:"charge"`
		} `json:"data"`
	}
	alvo := c.cobrancasURL + "/v1/plan/" + url.PathEscape(planoID) + "/subscription/one-step"
	if err := executarJSON(ctx, c.httpCobrancas, http.MethodPost, alvo, token, corpo, &resp); err != nil {
		return nil, err
	}
	if resp.Data.SubscriptionID == "" {
		return nil, errors.New("pagamento: assinatura criada sem subscription_id")
	}
	pago := strings.EqualFold(resp.Data.Charge.Status, "approved") || strings.EqualFold(resp.Data.Charge.Status, "paid")
	return &AssinaturaCartaoCriada{
		PlanoID:      planoID,
		AssinaturaID: string(resp.Data.SubscriptionID),
		CobrancaID:   string(resp.Data.Charge.ID),
		Status:       resp.Data.Status,
		Pago:         pago,
	}, nil
}

// CancelarAssinaturaCartao cancela a assinatura recorrente (PUT /v1/subscription/{id}/cancel).
func (c *ClienteEfi) CancelarAssinaturaCartao(ctx context.Context, assinaturaGatewayID string) error {
	if !c.Configurado() {
		return ErrNaoConfigurado
	}
	assinaturaGatewayID = strings.TrimSpace(assinaturaGatewayID)
	if assinaturaGatewayID == "" {
		return nil
	}
	token, err := c.token(ctx, c.cobrancasURL, c.httpCobrancas)
	if err != nil {
		return err
	}
	alvo := c.cobrancasURL + "/v1/subscription/" + url.PathEscape(assinaturaGatewayID) + "/cancel"
	return executarJSON(ctx, c.httpCobrancas, http.MethodPut, alvo, token, nil, nil)
}

// ConsultarNotificacao resolve o token de notificação (GET /v1/notification/{token}).
func (c *ClienteEfi) ConsultarNotificacao(ctx context.Context, tokenNotificacao string) (*Notificacao, error) {
	if !c.Configurado() {
		return nil, ErrNaoConfigurado
	}
	tokenNotificacao = strings.TrimSpace(tokenNotificacao)
	if tokenNotificacao == "" {
		return nil, errors.New("pagamento: token de notificacao obrigatorio")
	}
	token, err := c.token(ctx, c.cobrancasURL, c.httpCobrancas)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Code int `json:"code"`
		Data []struct {
			Type        string `json:"type"`
			Identifiers struct {
				ChargeID       idTexto `json:"charge_id"`
				SubscriptionID idTexto `json:"subscription_id"`
			} `json:"identifiers"`
			Status struct {
				Current  string `json:"current"`
				Previous string `json:"previous"`
			} `json:"status"`
		} `json:"data"`
	}
	alvo := c.cobrancasURL + "/v1/notification/" + url.PathEscape(tokenNotificacao)
	if err := executarJSON(ctx, c.httpCobrancas, http.MethodGet, alvo, token, nil, &resp); err != nil {
		return nil, err
	}
	notificacao := &Notificacao{Eventos: make([]EventoNotificacao, 0, len(resp.Data))}
	for _, item := range resp.Data {
		notificacao.Eventos = append(notificacao.Eventos, EventoNotificacao{
			Tipo:         strings.ToLower(strings.TrimSpace(item.Type)),
			CobrancaID:   string(item.Identifiers.ChargeID),
			AssinaturaID: string(item.Identifiers.SubscriptionID),
			Status:       strings.ToLower(strings.TrimSpace(item.Status.Current)),
		})
	}
	return notificacao, nil
}

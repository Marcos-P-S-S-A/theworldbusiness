// Package meta implementa o cliente da Graph API da Meta (OAuth, descoberta de
// contas, inscrição de webhook, envio de mensagens) e a leitura/validação dos
// eventos de webhook (assinatura X-Hub-Signature-256 e eventos de mensagem).
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	versaoPadrao     = "v21.0"
	graphURLPadrao   = "https://graph.facebook.com"
	oauthURLPadrao   = "https://www.facebook.com"
	timeoutPadrao    = 20 * time.Second
	limiteRespostaID = 2 << 20 // 2 MB
)

// Escopos pedidos na autorização OAuth (Messenger, Instagram e WhatsApp).
const Escopos = "pages_show_list,pages_messaging,pages_manage_metadata,business_management,instagram_basic,instagram_manage_messages,whatsapp_business_messaging,whatsapp_business_management"

// Opcoes configura o cliente da Graph API.
type Opcoes struct {
	AppID      string
	AppSecret  string
	Versao     string
	GraphURL   string
	OAuthURL   string
	HTTPClient *http.Client
}

// Client fala com a Graph API e com a página de autorização da Meta.
type Client struct {
	appID     string
	appSecret string
	versao    string
	graphURL  string
	oauthURL  string
	http      *http.Client
}

// Novo cria o cliente da Meta com os padrões de produção quando campos ficam vazios.
func Novo(o Opcoes) *Client {
	if o.Versao == "" {
		o.Versao = versaoPadrao
	}
	if o.GraphURL == "" {
		o.GraphURL = graphURLPadrao
	}
	if o.OAuthURL == "" {
		o.OAuthURL = oauthURLPadrao
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: timeoutPadrao}
	}
	return &Client{
		appID:     strings.TrimSpace(o.AppID),
		appSecret: strings.TrimSpace(o.AppSecret),
		versao:    o.Versao,
		graphURL:  strings.TrimRight(o.GraphURL, "/"),
		oauthURL:  strings.TrimRight(o.OAuthURL, "/"),
		http:      o.HTTPClient,
	}
}

// Configurado informa se APP_ID e APP_SECRET estão preenchidos.
func (c *Client) Configurado() bool {
	return c != nil && c.appID != "" && c.appSecret != ""
}

// AppSecret devolve o segredo do app (usado na verificação de assinatura do webhook).
func (c *Client) AppSecret() string {
	if c == nil {
		return ""
	}
	return c.appSecret
}

// ErrodeAPI é a resposta de erro da Graph API.
type ErroAPI struct {
	Status   int
	Codigo   int
	Mensagem string
}

func (e *ErroAPI) Error() string {
	return fmt.Sprintf("meta: graph api respondeu %d (codigo %d): %s", e.Status, e.Codigo, e.Mensagem)
}

// URL graph relativa à versão configurada.
func (c *Client) graph(caminho string) string {
	return c.graphURL + "/" + c.versao + "/" + strings.TrimLeft(caminho, "/")
}

type respostaErro struct {
	Error struct {
		Mensagem string `json:"message"`
		Codigo   int    `json:"code"`
	} `json:"error"`
}

// executar faz a requisição e decodifica o JSON em destino.
func (c *Client) executar(req *http.Request, destino any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("meta: requisicao falhou: %w", err)
	}
	defer resp.Body.Close()
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, limiteRespostaID))
	if err != nil {
		return fmt.Errorf("meta: ler resposta: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		erro := &ErroAPI{Status: resp.StatusCode}
		var detalhe respostaErro
		if json.Unmarshal(corpo, &detalhe) == nil {
			erro.Codigo = detalhe.Error.Codigo
			erro.Mensagem = detalhe.Error.Mensagem
		}
		if erro.Mensagem == "" {
			erro.Mensagem = strings.TrimSpace(string(corpo))
		}
		return erro
	}
	if destino == nil {
		return nil
	}
	if err := json.Unmarshal(corpo, destino); err != nil {
		return fmt.Errorf("meta: resposta json invalida: %w", err)
	}
	return nil
}

// getJSON executa GET com os parâmetros de consulta informados.
func (c *Client) getJSON(ctx context.Context, base string, parametros url.Values, destino any) error {
	u := base
	if len(parametros) > 0 {
		u += "?" + parametros.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("meta: montar requisicao: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	return c.executar(req, destino)
}

// postJSON executa POST com corpo JSON e token no cabeçalho Authorization.
func (c *Client) postJSON(ctx context.Context, caminho, token string, corpo, destino any) error {
	dados, err := json.Marshal(corpo)
	if err != nil {
		return fmt.Errorf("meta: serializar corpo: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.graph(caminho), bytes.NewReader(dados))
	if err != nil {
		return fmt.Errorf("meta: montar requisicao: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return c.executar(req, destino)
}

// postForm executa POST de formulário (usado nas inscrições de webhook).
func (c *Client) postForm(ctx context.Context, caminho string, parametros url.Values, destino any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.graph(caminho), strings.NewReader(parametros.Encode()))
	if err != nil {
		return fmt.Errorf("meta: montar requisicao: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	return c.executar(req, destino)
}

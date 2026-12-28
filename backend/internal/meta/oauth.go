package meta

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// Tipos de canal externo descobertos na Meta (iguais aos de canais.tipo).
const (
	TipoWhatsApp  = "whatsapp"
	TipoMessenger = "messenger"
	TipoInstagram = "instagram"
)

// Campos de assinatura de webhook pedidos para páginas/Instagram.
const camposInscricao = "messages,messaging_postbacks"

// Erros de resposta inesperada da Graph API.
var (
	ErrTokenAusente = errors.New("meta: resposta sem access_token")
	ErrSemContas    = errors.New("meta: nenhuma pagina, conta do instagram ou whatsapp encontrada")
)

// ContaDescoberta é um canal externo pronto para conectar a um agente.
type ContaDescoberta struct {
	Tipo          string
	Identificador string // page id (messenger), ig user id (instagram), phone_number_id (whatsapp)
	Nome          string
	Token         string
	// InscricaoOK indica se o app foi inscrito no webhook da página/WABA.
	InscricaoOK bool
}

// URLAutorizacao monta a URL da página de login da Meta para o OAuth.
func (c *Client) URLAutorizacao(state, redirectURI string) string {
	q := url.Values{}
	q.Set("client_id", c.appID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	q.Set("response_type", "code")
	q.Set("scope", Escopos)
	return c.oauthURL + "/" + c.versao + "/dialog/oauth?" + q.Encode()
}

type respostaToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// TrocarCodigo troca o code do OAuth por um token de acesso de curta duração.
func (c *Client) TrocarCodigo(ctx context.Context, code, redirectURI string) (string, error) {
	q := url.Values{}
	q.Set("client_id", c.appID)
	q.Set("client_secret", c.appSecret)
	q.Set("redirect_uri", redirectURI)
	q.Set("code", code)
	var resp respostaToken
	if err := c.getJSON(ctx, c.graph("oauth/access_token"), q, &resp); err != nil {
		return "", err
	}
	if strings.TrimSpace(resp.AccessToken) == "" {
		return "", ErrTokenAusente
	}
	return resp.AccessToken, nil
}

// TokenLongaDuracao troca o token de curta duração por um de longa duração.
func (c *Client) TokenLongaDuracao(ctx context.Context, tokenCurto string) (string, error) {
	q := url.Values{}
	q.Set("grant_type", "fb_exchange_token")
	q.Set("client_id", c.appID)
	q.Set("client_secret", c.appSecret)
	q.Set("fb_exchange_token", tokenCurto)
	var resp respostaToken
	if err := c.getJSON(ctx, c.graph("oauth/access_token"), q, &resp); err != nil {
		return "", err
	}
	if strings.TrimSpace(resp.AccessToken) == "" {
		return "", ErrTokenAusente
	}
	return resp.AccessToken, nil
}

type paginaConta struct {
	ID           string `json:"id"`
	Nome         string `json:"name"`
	AccessToken  string `json:"access_token"`
	InstagramBiz *struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	} `json:"instagram_business_account"`
}

type listaPaginas struct {
	Data []paginaConta `json:"data"`
}

type contaWhatsApp struct {
	ID           string `json:"id"`
	Nome         string `json:"name"`
	PhoneNumbers struct {
		Data []struct {
			ID           string `json:"id"`
			DisplayPhone string `json:"display_phone_number"`
			VerifiedName string `json:"verified_name"`
		} `json:"data"`
	} `json:"phone_numbers"`
}

type listaWhatsApp struct {
	Data []contaWhatsApp `json:"data"`
}

// DescobrirContas lista as páginas do Facebook (com Instagram vinculado) e os
// números do WhatsApp e inscreve o app no webhook de cada um. Se a listagem do
// WhatsApp falhar (token sem permissão de negócio), devolve só as páginas.
func (c *Client) DescobrirContas(ctx context.Context, tokenUsuario string) ([]ContaDescoberta, error) {
	paginas, err := c.listarPaginas(ctx, tokenUsuario)
	if err != nil {
		return nil, err
	}
	contas := make([]ContaDescoberta, 0, len(paginas)*2)
	for _, pagina := range paginas {
		tokenPagina := strings.TrimSpace(pagina.AccessToken)
		if tokenPagina == "" {
			tokenPagina = tokenUsuario
		}
		ok := c.inscreverPagina(ctx, pagina.ID, tokenPagina) == nil
		contas = append(contas, ContaDescoberta{
			Tipo:          TipoMessenger,
			Identificador: pagina.ID,
			Nome:          pagina.Nome,
			Token:         tokenPagina,
			InscricaoOK:   ok,
		})
		if pagina.InstagramBiz != nil && strings.TrimSpace(pagina.InstagramBiz.ID) != "" {
			nome := strings.TrimSpace(pagina.InstagramBiz.Username)
			if nome == "" {
				nome = pagina.Nome
			}
			contas = append(contas, ContaDescoberta{
				Tipo:          TipoInstagram,
				Identificador: pagina.InstagramBiz.ID,
				Nome:          nome,
				Token:         tokenPagina,
				InscricaoOK:   ok,
			})
		}
	}

	whatsapps, errWhats := c.listarWhatsApp(ctx, tokenUsuario)
	if errWhats == nil {
		for _, waba := range whatsapps {
			ok := c.inscreverWaba(ctx, waba.ID, tokenUsuario) == nil
			for _, telefone := range waba.PhoneNumbers.Data {
				nome := strings.TrimSpace(telefone.VerifiedName)
				if nome == "" {
					nome = telefone.DisplayPhone
				}
				contas = append(contas, ContaDescoberta{
					Tipo:          TipoWhatsApp,
					Identificador: telefone.ID,
					Nome:          nome,
					Token:         tokenUsuario,
					InscricaoOK:   ok,
				})
			}
		}
	}

	if len(contas) == 0 {
		return nil, ErrSemContas
	}
	return contas, nil
}

func (c *Client) listarPaginas(ctx context.Context, token string) ([]paginaConta, error) {
	q := url.Values{}
	q.Set("fields", "id,name,access_token,instagram_business_account{id,username}")
	q.Set("limit", "100")
	q.Set("access_token", token)
	var resp listaPaginas
	if err := c.getJSON(ctx, c.graph("me/accounts"), q, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func (c *Client) listarWhatsApp(ctx context.Context, token string) ([]contaWhatsApp, error) {
	q := url.Values{}
	q.Set("fields", "id,name,phone_numbers{id,display_phone_number,verified_name}")
	q.Set("limit", "100")
	q.Set("access_token", token)
	var resp listaWhatsApp
	if err := c.getJSON(ctx, c.graph("me/whatsapp_business_accounts"), q, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func (c *Client) inscreverPagina(ctx context.Context, pageID, tokenPagina string) error {
	form := url.Values{}
	form.Set("subscribed_fields", camposInscricao)
	form.Set("access_token", tokenPagina)
	var resp struct {
		Success bool `json:"success"`
	}
	if err := c.postForm(ctx, pageID+"/subscribed_apps", form, &resp); err != nil {
		return err
	}
	if !resp.Success {
		return errors.New("meta: inscricao de webhook da pagina nao confirmada")
	}
	return nil
}

func (c *Client) inscreverWaba(ctx context.Context, wabaID, token string) error {
	form := url.Values{}
	form.Set("access_token", token)
	var resp struct {
		Success bool `json:"success"`
	}
	if err := c.postForm(ctx, wabaID+"/subscribed_apps", form, &resp); err != nil {
		return err
	}
	if !resp.Success {
		return errors.New("meta: inscricao de webhook do whatsapp nao confirmada")
	}
	return nil
}

// Envio descreve uma mensagem de saída para um contato externo.
type Envio struct {
	Tipo           string // whatsapp | messenger | instagram
	DestinatarioID string // page id, ig user id ou phone_number_id do canal
	Token          string // token de acesso do canal
	Para           string // id do contato (PSID, IGSID ou telefone)
	Texto          string
}

// EnviarMensagem envia texto pela Graph API e devolve o id da mensagem na Meta.
func (c *Client) EnviarMensagem(ctx context.Context, envio Envio) (string, error) {
	switch envio.Tipo {
	case TipoWhatsApp:
		corpo := map[string]any{
			"messaging_product": "whatsapp",
			"recipient_type":    "individual",
			"to":                envio.Para,
			"type":              "text",
			"text":              map[string]any{"preview_url": false, "body": envio.Texto},
		}
		var resp struct {
			Messages []struct {
				ID string `json:"id"`
			} `json:"messages"`
		}
		if err := c.postJSON(ctx, envio.DestinatarioID+"/messages", envio.Token, corpo, &resp); err != nil {
			return "", err
		}
		if len(resp.Messages) > 0 {
			return resp.Messages[0].ID, nil
		}
		return "", nil
	case TipoMessenger, TipoInstagram:
		corpo := map[string]any{
			"recipient":      map[string]string{"id": envio.Para},
			"messaging_type": "RESPONSE",
			"message":        map[string]string{"text": envio.Texto},
		}
		var resp struct {
			MessageID string `json:"message_id"`
		}
		if err := c.postJSON(ctx, envio.DestinatarioID+"/messages", envio.Token, corpo, &resp); err != nil {
			return "", err
		}
		return resp.MessageID, nil
	default:
		return "", errors.New("meta: tipo de canal desconhecido para envio: " + envio.Tipo)
	}
}

package push

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	fcmAPIURLPadrao   = "https://fcm.googleapis.com"
	fcmTokenURIPadrao = "https://oauth2.googleapis.com/token"
	fcmEscopo         = "https://www.googleapis.com/auth/firebase.messaging"
	fcmTimeoutPadrao  = 15 * time.Second
	fcmMargemToken    = time.Minute
	fcmLimiteResposta = 1 << 20
)

// OpcoesFCM configura o cliente do Firebase Cloud Messaging (HTTP v1).
type OpcoesFCM struct {
	ProjectID    string
	CaminhoConta string // caminho do JSON da conta de serviço do Firebase
	APIURL       string // opcional (padrão https://fcm.googleapis.com); usado em testes
	HTTPClient   *http.Client
	Agora        func() time.Time
}

type contaServico struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// ClienteFCM implementa Enviador usando a conta de serviço do Firebase
// (OAuth2 JWT bearer RS256 + FCM HTTP v1 messages:send).
type ClienteFCM struct {
	projectID   string
	clientEmail string
	chave       *rsa.PrivateKey
	tokenURI    string
	apiURL      string
	http        *http.Client
	agora       func() time.Time

	mu     sync.Mutex
	acesso string
	expira time.Time
}

var _ Enviador = (*ClienteFCM)(nil)

// NovoClienteFCM lê e valida a conta de serviço do Firebase.
func NovoClienteFCM(o OpcoesFCM) (*ClienteFCM, error) {
	caminho := strings.TrimSpace(o.CaminhoConta)
	if caminho == "" {
		return nil, errors.New("push: caminho da conta de servico do Firebase nao informado")
	}
	dados, err := os.ReadFile(caminho)
	if err != nil {
		return nil, fmt.Errorf("push: ler conta de servico: %w", err)
	}
	var conta contaServico
	if err := json.Unmarshal(dados, &conta); err != nil {
		return nil, fmt.Errorf("push: conta de servico invalida: %w", err)
	}
	projectID := strings.TrimSpace(o.ProjectID)
	if projectID == "" {
		projectID = strings.TrimSpace(conta.ProjectID)
	}
	if projectID == "" || strings.TrimSpace(conta.ClientEmail) == "" || strings.TrimSpace(conta.PrivateKey) == "" {
		return nil, errors.New("push: conta de servico sem project_id, client_email ou private_key")
	}
	chave, err := interpretarChavePrivada(conta.PrivateKey)
	if err != nil {
		return nil, err
	}
	tokenURI := strings.TrimSpace(conta.TokenURI)
	if tokenURI == "" {
		tokenURI = fcmTokenURIPadrao
	}
	apiURL := strings.TrimRight(strings.TrimSpace(o.APIURL), "/")
	if apiURL == "" {
		apiURL = fcmAPIURLPadrao
	}
	clienteHTTP := o.HTTPClient
	if clienteHTTP == nil {
		clienteHTTP = &http.Client{Timeout: fcmTimeoutPadrao}
	}
	agora := o.Agora
	if agora == nil {
		agora = time.Now
	}
	return &ClienteFCM{
		projectID:   projectID,
		clientEmail: strings.TrimSpace(conta.ClientEmail),
		chave:       chave,
		tokenURI:    tokenURI,
		apiURL:      apiURL,
		http:        clienteHTTP,
		agora:       agora,
	}, nil
}

// Configurado informa se o cliente FCM tem project_id e chave privada válidos.
func (c *ClienteFCM) Configurado() bool {
	return c != nil && c.projectID != "" && c.chave != nil
}

func interpretarChavePrivada(pemTexto string) (*rsa.PrivateKey, error) {
	bloco, _ := pem.Decode([]byte(pemTexto))
	if bloco == nil {
		return nil, errors.New("push: private_key nao esta em PEM")
	}
	if chave, err := x509.ParsePKCS8PrivateKey(bloco.Bytes); err == nil {
		rsaChave, ok := chave.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("push: private_key nao e RSA")
		}
		return rsaChave, nil
	}
	if chave, err := x509.ParsePKCS1PrivateKey(bloco.Bytes); err == nil {
		return chave, nil
	}
	return nil, errors.New("push: private_key RSA invalida")
}

// tokenAcesso obtém (ou reutiliza) o access token OAuth2 da conta de serviço.
func (c *ClienteFCM) tokenAcesso(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.acesso != "" && c.agora().Add(fcmMargemToken).Before(c.expira) {
		token := c.acesso
		c.mu.Unlock()
		return token, nil
	}
	c.mu.Unlock()

	agora := c.agora()
	header := base64url([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, err := json.Marshal(map[string]any{
		"iss":   c.clientEmail,
		"scope": fcmEscopo,
		"aud":   c.tokenURI,
		"iat":   agora.Unix(),
		"exp":   agora.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	conteudo := header + "." + base64url(claims)
	resumo := sha256.Sum256([]byte(conteudo))
	assinatura, err := rsa.SignPKCS1v15(rand.Reader, c.chave, crypto.SHA256, resumo[:])
	if err != nil {
		return "", fmt.Errorf("push: assinar jwt: %w", err)
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", conteudo+"."+base64url(assinatura))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("push: oauth do fcm falhou: %w", err)
	}
	defer resp.Body.Close()
	dados, _ := io.ReadAll(io.LimitReader(resp.Body, fcmLimiteResposta))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("push: oauth do fcm respondeu %d: %s", resp.StatusCode, strings.TrimSpace(string(dados)))
	}
	var tokens struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(dados, &tokens); err != nil || strings.TrimSpace(tokens.AccessToken) == "" {
		return "", errors.New("push: oauth do fcm sem access_token")
	}
	validade := time.Duration(tokens.ExpiresIn) * time.Second
	if validade <= 0 {
		validade = 5 * time.Minute
	}
	c.mu.Lock()
	c.acesso = tokens.AccessToken
	c.expira = agora.Add(validade)
	c.mu.Unlock()
	return tokens.AccessToken, nil
}

// Enviar entrega uma notificação (título, corpo e dados) ao token via FCM HTTP v1.
func (c *ClienteFCM) Enviar(ctx context.Context, token, titulo, corpo string, dados map[string]string) error {
	if !c.Configurado() {
		return errors.New("push: cliente fcm nao configurado")
	}
	acesso, err := c.tokenAcesso(ctx)
	if err != nil {
		return err
	}
	mensagem := map[string]any{"token": token}
	if titulo != "" || corpo != "" {
		notificacao := map[string]string{}
		if titulo != "" {
			notificacao["title"] = titulo
		}
		if corpo != "" {
			notificacao["body"] = corpo
		}
		mensagem["notification"] = notificacao
	}
	if len(dados) > 0 {
		limpos := make(map[string]string, len(dados))
		for chave, valor := range dados {
			if chave != "" && valor != "" {
				limpos[chave] = valor
			}
		}
		if len(limpos) > 0 {
			mensagem["data"] = limpos
		}
	}
	corpoJSON, err := json.Marshal(map[string]any{"message": mensagem})
	if err != nil {
		return err
	}
	alvo := fmt.Sprintf("%s/v1/projects/%s/messages:send", c.apiURL, url.PathEscape(c.projectID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, alvo, bytes.NewReader(corpoJSON))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+acesso)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("push: envio ao fcm falhou: %w", err)
	}
	defer resp.Body.Close()
	dadosResp, _ := io.ReadAll(io.LimitReader(resp.Body, fcmLimiteResposta))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if tokenInvalido(resp.StatusCode, dadosResp) {
		return ErrTokenInvalido
	}
	return fmt.Errorf("push: fcm respondeu %d: %s", resp.StatusCode, strings.TrimSpace(string(dadosResp)))
}

// tokenInvalido reconhece as respostas do FCM que indicam token desregistrado/inválido.
func tokenInvalido(status int, corpo []byte) bool {
	if status == http.StatusNotFound {
		return true
	}
	if status != http.StatusBadRequest {
		return false
	}
	texto := strings.ToUpper(string(corpo))
	return strings.Contains(texto, "UNREGISTERED") || strings.Contains(texto, "INVALID_ARGUMENT") || strings.Contains(texto, "REGISTRATION TOKEN")
}

func base64url(dados []byte) string { return base64.RawURLEncoding.EncodeToString(dados) }

// Package llm conversa com o Ollama (LLM local) pela API HTTP dele.
// O cliente não conhece regras de negócio: recebe mensagens no formato de chat
// (papéis system/user/assistant) e devolve o texto gerado pelo modelo.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Papéis aceitos pela API de chat do Ollama.
const (
	PapelSistema    = "system"
	PapelUsuario    = "user"
	PapelAssistente = "assistant"
)

// Padrões do cliente.
const (
	URLPadrao             = "http://localhost:11434"
	TimeoutPadrao         = 90 * time.Second
	TentativasPadrao      = 2
	EsperaEntreTentativas = 250 * time.Millisecond
	TemperaturaPadrao     = 0.4
	NumPredictPadrao      = 600
	NumCtxPadrao          = 8192
	maxCorpoResposta      = 4 << 20
)

// Erros do pacote llm.
var (
	ErrNaoConfigurado = errors.New("llm: modelo nao configurado")
	ErrRespostaVazia  = errors.New("llm: resposta vazia do modelo")
)

// Mensagem é um turno da conversa enviado ao modelo.
type Mensagem struct {
	Papel    string `json:"role"`
	Conteudo string `json:"content"`
}

// Opcao ajusta o comportamento do cliente.
type Opcao func(*Client)

// ComTimeout define o tempo máximo total de cada tentativa de chat.
func ComTimeout(d time.Duration) Opcao {
	return func(c *Client) {
		if d > 0 {
			c.http.Timeout = d
		}
	}
}

// ComTentativas define o número total de tentativas (mínimo 1) e a espera entre elas.
func ComTentativas(total int, espera time.Duration) Opcao {
	return func(c *Client) {
		if total > 0 {
			c.maxTentativas = total
		}
		if espera >= 0 {
			c.espera = espera
		}
	}
}

// ComTemperatura define a temperatura da geração (0 = mais determinístico).
func ComTemperatura(t float64) Opcao {
	return func(c *Client) {
		if t >= 0 {
			c.temperatura = t
		}
	}
}

// Client fala com o Ollama em um servidor e um modelo fixos.
type Client struct {
	baseURL       string
	modelo        string
	http          *http.Client
	maxTentativas int
	espera        time.Duration
	temperatura   float64
	numPredict    int
	numCtx        int
}

// Novo cria um cliente do Ollama. Sem OLLAMA_URL usa http://localhost:11434.
func Novo(baseURL, modelo string, opcoes ...Opcao) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = URLPadrao
	}
	c := &Client{
		baseURL:       base,
		modelo:        strings.TrimSpace(modelo),
		http:          &http.Client{Timeout: TimeoutPadrao},
		maxTentativas: TentativasPadrao,
		espera:        EsperaEntreTentativas,
		temperatura:   TemperaturaPadrao,
		numPredict:    NumPredictPadrao,
		numCtx:        NumCtxPadrao,
	}
	for _, opcao := range opcoes {
		if opcao != nil {
			opcao(c)
		}
	}
	return c
}

// Modelo devolve o modelo configurado no cliente.
func (c *Client) Modelo() string { return c.modelo }

// URL devolve a URL base do Ollama usada pelo cliente.
func (c *Client) URL() string { return c.baseURL }

type requisicaoChat struct {
	Modelo    string         `json:"model"`
	Mensagens []Mensagem     `json:"messages"`
	Stream    bool           `json:"stream"`
	Opcoes    map[string]any `json:"options"`
}

type respostaChat struct {
	Modelo  string `json:"model"`
	Message struct {
		Papel    string `json:"role"`
		Conteudo string `json:"content"`
	} `json:"message"`
	Done  bool   `json:"done"`
	Error string `json:"error"`
}

// Chat envia as mensagens ao modelo (stream desativado) e devolve o texto da resposta.
// Falhas transitórias (rede ou HTTP 5xx) são repetidas até o número de tentativas configurado;
// HTTP 4xx e respostas vazias retornam erro sem repetir.
func (c *Client) Chat(ctx context.Context, mensagens []Mensagem) (string, error) {
	if c == nil || c.modelo == "" {
		return "", ErrNaoConfigurado
	}
	if len(mensagens) == 0 {
		return "", errors.New("llm: nenhuma mensagem informada")
	}

	corpo, err := json.Marshal(requisicaoChat{
		Modelo:    c.modelo,
		Mensagens: mensagens,
		Stream:    false,
		Opcoes: map[string]any{
			"temperature": c.temperatura,
			"num_predict": c.numPredict,
			"num_ctx":     c.numCtx,
		},
	})
	if err != nil {
		return "", fmt.Errorf("llm: falha ao serializar requisicao: %w", err)
	}

	total := c.maxTentativas
	if total < 1 {
		total = 1
	}
	var ultimoErro error
	for tentativa := 1; tentativa <= total; tentativa++ {
		texto, repetivel, err := c.umaTentativa(ctx, corpo)
		if err == nil {
			return texto, nil
		}
		ultimoErro = err
		if !repetivel || tentativa == total || ctx.Err() != nil {
			break
		}
		if c.espera > 0 {
			timer := time.NewTimer(c.espera)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ultimoErro
			case <-timer.C:
			}
		}
	}
	return "", ultimoErro
}

// umaTentativa faz um POST /api/chat e informa se o erro vale uma nova tentativa.
func (c *Client) umaTentativa(ctx context.Context, corpo []byte) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(corpo))
	if err != nil {
		return "", false, fmt.Errorf("llm: URL do Ollama invalida: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", true, fmt.Errorf("llm: falha ao chamar o Ollama: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	conteudo, err := io.ReadAll(io.LimitReader(resp.Body, maxCorpoResposta))
	if err != nil {
		return "", true, fmt.Errorf("llm: falha ao ler a resposta do Ollama: %w", err)
	}

	if resp.StatusCode >= 500 {
		return "", true, fmt.Errorf("llm: Ollama respondeu %d: %s", resp.StatusCode, resumirTexto(string(conteudo)))
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("llm: Ollama respondeu %d: %s", resp.StatusCode, resumirTexto(string(conteudo)))
	}

	var saida respostaChat
	if err := json.Unmarshal(conteudo, &saida); err != nil {
		return "", false, fmt.Errorf("llm: resposta invalida do Ollama: %w", err)
	}
	if saida.Error != "" {
		return "", false, fmt.Errorf("llm: Ollama retornou erro: %s", resumirTexto(saida.Error))
	}
	texto := strings.TrimSpace(saida.Message.Conteudo)
	if texto == "" {
		return "", false, ErrRespostaVazia
	}
	return texto, false, nil
}

type respostaTags struct {
	Models []struct {
		Name string `json:"name"`
	} `json:"models"`
}

// Modelos lista os modelos instalados no Ollama (GET /api/tags).
func (c *Client) Modelos(ctx context.Context) ([]string, error) {
	if c == nil {
		return nil, ErrNaoConfigurado
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, fmt.Errorf("llm: URL do Ollama invalida: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("llm: falha ao consultar o Ollama: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	conteudo, err := io.ReadAll(io.LimitReader(resp.Body, maxCorpoResposta))
	if err != nil {
		return nil, fmt.Errorf("llm: falha ao ler a resposta do Ollama: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("llm: Ollama respondeu %d: %s", resp.StatusCode, resumirTexto(string(conteudo)))
	}
	var tags respostaTags
	if err := json.Unmarshal(conteudo, &tags); err != nil {
		return nil, fmt.Errorf("llm: resposta invalida do Ollama: %w", err)
	}
	nomes := make([]string, 0, len(tags.Models))
	for _, m := range tags.Models {
		if nome := strings.TrimSpace(m.Name); nome != "" {
			nomes = append(nomes, nome)
		}
	}
	return nomes, nil
}

// PossuiModelo informa se o modelo configurado está instalado no Ollama.
// O nome sem tag (ex.: "llama3.1") equivale a ":latest".
func (c *Client) PossuiModelo(ctx context.Context) (bool, error) {
	if c == nil || c.modelo == "" {
		return false, ErrNaoConfigurado
	}
	modelos, err := c.Modelos(ctx)
	if err != nil {
		return false, err
	}
	alvo := c.modelo
	for _, instalado := range modelos {
		if instalado == alvo {
			return true, nil
		}
		if !strings.Contains(alvo, ":") && strings.TrimSuffix(instalado, ":latest") == alvo {
			return true, nil
		}
	}
	return false, nil
}

func resumirTexto(texto string) string {
	limpo := strings.Join(strings.Fields(texto), " ")
	if runas := []rune(limpo); len(runas) > 200 {
		limpo = string(runas[:200]) + "…"
	}
	if limpo == "" {
		return "(sem detalhes)"
	}
	return limpo
}

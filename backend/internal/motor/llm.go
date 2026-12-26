package motor

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/llm"
)

const (
	timeoutLLMPadrao       = 90 * time.Second
	maxConteudoHistorico   = 2000
	limiteItensCombinacoes = 12 // acima disso não vale expandir todas as somas
)

// Gerador é o provedor de texto do LLM (em produção, *llm.Client do Ollama).
type Gerador interface {
	Chat(ctx context.Context, mensagens []llm.Mensagem) (string, error)
}

// LLM responde usando o LLM local e cai no Deterministico quando ele falha
// ou quando a resposta viola os dados do agente (preço/link inventado).
type LLM struct {
	gerador  Gerador
	fallback Respondedor
	logger   *slog.Logger
	timeout  time.Duration
}

// NovoLLM cria o respondedor com LLM local e fallback determinístico.
func NovoLLM(gerador Gerador, logger *slog.Logger) *LLM {
	if logger == nil {
		logger = slog.Default()
	}
	return &LLM{
		gerador:  gerador,
		fallback: Deterministico{},
		logger:   logger,
		timeout:  timeoutLLMPadrao,
	}
}

// Responder monta o prompt (persona, regras, catálogo, manual e histórico),
// chama o LLM e valida a resposta antes de devolvê-la.
func (l *LLM) Responder(ctx context.Context, c Contexto, mensagem string) (string, error) {
	if l == nil || l.gerador == nil {
		return l.responderFallback(ctx, c, mensagem)
	}
	texto := strings.TrimSpace(mensagem)
	if texto == "" {
		// Saudação inicial sempre pelo determinístico: lista de preços exata.
		return l.responderFallback(ctx, c, mensagem)
	}

	mensagens := montarMensagens(c, texto)
	timeout := l.timeout
	if timeout <= 0 {
		timeout = timeoutLLMPadrao
	}
	ctxLLM, cancelar := context.WithTimeout(ctx, timeout)
	resposta, err := l.chamar(ctxLLM, mensagens)
	cancelar()

	if err != nil {
		l.logger.Warn("llm indisponivel; usando fallback deterministico",
			"agente", c.AgenteNome, "err", err)
		return l.responderFallback(ctx, c, mensagem)
	}
	resposta = SanitizarRespostaLLM(resposta)
	if resposta == "" {
		l.logger.Warn("llm devolveu resposta vazia; usando fallback deterministico",
			"agente", c.AgenteNome)
		return l.responderFallback(ctx, c, mensagem)
	}
	if motivo := violacaoDados(resposta, c); motivo != "" {
		l.logger.Warn("resposta do llm descartada; usando fallback deterministico",
			"agente", c.AgenteNome, "motivo", motivo)
		return l.responderFallback(ctx, c, mensagem)
	}
	return resposta, nil
}

// chamar isola pânicos de Geradores de terceiros como erro.
func (l *LLM) chamar(ctx context.Context, mensagens []llm.Mensagem) (resposta string, err error) {
	defer func() {
		if r := recover(); r != nil {
			resposta = ""
			err = fmt.Errorf("llm: panico no gerador: %v", r)
		}
	}()
	return l.gerador.Chat(ctx, mensagens)
}

func (l *LLM) responderFallback(ctx context.Context, c Contexto, mensagem string) (string, error) {
	if l != nil && l.fallback != nil {
		return l.fallback.Responder(ctx, c, mensagem)
	}
	return Deterministico{}.Responder(ctx, c, mensagem)
}

// montarMensagens monta [sistema, histórico..., mensagem atual] para a API de chat.
func montarMensagens(c Contexto, mensagem string) []llm.Mensagem {
	historico := c.Historico
	if len(historico) > conversa.JanelaTurnos {
		historico = historico[len(historico)-conversa.JanelaTurnos:]
	}
	mensagens := make([]llm.Mensagem, 0, len(historico)+2)
	mensagens = append(mensagens, llm.Mensagem{
		Papel:    llm.PapelSistema,
		Conteudo: montarPromptSistema(c),
	})
	for _, m := range historico {
		conteudo := strings.TrimSpace(m.Conteudo)
		if conteudo == "" {
			continue
		}
		var papel string
		switch m.Direcao {
		case conversa.DirecaoEntrada:
			papel = llm.PapelUsuario
		case conversa.DirecaoSaida:
			papel = llm.PapelAssistente
		default:
			continue
		}
		if utf8.RuneCountInString(conteudo) > maxConteudoHistorico {
			conteudo = string([]rune(conteudo)[:maxConteudoHistorico])
		}
		mensagens = append(mensagens, llm.Mensagem{Papel: papel, Conteudo: conteudo})
	}
	mensagens = append(mensagens, llm.Mensagem{
		Papel:    llm.PapelUsuario,
		Conteudo: mensagem,
	})
	return mensagens
}

var (
	blocoPensamento   = regexp.MustCompile("(?s)\\x3cthink\\x3e.*?\\x3c/think\\x3e")
	quebrasExcesso    = regexp.MustCompile(`\n{3,}`)
	valorEmReais      = regexp.MustCompile(`(?i)R\$\s*(\d{1,3}(?:\.\d{3})+|\d+)(?:,(\d{1,2}))?`)
	linkNaResposta    = regexp.MustCompile(`(?i)https?://[^\s<>"']+`)
	linkWhatsAppSolto = regexp.MustCompile(`(?i)\bwa\.me/(\d+)`)
)

// SanitizarRespostaLLM limpa artefatos comuns de modelos locais:
// blocos de raciocínio, aspas envolvendo toda a resposta e quebras excessivas.
func SanitizarRespostaLLM(texto string) string {
	limpo := blocoPensamento.ReplaceAllString(texto, "")
	limpo = strings.ReplaceAll(limpo, "\r\n", "\n")
	limpo = strings.TrimSpace(limpo)
	for _, par := range [][2]string{{"\"", "\""}, {"“", "”"}, {"'", "'"}} {
		if len(limpo) >= 2 && strings.HasPrefix(limpo, par[0]) && strings.HasSuffix(limpo, par[1]) {
			limpo = strings.TrimSpace(limpo[len(par[0]) : len(limpo)-len(par[1])])
		}
	}
	limpo = quebrasExcesso.ReplaceAllString(limpo, "\n\n")
	return strings.TrimSpace(limpo)
}

// violacaoDados confere se a resposta do LLM só usa preços do catálogo (ou somas
// de itens ativos) e links cadastrados (catálogo e WhatsApp de transferência).
// Devolve o motivo da violação ou "" se a resposta estiver dentro dos dados.
func violacaoDados(resposta string, c Contexto) string {
	itens := itensAtivos(c.Itens)

	if valores := valorEmReais.FindAllStringSubmatch(resposta, -1); len(valores) > 0 {
		permitidos := precosPermitidos(itens)
		for _, achado := range valores {
			centavos, ok := parseReais(achado[1], achado[2])
			if !ok || !permitidos[centavos] {
				return fmt.Sprintf("valor fora do catalogo: %q", achado[0])
			}
		}
	}

	transferencia := linkWhatsApp(c.WhatsAppTransferencia)
	if achados := linkWhatsAppSolto.FindAllStringSubmatch(resposta, -1); len(achados) > 0 {
		digitosTransferencia := ""
		if transferencia != "" {
			digitosTransferencia = strings.TrimPrefix(transferencia, "https://wa.me/")
		}
		for _, achado := range achados {
			if digitosTransferencia == "" || achado[1] != digitosTransferencia {
				return fmt.Sprintf("link de WhatsApp fora dos dados: %q", achado[0])
			}
		}
	}

	if achados := linkNaResposta.FindAllString(resposta, -1); len(achados) > 0 {
		permitidos := linksPermitidos(c, transferencia)
		for _, achado := range achados {
			link := strings.TrimRight(strings.TrimRight(achado, ".,;:!?)>]}"), "/")
			if !permitidos[strings.ToLower(link)] {
				return fmt.Sprintf("link fora do cadastro: %q", achado)
			}
		}
	}
	return ""
}

// precosPermitidos contém os preços dos itens ativos e as somas de combinações deles.
func precosPermitidos(itens []catalogo.Item) map[int64]bool {
	permitidos := map[int64]bool{}
	n := len(itens)
	if n == 0 {
		return permitidos
	}
	if n > limiteItensCombinacoes {
		for _, item := range itens {
			permitidos[item.PrecoCentavos] = true
		}
		return permitidos
	}
	// Programação dinâmica sobre as somas possíveis (inclui o total de cada subconjunto).
	somas := map[int64]bool{0: true}
	for _, item := range itens {
		novas := make([]int64, 0, len(somas))
		for soma := range somas {
			novas = append(novas, soma+item.PrecoCentavos)
		}
		for _, soma := range novas {
			somas[soma] = true
		}
	}
	for soma := range somas {
		if soma > 0 {
			permitidos[soma] = true
		}
	}
	return permitidos
}

// parseReais converte a parte inteira e os centavos capturados pela regex em centavos.
func parseReais(inteiro, centavos string) (int64, bool) {
	reais, err := strconv.ParseInt(strings.ReplaceAll(inteiro, ".", ""), 10, 64)
	if err != nil {
		return 0, false
	}
	var resto int64
	switch len(centavos) {
	case 0:
		resto = 0
	case 1:
		digito, err := strconv.ParseInt(centavos, 10, 64)
		if err != nil {
			return 0, false
		}
		resto = digito * 10
	default:
		digito, err := strconv.ParseInt(centavos, 10, 64)
		if err != nil {
			return 0, false
		}
		resto = digito
	}
	if reais > 1_000_000_000_000 {
		return 0, false
	}
	return reais*100 + resto, true
}

func linksPermitidos(c Contexto, transferencia string) map[string]bool {
	permitidos := map[string]bool{}
	if transferencia != "" {
		permitidos[strings.ToLower(transferencia)] = true
	}
	for _, item := range itensAtivos(c.Itens) {
		link := strings.TrimRight(strings.TrimSpace(item.Link), "/")
		if link != "" {
			permitidos[strings.ToLower(link)] = true
		}
	}
	return permitidos
}

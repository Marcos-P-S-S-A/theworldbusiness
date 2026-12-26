// Package motor orquestra a resposta dos agentes de IA.
// O respondedor principal usa o LLM local via Ollama (internal/llm) quando
// há modelo configurado; o Deterministico (catálogo + regras) é o fallback.
package motor

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
)

// Contexto reúne tudo que o respondedor precisa saber sobre o agente no momento.
type Contexto struct {
	AgenteNome            string
	Apresentacao          string
	EmpresaNome           string
	Regras                agente.Regras
	Itens                 []catalogo.Item
	WhatsAppTransferencia string
	NomeResponsavel       string
	// ManualNome é o nome do PDF enviado pela empresa; ManualTexto é o trecho
	// extraído do PDF (vazio se não houver manual ou se for digitalizado).
	ManualNome  string
	ManualTexto string
	Historico   []conversa.Mensagem
}

// Respondedor gera a resposta do agente para uma mensagem.
type Respondedor interface {
	Responder(ctx context.Context, c Contexto, mensagem string) (string, error)
}

// Deterministico responde apenas com os dados do catálogo e regras do agente.
type Deterministico struct{}

// Responder monta saudação, cotação e encaminhamento sem depender de LLM.
func (Deterministico) Responder(_ context.Context, c Contexto, mensagem string) (string, error) {
	nomeAgente := strings.TrimSpace(c.AgenteNome)
	if nomeAgente == "" {
		nomeAgente = "assistente virtual"
	}
	itens := itensAtivos(c.Itens)
	transferencia := linkWhatsApp(c.WhatsAppTransferencia)

	texto := strings.TrimSpace(mensagem)
	if texto == "" {
		return saudacao(c, nomeAgente, itens, transferencia), nil
	}

	normalizada := catalogo.Normalizar(texto)

	var citados []catalogo.Item
	for _, item := range itens {
		nomeItem := item.NomeNormalizado
		if nomeItem == "" {
			nomeItem = catalogo.Normalizar(item.Nome)
		}
		if nomeItem != "" && contemFrase(normalizada, nomeItem) {
			citados = append(citados, item)
		}
	}
	if len(citados) > 0 {
		return orcamento(nomeAgente, citados), nil
	}

	if transferencia != "" && contemAlguma(normalizada, gatilhosAtendente) {
		return fmt.Sprintf("Para falar com um atendente humano, chame no WhatsApp: %s", transferencia), nil
	}

	if contemAlguma(normalizada, gatilhosPreco) {
		if len(itens) == 0 {
			return "No momento não tenho itens cadastrados para consultar. Posso ajudar com mais alguma coisa?", nil
		}
		return "Claro! Estes são nossos valores:\n" + listaPrecos(itens), nil
	}

	if len(itens) > 0 {
		resposta := fmt.Sprintf("Sou o %s. Posso ajudar com os itens abaixo — é só me dizer o nome do item que você procura ou perguntar o valor.", nomeAgente)
		resposta += "\n" + listaPrecos(itens)
		if transferencia != "" {
			resposta += "\n\nSe preferir falar com uma pessoa, chame no WhatsApp: " + transferencia
		}
		return resposta, nil
	}

	if transferencia != "" {
		return fmt.Sprintf("Sou o %s. Para falar com um atendente humano, chame no WhatsApp: %s", nomeAgente, transferencia), nil
	}
	return fmt.Sprintf("Sou o %s. Como posso ajudar?", nomeAgente), nil
}

var gatilhosAtendente = []string{
	"atendente", "atendentes", "humano", "pessoa", "falar com alguem", "suporte",
}

var gatilhosPreco = []string{
	"preco", "precos", "valor", "valores", "quanto custa", "quanto e", "tabela",
	"orcamento", "servicos", "produtos", "cardapio", "catalogo",
}

func saudacao(c Contexto, nomeAgente string, itens []catalogo.Item, transferencia string) string {
	partes := make([]string, 0, 3)
	if apresentacao := strings.TrimSpace(c.Apresentacao); apresentacao != "" {
		partes = append(partes, apresentacao)
	}
	empresa := strings.TrimSpace(c.EmpresaNome)
	if empresa == "" {
		empresa = "nossa empresa"
	}
	partes = append(partes, fmt.Sprintf("Olá! Sou %s, assistente virtual de %s.", nomeAgente, empresa))
	if len(itens) > 0 {
		partes = append(partes, "Confira nossos itens:\n"+listaPrecos(itens))
	}
	if transferencia != "" {
		partes = append(partes, "Se quiser falar com uma pessoa, chame no WhatsApp: "+transferencia)
	}
	return strings.Join(partes, "\n\n")
}

func orcamento(nomeAgente string, itens []catalogo.Item) string {
	linhas := []string{fmt.Sprintf("Claro! Segue o orçamento com o %s:", nomeAgente)}
	var total int64
	for _, item := range itens {
		total += item.PrecoCentavos
		linha := fmt.Sprintf("- %s: %s", item.Nome, FormatoReais(item.PrecoCentavos))
		if descricao := descricaoDuracao(item); descricao != "" {
			linha += " (" + descricao + ")"
		}
		if link := strings.TrimSpace(item.Link); link != "" {
			linha += " — " + link
		}
		linhas = append(linhas, linha)
	}
	if len(itens) > 1 {
		linhas = append(linhas, "Total: "+FormatoReais(total))
	}
	return strings.Join(linhas, "\n")
}

func listaPrecos(itens []catalogo.Item) string {
	linhas := make([]string, 0, len(itens))
	for _, item := range itens {
		linha := fmt.Sprintf("- %s: %s", item.Nome, FormatoReais(item.PrecoCentavos))
		linhas = append(linhas, linha)
	}
	return strings.Join(linhas, "\n")
}

func descricaoDuracao(item catalogo.Item) string {
	if item.Duracao == nil || *item.Duracao <= 0 || item.DuracaoUnidade == "" {
		return ""
	}
	quantidade := *item.Duracao
	switch item.DuracaoUnidade {
	case catalogo.UnidadeDia:
		rotulo := plural(quantidade, "dia", "dias")
		if item.Tipo == catalogo.TipoProdutoVirtual {
			return fmt.Sprintf("acesso por %d %s", quantidade, rotulo)
		}
		return fmt.Sprintf("duração: %d %s", quantidade, rotulo)
	case catalogo.UnidadeHora:
		return fmt.Sprintf("duração: %d %s", quantidade, plural(quantidade, "hora", "horas"))
	default:
		return fmt.Sprintf("duração: %d min", quantidade)
	}
}

func plural(quantidade int, singular, pluralForma string) string {
	if quantidade == 1 {
		return singular
	}
	return pluralForma
}

func itensAtivos(itens []catalogo.Item) []catalogo.Item {
	ativos := make([]catalogo.Item, 0, len(itens))
	for _, item := range itens {
		if item.Ativo {
			ativos = append(ativos, item)
		}
	}
	return ativos
}

// FormatoReais formata centavos no padrão brasileiro (ex.: R$ 1.234,56).
func FormatoReais(centavos int64) string {
	sinal := ""
	if centavos < 0 {
		sinal = "-"
		centavos = -centavos
	}
	reais := centavos / 100
	resto := centavos % 100
	inteiro := strconv.FormatInt(reais, 10)
	var b strings.Builder
	for i, r := range inteiro {
		if i > 0 && (len(inteiro)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%sR$ %s,%02d", sinal, b.String(), resto)
}

// linkWhatsApp monta o link direto wa.me a partir dos dígitos do número informado.
func linkWhatsApp(numero string) string {
	var digitos strings.Builder
	for _, r := range numero {
		if r >= '0' && r <= '9' {
			digitos.WriteRune(r)
		}
	}
	if digitos.Len() == 0 {
		return ""
	}
	return "https://wa.me/" + digitos.String()
}

func contemFrase(textoNormalizado, fraseNormalizada string) bool {
	if fraseNormalizada == "" {
		return false
	}
	return strings.Contains(" "+textoNormalizado+" ", " "+fraseNormalizada+" ")
}

func contemAlguma(textoNormalizado string, frases []string) bool {
	for _, frase := range frases {
		if contemFrase(textoNormalizado, frase) {
			return true
		}
	}
	return false
}

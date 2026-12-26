package motor

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/llm"
)

// Tags de raciocínio de alguns modelos (ex.: DeepSeek R1), montadas por escape
// para não serem confundidas com marcação.
const (
	abreThink  = "\x3cthink\x3e"
	fechaThink = "\x3c/think\x3e"
)

func loggerMudo() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func contextoCompleto() Contexto {
	c := contextoBase()
	c.Regras = agente.Regras{
		RealizaAgendamentos: true,
		Modalidades:         []string{agente.ModalidadeLocalAtendimento, agente.ModalidadeAtendimentosOnline},
		GerenciaAgenda:      true,
		DiasFuncionamento:   []int{0, 5},
		HorariosPorDia: map[string]agente.HorarioDia{
			"0": {Abertura: "09:00", Fechamento: "18:00", IntervaloInicio: "12:00", IntervaloFim: "13:00"},
			"5": {Abertura: "08:00", Fechamento: "12:00"},
		},
		VendeProdutos: true,
		TiposProduto:  []string{agente.TipoProdutoFisico, agente.TipoProdutoVirtual},
		RegrasLimite:  "Nunca dê desconto.",
	}
	c.NomeResponsavel = "Zé"
	c.ManualNome = "Manual da Barbearia.pdf"
	c.ManualTexto = "Sábado o atendimento termina ao meio-dia."
	return c
}

type geradorFake struct {
	chamadas  int
	mensagens []llm.Mensagem
	resposta  string
	err       error
	panicar   bool
}

func (g *geradorFake) Chat(_ context.Context, mensagens []llm.Mensagem) (string, error) {
	g.chamadas++
	g.mensagens = append([]llm.Mensagem(nil), mensagens...)
	if g.panicar {
		panic("falha simulada")
	}
	return g.resposta, g.err
}

func TestPromptIncluiDadosDoAgente(t *testing.T) {
	prompt := montarPromptSistema(contextoCompleto())
	for _, trecho := range []string{
		"Você é Bia, assistente virtual de Barbearia do Zé.",
		"Apresentação: Bem-vindo à Barbearia do Zé!",
		"modalidades: no local de atendimento, atendimento online",
		"Segunda-feira: 09:00 às 18:00 (intervalo 12:00 às 13:00)",
		"Sábado: 08:00 às 12:00",
		"tipos: produto físico, produto virtual",
		"Nunca dê desconto.",
		"- Corte Degradê — serviço — R$ 45,00 — duração: 30 min",
		"- Curso de Barba — produto virtual — R$ 99,70 — acesso por 7 dias — link: https://exemplo.com/curso",
		"- Pomada Modeladora — produto físico — R$ 39,90",
		"Manual da Barbearia.pdf",
		"Sábado o atendimento termina ao meio-dia.",
		"https://wa.me/5511988887777",
		"responsável: Zé",
	} {
		if !strings.Contains(prompt, trecho) {
			t.Errorf("prompt deveria conter %q:\n%s", trecho, prompt)
		}
	}
	if strings.Contains(prompt, "Serviço Desativado") {
		t.Error("item inativo não pode entrar no prompt")
	}
}

func TestPromptSemDadosEEspecialidades(t *testing.T) {
	prompt := montarPromptSistema(Contexto{})
	for _, trecho := range []string{
		"Você é assistente virtual, assistente virtual de a empresa.",
		"Agendamentos/atendimentos: não realiza agendamentos.",
		"Vendas de produtos: não vende produtos.",
		"Nenhum item cadastrado no catálogo.",
		"Nenhum manual enviado pela empresa.",
		"Não há WhatsApp de transferência configurado.",
	} {
		if !strings.Contains(prompt, trecho) {
			t.Errorf("prompt mínimo deveria conter %q:\n%s", trecho, prompt)
		}
	}

	c := contextoBase()
	c.ManualNome = "digitalizado.pdf"
	c.Regras = agente.Regras{GerenciaAgenda: true}
	prompt = montarPromptSistema(c)
	if !strings.Contains(prompt, "sem texto extraível") {
		t.Errorf("manual sem texto deveria ser sinalizado:\n%s", prompt)
	}
}

func TestLLMUsaRespostaDoModelo(t *testing.T) {
	gerador := &geradorFake{resposta: "Temos o Corte Degradê por R$ 45,00."}
	resposta, err := NovoLLM(gerador, loggerMudo()).Responder(context.Background(), contextoCompleto(), "Quanto custa o corte?")
	if err != nil {
		t.Fatalf("Responder: %v", err)
	}
	if resposta != "Temos o Corte Degradê por R$ 45,00." {
		t.Fatalf("resposta = %q", resposta)
	}
	if gerador.chamadas != 1 || len(gerador.mensagens) != 2 {
		t.Fatalf("chamadas=%d mensagens=%d", gerador.chamadas, len(gerador.mensagens))
	}
	if gerador.mensagens[0].Papel != llm.PapelSistema || !strings.Contains(gerador.mensagens[0].Conteudo, "Corte Degradê") {
		t.Errorf("primeira mensagem deveria ser o prompt do sistema: %+v", gerador.mensagens[0].Papel)
	}
	if gerador.mensagens[1].Papel != llm.PapelUsuario || gerador.mensagens[1].Conteudo != "Quanto custa o corte?" {
		t.Errorf("última mensagem = %+v", gerador.mensagens[1])
	}
}

func TestLLMIncluiHistoricoNaJanelaDeTurnos(t *testing.T) {
	gerador := &geradorFake{resposta: "Claro!"}
	historico := make([]conversa.Mensagem, 0, 46)
	for i := 0; i < 45; i++ {
		direcao := conversa.DirecaoEntrada
		if i%2 == 1 {
			direcao = conversa.DirecaoSaida
		}
		historico = append(historico, conversa.Mensagem{Direcao: direcao, Conteudo: "msg " + string(rune('A'+i%26))})
	}
	historico = append(historico, conversa.Mensagem{Direcao: "desconhecida", Conteudo: "ignorar"})
	c := contextoCompleto()
	c.Historico = historico

	if _, err := NovoLLM(gerador, loggerMudo()).Responder(context.Background(), c, "pergunta atual"); err != nil {
		t.Fatalf("Responder: %v", err)
	}
	// 1 sistema + 39 do histórico (das 46, entram as 40 últimas; uma tem direção
	// inválida e é descartada) + 1 atual = 41.
	if len(gerador.mensagens) != 41 {
		t.Fatalf("mensagens = %d, quer 41", len(gerador.mensagens))
	}
	if gerador.mensagens[0].Papel != llm.PapelSistema {
		t.Errorf("primeira mensagem deveria ser system")
	}
	if gerador.mensagens[1].Papel != llm.PapelUsuario || gerador.mensagens[2].Papel != llm.PapelAssistente {
		t.Errorf("papéis do histórico = %q, %q", gerador.mensagens[1].Papel, gerador.mensagens[2].Papel)
	}
	ultima := gerador.mensagens[len(gerador.mensagens)-1]
	if ultima.Papel != llm.PapelUsuario || ultima.Conteudo != "pergunta atual" {
		t.Errorf("última mensagem = %+v", ultima)
	}
}

func TestLLMFallbackEmErroPanicoOuVazio(t *testing.T) {
	c := contextoBase()
	casos := map[string]*geradorFake{
		"erro":      {err: errors.New("ollama fora do ar")},
		"panico":    {panicar: true},
		"vazio":     {resposta: "   "},
		"so think":  {resposta: abreThink + " pensando..." + fechaThink},
		"sem gerar": nil,
	}
	for nome, gerador := range casos {
		t.Run(nome, func(t *testing.T) {
			var resp Respondedor
			if gerador == nil {
				resp = NovoLLM(nil, loggerMudo())
			} else {
				resp = NovoLLM(gerador, loggerMudo())
			}
			resposta, err := resp.Responder(context.Background(), c, "Quanto custa o corte degradê?")
			if err != nil {
				t.Fatalf("Responder: %v", err)
			}
			if !strings.Contains(resposta, "Corte Degradê: R$ 45,00") {
				t.Fatalf("deveria cair no determinístico: %q", resposta)
			}
		})
	}
}

func TestLLMMensagemVaziaUsaDeterministico(t *testing.T) {
	gerador := &geradorFake{resposta: "não deveria ser chamado"}
	resposta, err := NovoLLM(gerador, loggerMudo()).Responder(context.Background(), contextoBase(), "   ")
	if err != nil {
		t.Fatalf("Responder: %v", err)
	}
	if gerador.chamadas != 0 {
		t.Fatalf("LLM não deveria ser chamado para saudação inicial: %d", gerador.chamadas)
	}
	for _, trecho := range []string{"Olá! Sou Bia, assistente virtual de Barbearia do Zé.", "Corte Degradê: R$ 45,00"} {
		if !strings.Contains(resposta, trecho) {
			t.Errorf("saudação deveria conter %q:\n%s", trecho, resposta)
		}
	}
}

func TestLLMValidaPrecosELinks(t *testing.T) {
	casos := []struct {
		nome     string
		resposta string
		aceito   bool
	}{
		{"preco do catalogo", "O Corte Degradê sai por R$ 45,00.", true},
		{"soma de itens", "Corte Degradê R$ 45,00 + Pomada Modeladora R$ 39,90 = R$ 84,90.", true},
		{"preco sem centavos", "O curso de barba custa R$ 99,70.", true},
		{"preco inventado", "O corte custa R$ 35,00.", false},
		{"preco de item inativo", "Temos um serviço por R$ 0,01.", false},
		{"preco com milhar inventado", "Fica R$ 1.234,56.", false},
		{"link do catalogo", "Acesse o curso em https://exemplo.com/curso", true},
		{"link em markdown", "Acesse [o curso](https://exemplo.com/curso).", true},
		{"link de transferencia", "Fale com uma pessoa: https://wa.me/5511988887777.", true},
		{"whatsapp inventado", "Fale com uma pessoa: https://wa.me/5511999999999", false},
		{"whatsapp solto inventado", "Chame no wa.me/5511999999999", false},
		{"link inventado", "Veja mais em https://site-falso.com/promo", false},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			gerador := &geradorFake{resposta: caso.resposta}
			resposta, err := NovoLLM(gerador, loggerMudo()).Responder(context.Background(), contextoCompleto(), "Quanto custa o corte degradê?")
			if err != nil {
				t.Fatalf("Responder: %v", err)
			}
			if caso.aceito {
				if resposta != caso.resposta {
					t.Fatalf("resposta deveria ser aceita: %q", resposta)
				}
				return
			}
			if resposta == caso.resposta {
				t.Fatalf("resposta fora dos dados deveria ser descartada: %q", resposta)
			}
			if !strings.Contains(resposta, "Corte Degradê: R$ 45,00") {
				t.Fatalf("deveria cair no determinístico: %q", resposta)
			}
		})
	}
}

func TestLLMSemItensDescartaQualquerPreco(t *testing.T) {
	c := contextoBase()
	c.Itens = nil
	gerador := &geradorFake{resposta: "Temos sim, por apenas R$ 10,00!"}
	resposta, err := NovoLLM(gerador, loggerMudo()).Responder(context.Background(), c, "Oi, tem algo?")
	if err != nil {
		t.Fatalf("Responder: %v", err)
	}
	if resposta == gerador.resposta {
		t.Fatalf("preço sem catálogo deveria ser descartado: %q", resposta)
	}
	if !strings.Contains(resposta, "Sou o Bia") {
		t.Fatalf("deveria cair no determinístico: %q", resposta)
	}
}

func TestSanitizarRespostaLLM(t *testing.T) {
	casos := map[string]string{
		abreThink + "pensando" + fechaThink + "\n\nOlá! Tudo bem?": "Olá! Tudo bem?",
		`  "Resposta entre aspas"  `:                               "Resposta entre aspas",
		"Linha 1\n\n\n\nLinha 2":                                   "Linha 1\n\nLinha 2",
		"   \n\n  ":                                                "",
		"“Resposta com aspas tipográficas”":                        "Resposta com aspas tipográficas",
	}
	for entrada, esperado := range casos {
		if obtido := SanitizarRespostaLLM(entrada); obtido != esperado {
			t.Errorf("SanitizarRespostaLLM(%q) = %q, quer %q", entrada, obtido, esperado)
		}
	}
}

func TestParseReaisEPrecosPermitidos(t *testing.T) {
	casos := map[[2]string]int64{
		{"45", ""}:      4500,
		{"45", "5"}:     4550,
		{"45", "00"}:    4500,
		{"1.234", "56"}: 123456,
		{"1.798", "80"}: 179880,
	}
	for entrada, esperado := range casos {
		obtido, ok := parseReais(entrada[0], entrada[1])
		if !ok || obtido != esperado {
			t.Errorf("parseReais(%q, %q) = %d, %v; quer %d", entrada[0], entrada[1], obtido, ok, esperado)
		}
	}
	if _, ok := parseReais("999999999999999999999", ""); ok {
		t.Error("valor fora do limite deveria falhar")
	}

	permitidos := precosPermitidos(itensAtivos(contextoBase().Itens))
	for _, valor := range []int64{4500, 9970, 3990, 8490, 14470, 13960, 18460} {
		if !permitidos[valor] {
			t.Errorf("preço %d deveria ser permitido", valor)
		}
	}
	if permitidos[1] {
		t.Error("preço de item inativo não pode ser permitido")
	}
}

package motor

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
)

func intPtr(v int) *int { return &v }

func contextoBase() Contexto {
	return Contexto{
		AgenteNome:   "Bia",
		Apresentacao: "Bem-vindo à Barbearia do Zé!",
		EmpresaNome:  "Barbearia do Zé",
		Itens: []catalogo.Item{
			{Nome: "Corte Degradê", NomeNormalizado: "corte degrade", Tipo: catalogo.TipoServico, PrecoCentavos: 4500, Duracao: intPtr(30), DuracaoUnidade: catalogo.UnidadeMinuto, Ativo: true},
			{Nome: "Curso de Barba", NomeNormalizado: "curso de barba", Tipo: catalogo.TipoProdutoVirtual, PrecoCentavos: 9970, Duracao: intPtr(7), DuracaoUnidade: catalogo.UnidadeDia, Link: "https://exemplo.com/curso", Ativo: true},
			{Nome: "Pomada Modeladora", NomeNormalizado: "pomada modeladora", Tipo: catalogo.TipoProdutoFisico, PrecoCentavos: 3990, Ativo: true},
			{Nome: "Serviço Desativado", NomeNormalizado: "servico desativado", Tipo: catalogo.TipoServico, PrecoCentavos: 1, Ativo: false},
		},
		WhatsAppTransferencia: "+55 (11) 98888-7777",
	}
}

func TestSaudacaoComListaDePrecos(t *testing.T) {
	resposta, err := Deterministico{}.Responder(context.Background(), contextoBase(), "   ")
	if err != nil {
		t.Fatalf("Responder: %v", err)
	}
	for _, trecho := range []string{
		"Bem-vindo à Barbearia do Zé!",
		"Olá! Sou Bia, assistente virtual de Barbearia do Zé.",
		"Corte Degradê: R$ 45,00",
		"Curso de Barba: R$ 99,70",
		"Pomada Modeladora: R$ 39,90",
		"https://wa.me/5511988887777",
	} {
		if !strings.Contains(resposta, trecho) {
			t.Errorf("saudação deveria conter %q:\n%s", trecho, resposta)
		}
	}
	if strings.Contains(resposta, "Serviço Desativado") {
		t.Error("itens inativos não podem aparecer na saudação")
	}
}

func TestSaudacaoSemEmpresaNemItens(t *testing.T) {
	resposta, _ := Deterministico{}.Responder(context.Background(), Contexto{AgenteNome: "Bia"}, "")
	if !strings.Contains(resposta, "Olá! Sou Bia, assistente virtual de nossa empresa.") {
		t.Fatalf("saudação mínima inesperada: %s", resposta)
	}
	if strings.Contains(resposta, "Confira nossos itens") {
		t.Fatalf("não deveria listar itens inexistentes: %s", resposta)
	}
}

func TestOrcamentoDeItem(t *testing.T) {
	resposta, _ := Deterministico{}.Responder(context.Background(), contextoBase(), "Quanto custa o corte degradê?")
	for _, trecho := range []string{"Corte Degradê: R$ 45,00", "duração: 30 min"} {
		if !strings.Contains(resposta, trecho) {
			t.Errorf("orçamento deveria conter %q:\n%s", trecho, resposta)
		}
	}

	resposta, _ = Deterministico{}.Responder(context.Background(), contextoBase(), "quero o curso de barba")
	for _, trecho := range []string{"Curso de Barba: R$ 99,70", "acesso por 7 dias", "https://exemplo.com/curso"} {
		if !strings.Contains(resposta, trecho) {
			t.Errorf("orçamento do produto virtual deveria conter %q:\n%s", trecho, resposta)
		}
	}

	resposta, _ = Deterministico{}.Responder(context.Background(), contextoBase(), "corte degrade e pomada modeladora")
	for _, trecho := range []string{"Corte Degradê: R$ 45,00", "Pomada Modeladora: R$ 39,90", "Total: R$ 84,90"} {
		if !strings.Contains(resposta, trecho) {
			t.Errorf("orçamento combinado deveria conter %q:\n%s", trecho, resposta)
		}
	}
}

func TestPerguntaDePrecos(t *testing.T) {
	resposta, _ := Deterministico{}.Responder(context.Background(), contextoBase(), "Quais os valores?")
	for _, trecho := range []string{"Corte Degradê: R$ 45,00", "Curso de Barba: R$ 99,70", "Pomada Modeladora: R$ 39,90"} {
		if !strings.Contains(resposta, trecho) {
			t.Errorf("tabela de preços deveria conter %q:\n%s", trecho, resposta)
		}
	}

	semItens := contextoBase()
	semItens.Itens = nil
	resposta, _ = Deterministico{}.Responder(context.Background(), semItens, "tabela de preços")
	if !strings.Contains(resposta, "não tenho itens cadastrados") {
		t.Fatalf("sem itens, resposta inesperada: %s", resposta)
	}
}

func TestTransferenciaParaHumano(t *testing.T) {
	resposta, _ := Deterministico{}.Responder(context.Background(), contextoBase(), "Quero falar com um atendente")
	if !strings.Contains(resposta, "https://wa.me/5511988887777") {
		t.Fatalf("deveria trazer o link do WhatsApp: %s", resposta)
	}

	semNumero := contextoBase()
	semNumero.WhatsAppTransferencia = ""
	resposta, _ = Deterministico{}.Responder(context.Background(), semNumero, "Quero falar com um atendente")
	if strings.Contains(resposta, "wa.me") {
		t.Fatalf("não deveria trazer link sem número: %s", resposta)
	}
}

func TestMensagemSemCorrespondencia(t *testing.T) {
	resposta, _ := Deterministico{}.Responder(context.Background(), contextoBase(), "bom dia, tudo bem?")
	for _, trecho := range []string{"Sou o Bia", "Corte Degradê: R$ 45,00", "https://wa.me/5511988887777"} {
		if !strings.Contains(resposta, trecho) {
			t.Errorf("resposta padrão deveria conter %q:\n%s", trecho, resposta)
		}
	}

	vazio := Contexto{AgenteNome: "Bia"}
	resposta, _ = Deterministico{}.Responder(context.Background(), vazio, "bom dia")
	if resposta != "Sou o Bia. Como posso ajudar?" {
		t.Fatalf("resposta mínima inesperada: %q", resposta)
	}
}

func TestFormatoReais(t *testing.T) {
	casos := map[int64]string{
		0:         "R$ 0,00",
		5:         "R$ 0,05",
		19990:     "R$ 199,90",
		179880:    "R$ 1.798,80",
		123456789: "R$ 1.234.567,89",
		-4500:     "-R$ 45,00",
	}
	for centavos, esperado := range casos {
		if obtido := FormatoReais(centavos); obtido != esperado {
			t.Errorf("FormatoReais(%d) = %q, quer %q", centavos, obtido, esperado)
		}
	}
}

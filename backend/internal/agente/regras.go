package agente

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Modalidades de atendimento (passo 3 do wizard).
const (
	ModalidadeLocalAtendimento   = "local_atendimento"
	ModalidadeAtendimentosOnline = "atendimentos_online"
	ModalidadeVaiAteCliente      = "vai_ate_cliente"
)

// Tipos de produto vendidos (passo 4 do wizard).
const (
	TipoProdutoFisico  = "produto_fisico"
	TipoProdutoVirtual = "produto_virtual"
	TipoProdutoImovel  = "imovel"
)

var modalidadesValidas = map[string]bool{
	ModalidadeLocalAtendimento:   true,
	ModalidadeAtendimentosOnline: true,
	ModalidadeVaiAteCliente:      true,
}

var tiposProdutoValidos = map[string]bool{
	TipoProdutoFisico:  true,
	TipoProdutoVirtual: true,
	TipoProdutoImovel:  true,
}

// DiasDaSemana nomeia os dias no formato do wizard: 0 = Segunda ... 6 = Domingo.
var DiasDaSemana = map[int]string{
	0: "Segunda-feira",
	1: "Terça-feira",
	2: "Quarta-feira",
	3: "Quinta-feira",
	4: "Sexta-feira",
	5: "Sábado",
	6: "Domingo",
}

// HorarioDia é a janela de funcionamento de um dia.
type HorarioDia struct {
	Abertura        string `json:"abertura"`
	Fechamento      string `json:"fechamento"`
	IntervaloInicio string `json:"intervalo_inicio,omitempty"`
	IntervaloFim    string `json:"intervalo_fim,omitempty"`
}

// Regras reúne as configurações dos passos 3 (Atendimento), 4 (Vendas) e 6 (Instruções).
type Regras struct {
	RealizaAgendamentos bool                  `json:"realiza_agendamentos"`
	Modalidades         []string              `json:"modalidades"`
	GerenciaAgenda      bool                  `json:"gerencia_agenda"`
	DiasFuncionamento   []int                 `json:"dias_funcionamento"`
	HorariosPorDia      map[string]HorarioDia `json:"horarios_por_dia"`
	VendeProdutos       bool                  `json:"vende_produtos"`
	TiposProduto        []string              `json:"tipos_produto"`
	RegrasLimite        string                `json:"regras_limite"`
}

// NormalizarRegras limpa espaços, remove duplicatas e zera níveis desabilitados
// (como o wizard: sem agendamentos não há modalidades/agenda; sem vendas não há tipos).
func NormalizarRegras(r Regras) Regras {
	out := Regras{
		RealizaAgendamentos: r.RealizaAgendamentos,
		VendeProdutos:       r.VendeProdutos,
		RegrasLimite:        strings.TrimSpace(r.RegrasLimite),
	}
	if r.RealizaAgendamentos {
		out.Modalidades = normalizarLista(r.Modalidades)
		out.GerenciaAgenda = r.GerenciaAgenda
		if r.GerenciaAgenda {
			out.DiasFuncionamento = normalizarDias(r.DiasFuncionamento)
			out.HorariosPorDia = map[string]HorarioDia{}
			for dia, h := range r.HorariosPorDia {
				out.HorariosPorDia[strings.TrimSpace(dia)] = HorarioDia{
					Abertura:        strings.TrimSpace(h.Abertura),
					Fechamento:      strings.TrimSpace(h.Fechamento),
					IntervaloInicio: strings.TrimSpace(h.IntervaloInicio),
					IntervaloFim:    strings.TrimSpace(h.IntervaloFim),
				}
			}
		}
	}
	if r.VendeProdutos {
		out.TiposProduto = normalizarLista(r.TiposProduto)
	}
	if out.HorariosPorDia == nil {
		out.HorariosPorDia = map[string]HorarioDia{}
	}
	if out.Modalidades == nil {
		out.Modalidades = []string{}
	}
	if out.DiasFuncionamento == nil {
		out.DiasFuncionamento = []int{}
	}
	if out.TiposProduto == nil {
		out.TiposProduto = []string{}
	}
	return out
}

func normalizarLista(valores []string) []string {
	resultado := make([]string, 0, len(valores))
	vistos := map[string]bool{}
	for _, valor := range valores {
		limpo := strings.TrimSpace(valor)
		if limpo == "" || vistos[limpo] {
			continue
		}
		vistos[limpo] = true
		resultado = append(resultado, limpo)
	}
	return resultado
}

func normalizarDias(dias []int) []int {
	resultado := make([]int, 0, len(dias))
	vistos := map[int]bool{}
	for _, dia := range dias {
		if vistos[dia] {
			continue
		}
		vistos[dia] = true
		resultado = append(resultado, dia)
	}
	return resultado
}

func contemInt(lista []int, valor int) bool {
	for _, item := range lista {
		if item == valor {
			return true
		}
	}
	return false
}

// ValidarRegras valida as regras já normalizadas e devolve os erros por campo.
func ValidarRegras(r Regras) map[string]string {
	campos := map[string]string{}

	if r.RealizaAgendamentos {
		if len(r.Modalidades) == 0 {
			campos["regras.modalidades"] = "Selecione ao menos uma modalidade de atendimento."
		}
		for _, modalidade := range r.Modalidades {
			if !modalidadesValidas[modalidade] {
				campos["regras.modalidades"] = "Modalidade de atendimento inválida: " + modalidade + "."
				break
			}
		}

		if r.GerenciaAgenda {
			if len(r.DiasFuncionamento) == 0 {
				campos["regras.dias_funcionamento"] = "Selecione ao menos um dia de funcionamento."
			}
			for _, dia := range r.DiasFuncionamento {
				if _, ok := DiasDaSemana[dia]; !ok {
					campos["regras.dias_funcionamento"] = "Dia da semana inválido."
					continue
				}
				horario, ok := r.HorariosPorDia[strconv.Itoa(dia)]
				if !ok {
					campos["regras.horarios_por_dia"] = "Informe os horários de " + DiasDaSemana[dia] + "."
					continue
				}
				validarHorario(horario, campos)
			}
			for chave := range r.HorariosPorDia {
				dia, err := strconv.Atoi(chave)
				if err != nil || !contemInt(r.DiasFuncionamento, dia) {
					campos["regras.horarios_por_dia"] = "Há horário informado para um dia não selecionado."
					break
				}
			}
		}
	} else if r.GerenciaAgenda {
		campos["regras.gerencia_agenda"] = "Para gerenciar a agenda é necessário realizar agendamentos."
	}

	if r.VendeProdutos {
		for _, tipo := range r.TiposProduto {
			if !tiposProdutoValidos[tipo] {
				campos["regras.tipos_produto"] = "Tipo de produto inválido: " + tipo + "."
				break
			}
		}
	} else if len(r.TiposProduto) > 0 {
		campos["regras.tipos_produto"] = "Tipos de produto exigem a venda de produtos habilitada."
	}

	if utf8.RuneCountInString(r.RegrasLimite) > 5000 {
		campos["regras.regras_limite"] = "Use no máximo 5000 caracteres."
	}
	return campos
}

func validarHorario(h HorarioDia, campos map[string]string) {
	if !horarioValido(h.Abertura) {
		campos["regras.horarios_por_dia"] = "Horário de abertura inválido. Use o formato 24h (ex.: 09:00)."
		return
	}
	if !horarioValido(h.Fechamento) {
		campos["regras.horarios_por_dia"] = "Horário de fechamento inválido. Use o formato 24h (ex.: 18:00)."
		return
	}
	if h.Abertura >= h.Fechamento {
		campos["regras.horarios_por_dia"] = "O fechamento deve ser depois da abertura."
		return
	}
	temInicio := h.IntervaloInicio != ""
	temFim := h.IntervaloFim != ""
	if temInicio != temFim {
		campos["regras.horarios_por_dia"] = "Preencha o início e o fim do intervalo (ou deixe ambos vazios)."
		return
	}
	if !temInicio {
		return
	}
	if !horarioValido(h.IntervaloInicio) || !horarioValido(h.IntervaloFim) {
		campos["regras.horarios_por_dia"] = "Intervalo inválido. Use o formato 24h (ex.: 12:00)."
		return
	}
	if h.IntervaloInicio < h.Abertura || h.IntervaloFim > h.Fechamento || h.IntervaloInicio >= h.IntervaloFim {
		campos["regras.horarios_por_dia"] = "O intervalo deve ficar dentro do horário de funcionamento."
	}
}

// horarioValido confere o formato 24h HH:MM (00:00 a 23:59).
func horarioValido(valor string) bool {
	if len(valor) != 5 || valor[2] != ':' {
		return false
	}
	hora, err1 := strconv.Atoi(valor[:2])
	minuto, err2 := strconv.Atoi(valor[3:])
	if err1 != nil || err2 != nil {
		return false
	}
	return hora >= 0 && hora <= 23 && minuto >= 0 && minuto <= 59
}

// Package agendamento implementa a experiência pública do cliente no widget do
// site/app: vitrine do agente (catálogo ativo e agenda), horários disponíveis e
// marcação de horários respeitando dias/horários do agente, duração do item,
// intervalo e conflitos com agendamentos já confirmados.
package agendamento

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Status possíveis de um agendamento.
const (
	StatusConfirmado = "confirmado"
	StatusCancelado  = "cancelado"
	StatusConcluido  = "concluido"
)

// Limites de texto de entrada do cliente.
const (
	LimiteNomeCliente    = 120
	LimiteContatoCliente = 120
	LimiteObservacao     = 500
	formatoData          = "2006-01-02"
	formatoHora          = "15:04"
	minutosPorHora       = 60
)

// ErrHorarioOcupado indica conflito de horário (inclusive corrida na gravação).
var ErrHorarioOcupado = errors.New("agendamento: horario ja ocupado")

// Agendamento é um horário marcado por um cliente.
type Agendamento struct {
	ID             string    `json:"id"`
	AgenteID       string    `json:"-"`
	ItemID         string    `json:"item_id,omitempty"`
	ItemNome       string    `json:"item_nome"`
	ClienteNome    string    `json:"cliente_nome"`
	ClienteContato string    `json:"cliente_contato"`
	Data           string    `json:"data"`
	HoraInicio     string    `json:"hora_inicio"`
	HoraFim        string    `json:"hora_fim"`
	Status         string    `json:"status"`
	Observacao     string    `json:"observacao,omitempty"`
	CriadoEm       time.Time `json:"criado_em"`
}

// ItemPublico é um item ativo do catálogo exposto na vitrine do cliente.
type ItemPublico struct {
	ID             string `json:"id"`
	Nome           string `json:"nome"`
	Tipo           string `json:"tipo"`
	PrecoCentavos  int64  `json:"preco_centavos"`
	Duracao        *int   `json:"duracao,omitempty"`
	DuracaoUnidade string `json:"duracao_unidade,omitempty"`
	Link           string `json:"link,omitempty"`
}

// AgentePublico são os dados públicos do agente (sem regras internas nem canais).
type AgentePublico struct {
	Nome         string `json:"nome"`
	Apresentacao string `json:"apresentacao"`
}

// EmpresaPublica é o nome da empresa dona do agente.
type EmpresaPublica struct {
	Nome string `json:"nome"`
}

// AgendaPublica informa se o agendamento está aberto e os dias/horários do agente.
type AgendaPublica struct {
	Habilitado        bool                         `json:"habilitado"`
	DiasFuncionamento []int                        `json:"dias_funcionamento"`
	HorariosPorDia    map[string]agente.HorarioDia `json:"horarios_por_dia"`
}

// Vitrine é o retorno de GET /v1/widget/{chave}.
type Vitrine struct {
	Agente      AgentePublico  `json:"agente"`
	Empresa     EmpresaPublica `json:"empresa"`
	Catalogo    []ItemPublico  `json:"catalogo"`
	Agendamento AgendaPublica  `json:"agendamento"`
}

// Disponibilidade é o retorno de GET /v1/widget/{chave}/horarios.
type Disponibilidade struct {
	Data           string   `json:"data"`
	ItemID         string   `json:"item_id"`
	DuracaoMinutos int      `json:"duracao_minutos"`
	Horarios       []string `json:"horarios"`
}

// EntradaAgendar é o corpo de POST /v1/widget/{chave}/agendamentos.
type EntradaAgendar struct {
	ItemID         string `json:"item_id"`
	Data           string `json:"data"`
	HoraInicio     string `json:"hora_inicio"`
	ClienteNome    string `json:"cliente_nome"`
	ClienteContato string `json:"cliente_contato"`
	Observacao     string `json:"observacao"`
}

// WidgetResolver resolve a chave pública do widget e aplica o gating
// (widget válido, agente publicado, assinatura ativa). Implementado por canais.Service.
type WidgetResolver interface {
	ResolverWidget(ctx context.Context, chave string) (*agente.Agente, error)
}

// EmpresaResolver devolve o nome da empresa pelo id. Implementado por empresa.Service.
type EmpresaResolver interface {
	NomePorID(ctx context.Context, empresaID string) (string, error)
}

// CatalogoResolver lista o catálogo do agente. Implementado por catalogo.Service.
type CatalogoResolver interface {
	ListarPorAgente(ctx context.Context, agenteID string) ([]catalogo.Item, error)
}

// Repository persiste os agendamentos.
type Repository interface {
	Criar(ctx context.Context, a *Agendamento) error
	// ListarConfirmadosNoDia devolve os agendamentos confirmados do agente na data (AAAA-MM-DD).
	ListarConfirmadosNoDia(ctx context.Context, agenteID, data string) ([]Agendamento, error)
}

// Dependencias reúne o que o serviço de agendamento usa.
type Dependencias struct {
	Widgets  WidgetResolver
	Empresas EmpresaResolver
	Catalogo CatalogoResolver
	Repo     Repository
	Logger   *slog.Logger
	Agora    func() time.Time
	// AvisarAgendamento é chamado (best-effort) após criar um agendamento (ex.: push para o dono do agente).
	AvisarAgendamento func(ctx context.Context, agenteID string, a *Agendamento) error
}

// Service implementa a vitrine, os horários e o agendamento do cliente.
type Service struct {
	widgets           WidgetResolver
	empresas          EmpresaResolver
	catalogo          CatalogoResolver
	repo              Repository
	logger            *slog.Logger
	agora             func() time.Time
	avisarAgendamento func(ctx context.Context, agenteID string, a *Agendamento) error
}

// Novo cria o serviço de agendamento.
func Novo(d Dependencias) *Service {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	agora := d.Agora
	if agora == nil {
		agora = time.Now
	}
	return &Service{
		widgets:           d.Widgets,
		empresas:          d.Empresas,
		catalogo:          d.Catalogo,
		repo:              d.Repo,
		logger:            logger,
		agora:             agora,
		avisarAgendamento: d.AvisarAgendamento,
	}
}

func agendaHabilitada(a *agente.Agente) bool {
	return a != nil && a.Regras.RealizaAgendamentos && a.Regras.GerenciaAgenda &&
		len(a.Regras.DiasFuncionamento) > 0 && len(a.Regras.HorariosPorDia) > 0
}

// Abrir devolve a vitrine pública do agente do widget: nome, apresentação, empresa,
// itens ativos do catálogo e configuração da agenda.
func (s *Service) Abrir(ctx context.Context, chave string) (*Vitrine, error) {
	agenteAtual, err := s.widgets.ResolverWidget(ctx, chave)
	if err != nil {
		return nil, err
	}
	itens, err := s.catalogo.ListarPorAgente(ctx, agenteAtual.ID)
	if err != nil {
		return nil, err
	}
	vitrine := &Vitrine{
		Agente:   AgentePublico{Nome: agenteAtual.Nome, Apresentacao: agenteAtual.Apresentacao},
		Catalogo: make([]ItemPublico, 0),
		Agendamento: AgendaPublica{
			Habilitado:        agendaHabilitada(agenteAtual),
			DiasFuncionamento: []int{},
			HorariosPorDia:    map[string]agente.HorarioDia{},
		},
	}
	if nome, err := s.empresas.NomePorID(ctx, agenteAtual.EmpresaID); err == nil {
		vitrine.Empresa.Nome = nome
	} else {
		s.logger.Warn("agendamento: nome da empresa indisponivel", "agente_id", agenteAtual.ID, "err", err)
	}
	for _, item := range itens {
		if !item.Ativo {
			continue
		}
		vitrine.Catalogo = append(vitrine.Catalogo, ItemPublico{
			ID:             item.ID,
			Nome:           item.Nome,
			Tipo:           item.Tipo,
			PrecoCentavos:  item.PrecoCentavos,
			Duracao:        item.Duracao,
			DuracaoUnidade: item.DuracaoUnidade,
			Link:           item.Link,
		})
	}
	if vitrine.Agendamento.Habilitado {
		vitrine.Agendamento.DiasFuncionamento = append([]int{}, agenteAtual.Regras.DiasFuncionamento...)
		for dia, horario := range agenteAtual.Regras.HorariosPorDia {
			vitrine.Agendamento.HorariosPorDia[dia] = horario
		}
	}
	return vitrine, nil
}

// Horarios devolve os horários livres para agendar o item na data informada.
func (s *Service) Horarios(ctx context.Context, chave, itemID, data string) (*Disponibilidade, error) {
	agenteAtual, item, duracao, err := s.prepararAgendamento(ctx, chave, itemID)
	if err != nil {
		return nil, err
	}
	data = strings.TrimSpace(data)
	agora := s.agora()
	diaData, err := time.ParseInLocation(formatoData, data, agora.Location())
	if err != nil {
		return nil, apperr.ValidacaoCampo("data", "Informe a data no formato AAAA-MM-DD.")
	}
	return s.disponibilidade(ctx, agenteAtual, item.ID, duracao, data, diaData, agora)
}

func (s *Service) disponibilidade(ctx context.Context, a *agente.Agente, itemID string, duracao int, data string, diaData time.Time, agora time.Time) (*Disponibilidade, error) {
	ocupados, err := s.repo.ListarConfirmadosNoDia(ctx, a.ID, data)
	if err != nil {
		return nil, err
	}
	return &Disponibilidade{
		Data:           data,
		ItemID:         itemID,
		DuracaoMinutos: duracao,
		Horarios:       slotsLivres(a.Regras, diaData, duracao, agora, ocupados),
	}, nil
}

// Agendar marca um horário para o cliente no item escolhido, validando a agenda do
// agente, a duração do item e os conflitos com outros agendamentos confirmados.
func (s *Service) Agendar(ctx context.Context, chave string, entrada EntradaAgendar) (*Agendamento, error) {
	agenteAtual, item, duracao, err := s.prepararAgendamento(ctx, chave, entrada.ItemID)
	if err != nil {
		return nil, err
	}
	data := strings.TrimSpace(entrada.Data)
	hora := strings.TrimSpace(entrada.HoraInicio)
	nome := strings.TrimSpace(entrada.ClienteNome)
	contato := strings.TrimSpace(entrada.ClienteContato)
	observacao := strings.TrimSpace(entrada.Observacao)

	campos := map[string]string{}
	if data == "" {
		campos["data"] = "Informe a data (AAAA-MM-DD)."
	}
	if hora == "" {
		campos["hora_inicio"] = "Informe o horário (HH:MM)."
	} else if _, ok := minutosDoHorario(hora); !ok {
		campos["hora_inicio"] = "Informe o horário no formato HH:MM."
	}
	if nome == "" {
		campos["cliente_nome"] = "Informe seu nome."
	} else if utf8.RuneCountInString(nome) > LimiteNomeCliente {
		campos["cliente_nome"] = fmt.Sprintf("Use no máximo %d caracteres.", LimiteNomeCliente)
	}
	if contato == "" {
		campos["cliente_contato"] = "Informe um contato (WhatsApp ou e-mail)."
	} else if utf8.RuneCountInString(contato) > LimiteContatoCliente {
		campos["cliente_contato"] = fmt.Sprintf("Use no máximo %d caracteres.", LimiteContatoCliente)
	}
	if utf8.RuneCountInString(observacao) > LimiteObservacao {
		campos["observacao"] = fmt.Sprintf("Use no máximo %d caracteres.", LimiteObservacao)
	}
	agora := s.agora()
	var diaData time.Time
	if data != "" {
		parsed, err := time.ParseInLocation(formatoData, data, agora.Location())
		if err != nil {
			campos["data"] = "Informe a data no formato AAAA-MM-DD."
		} else {
			diaData = parsed
		}
	}
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}

	hoje := time.Date(agora.Year(), agora.Month(), agora.Day(), 0, 0, 0, 0, agora.Location())
	if diaData.Before(hoje) {
		return nil, apperr.ValidacaoCampo("data", "Escolha uma data a partir de hoje.")
	}
	base := slotsBase(agenteAtual.Regras, diaData, duracao, agora)
	if !contem(base, hora) {
		return nil, apperr.ValidacaoCampo("hora_inicio", "Horário fora do funcionamento ou incompatível com a duração do serviço.")
	}
	ocupados, err := s.repo.ListarConfirmadosNoDia(ctx, agenteAtual.ID, data)
	if err != nil {
		return nil, err
	}
	if !contem(slotsLivres(agenteAtual.Regras, diaData, duracao, agora, ocupados), hora) {
		return nil, apperr.Conflito("horario_indisponivel", "Este horário não está mais disponível. Escolha outro.")
	}

	inicioMin, _ := minutosDoHorario(hora)
	novo := &Agendamento{
		ID:             uid.Novo(),
		AgenteID:       agenteAtual.ID,
		ItemID:         item.ID,
		ItemNome:       item.Nome,
		ClienteNome:    nome,
		ClienteContato: contato,
		Data:           data,
		HoraInicio:     hora,
		HoraFim:        formatarMinutos(inicioMin + duracao),
		Status:         StatusConfirmado,
		Observacao:     observacao,
	}
	if err := s.repo.Criar(ctx, novo); err != nil {
		if errors.Is(err, ErrHorarioOcupado) {
			return nil, apperr.Conflito("horario_indisponivel", "Este horário não está mais disponível. Escolha outro.")
		}
		return nil, err
	}
	s.logger.Info("agendamento criado", "agendamento_id", novo.ID, "agente_id", agenteAtual.ID, "data", data, "hora_inicio", hora)
	if s.avisarAgendamento != nil {
		if err := s.avisarAgendamento(ctx, agenteAtual.ID, novo); err != nil {
			// O aviso (push) é best-effort: não desfaz o agendamento já gravado.
			s.logger.Warn("agendamento: aviso apos criar falhou", "agendamento_id", novo.ID, "err", err)
		}
	}
	return novo, nil
}

// prepararAgendamento resolve o widget, exige a agenda habilitada e localiza o item agendável.
func (s *Service) prepararAgendamento(ctx context.Context, chave, itemID string) (*agente.Agente, *catalogo.Item, int, error) {
	agenteAtual, err := s.widgets.ResolverWidget(ctx, chave)
	if err != nil {
		return nil, nil, 0, err
	}
	if !agendaHabilitada(agenteAtual) {
		return nil, nil, 0, apperr.Conflito("agendamento_indisponivel", "Este agente não está com a agenda aberta para agendamento.")
	}
	itens, err := s.catalogo.ListarPorAgente(ctx, agenteAtual.ID)
	if err != nil {
		return nil, nil, 0, err
	}
	itemID = strings.TrimSpace(itemID)
	var encontrado *catalogo.Item
	for i := range itens {
		if itens[i].ID == itemID {
			copia := itens[i]
			encontrado = &copia
			break
		}
	}
	if encontrado == nil || !encontrado.Ativo {
		return nil, nil, 0, apperr.NaoEncontrado("item_nao_encontrado", "Serviço ou produto não encontrado no catálogo do agente.")
	}
	duracao, ok := duracaoAgendavel(*encontrado)
	if !ok {
		return nil, nil, 0, apperr.ValidacaoCampo("item_id", "Este item não pode ser agendado (é preciso ter duração em minutos ou horas).")
	}
	return agenteAtual, encontrado, duracao, nil
}

// duracaoAgendavel converte a duração do item em minutos; durações em dias (ex.:
// produto virtual) não viram horário na agenda.
func duracaoAgendavel(item catalogo.Item) (int, bool) {
	if item.Duracao == nil || *item.Duracao <= 0 {
		return 0, false
	}
	switch item.DuracaoUnidade {
	case catalogo.UnidadeMinuto:
		return *item.Duracao, true
	case catalogo.UnidadeHora:
		return *item.Duracao * minutosPorHora, true
	default:
		return 0, false
	}
}

type intervaloMinutos struct {
	inicio int
	fim    int
}

// slotsLivres devolve os horários-base (grade da agenda) sem conflito com agendamentos confirmados.
func slotsLivres(regras agente.Regras, diaData time.Time, duracao int, agora time.Time, ocupados []Agendamento) []string {
	livres := make([]string, 0)
	base := slotsBase(regras, diaData, duracao, agora)
	if len(base) == 0 {
		return livres
	}
	bloqueados := make([]intervaloMinutos, 0, len(ocupados))
	for _, o := range ocupados {
		if o.Status != "" && o.Status != StatusConfirmado {
			continue
		}
		ini, ok1 := minutosDoHorario(o.HoraInicio)
		fim, ok2 := minutosDoHorario(o.HoraFim)
		if !ok1 || !ok2 || fim <= ini {
			continue
		}
		bloqueados = append(bloqueados, intervaloMinutos{inicio: ini, fim: fim})
	}
	for _, hora := range base {
		ini, _ := minutosDoHorario(hora)
		fim := ini + duracao
		conflita := false
		for _, b := range bloqueados {
			if ini < b.fim && fim > b.inicio {
				conflita = true
				break
			}
		}
		if !conflita {
			livres = append(livres, hora)
		}
	}
	return livres
}

// slotsBase gera a grade de horários do dia: começa na abertura, avança pela duração
// do item, termina até o fechamento, pula o intervalo e descarta horários já passados.
func slotsBase(regras agente.Regras, diaData time.Time, duracao int, agora time.Time) []string {
	resultado := make([]string, 0)
	if duracao <= 0 {
		return resultado
	}
	dia := (int(diaData.Weekday()) + 6) % 7 // 0 = segunda ... 6 = domingo (igual ao wizard)
	selecionado := false
	for _, d := range regras.DiasFuncionamento {
		if d == dia {
			selecionado = true
			break
		}
	}
	if !selecionado {
		return resultado
	}
	horario, ok := regras.HorariosPorDia[strconv.Itoa(dia)]
	if !ok {
		return resultado
	}
	abertura, ok1 := minutosDoHorario(horario.Abertura)
	fechamento, ok2 := minutosDoHorario(horario.Fechamento)
	if !ok1 || !ok2 || abertura >= fechamento {
		return resultado
	}
	var temIntervalo bool
	var intervalo intervaloMinutos
	if horario.IntervaloInicio != "" && horario.IntervaloFim != "" {
		ini, okIni := minutosDoHorario(horario.IntervaloInicio)
		fim, okFim := minutosDoHorario(horario.IntervaloFim)
		if okIni && okFim && fim > ini {
			temIntervalo = true
			intervalo = intervaloMinutos{inicio: ini, fim: fim}
		}
	}
	loc := agora.Location()
	for inicio := abertura; inicio+duracao <= fechamento; inicio += duracao {
		fim := inicio + duracao
		if temIntervalo && inicio < intervalo.fim && fim > intervalo.inicio {
			continue
		}
		slot := time.Date(diaData.Year(), diaData.Month(), diaData.Day(), inicio/minutosPorHora, inicio%minutosPorHora, 0, 0, loc)
		if !slot.After(agora) {
			continue
		}
		resultado = append(resultado, formatarMinutos(inicio))
	}
	return resultado
}

// minutosDoHorario converte "HH:MM" (24h) em minutos desde 00:00.
func minutosDoHorario(valor string) (int, bool) {
	valor = strings.TrimSpace(valor)
	if len(valor) != 5 || valor[2] != ':' {
		return 0, false
	}
	hora, err1 := strconv.Atoi(valor[:2])
	minuto, err2 := strconv.Atoi(valor[3:])
	if err1 != nil || err2 != nil || hora < 0 || hora > 23 || minuto < 0 || minuto > 59 {
		return 0, false
	}
	return hora*minutosPorHora + minuto, true
}

func formatarMinutos(minutos int) string {
	return fmt.Sprintf("%02d:%02d", minutos/minutosPorHora, minutos%minutosPorHora)
}

func contem(lista []string, valor string) bool {
	for _, item := range lista {
		if item == valor {
			return true
		}
	}
	return false
}

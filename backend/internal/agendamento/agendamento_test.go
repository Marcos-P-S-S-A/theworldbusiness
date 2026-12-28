package agendamento

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
)

type widgetFake struct {
	agente *agente.Agente
	err    error
}

func (w widgetFake) ResolverWidget(context.Context, string) (*agente.Agente, error) {
	if w.err != nil {
		return nil, w.err
	}
	copia := *w.agente
	return &copia, nil
}

type empresaFake struct{ nome string }

func (e empresaFake) NomePorID(context.Context, string) (string, error) { return e.nome, nil }

type catalogoFake struct{ itens []catalogo.Item }

func (c catalogoFake) ListarPorAgente(context.Context, string) ([]catalogo.Item, error) {
	return c.itens, nil
}

type repoFake struct {
	itens []Agendamento
	erro  error
}

func (r *repoFake) Criar(_ context.Context, a *Agendamento) error {
	if r.erro != nil {
		return r.erro
	}
	for _, existente := range r.itens {
		if existente.AgenteID == a.AgenteID && existente.Data == a.Data && existente.HoraInicio == a.HoraInicio && existente.Status == StatusConfirmado {
			return ErrHorarioOcupado
		}
	}
	copia := *a
	copia.CriadoEm = time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	r.itens = append(r.itens, copia)
	a.CriadoEm = copia.CriadoEm
	return nil
}

func (r *repoFake) ListarConfirmadosNoDia(_ context.Context, agenteID, data string) ([]Agendamento, error) {
	lista := make([]Agendamento, 0)
	for _, a := range r.itens {
		if a.AgenteID == agenteID && a.Data == data && a.Status == StatusConfirmado {
			lista = append(lista, a)
		}
	}
	return lista, nil
}

func inteiro(v int) *int { return &v }

func agenteTeste() *agente.Agente {
	horarios := map[string]agente.HorarioDia{}
	for _, dia := range []int{0, 1, 2, 3, 4} {
		horarios[string(rune('0'+dia))] = agente.HorarioDia{
			Abertura: "09:00", Fechamento: "18:00", IntervaloInicio: "12:00", IntervaloFim: "13:00",
		}
	}
	return &agente.Agente{
		ID: "agente-1", EmpresaID: "empresa-1", Nome: "Bia", Apresentacao: "Atendimento da Barbearia da Ana",
		Regras: agente.Regras{
			RealizaAgendamentos: true,
			Modalidades:         []string{agente.ModalidadeLocalAtendimento},
			GerenciaAgenda:      true,
			DiasFuncionamento:   []int{0, 1, 2, 3, 4},
			HorariosPorDia:      horarios,
			VendeProdutos:       true,
			TiposProduto:        []string{agente.TipoProdutoFisico, agente.TipoProdutoVirtual},
		},
	}
}

func itensTeste() []catalogo.Item {
	return []catalogo.Item{
		{ID: "item-corte", Nome: "Corte masculino", Tipo: catalogo.TipoServico, PrecoCentavos: 4500, Duracao: inteiro(40), DuracaoUnidade: catalogo.UnidadeMinuto, Ativo: true},
		{ID: "item-barba", Nome: "Barba", Tipo: catalogo.TipoServico, PrecoCentavos: 3000, Duracao: inteiro(30), DuracaoUnidade: catalogo.UnidadeMinuto, Ativo: true},
		{ID: "item-camiseta", Nome: "Camiseta", Tipo: catalogo.TipoProdutoFisico, PrecoCentavos: 5990, Ativo: true},
		{ID: "item-curso", Nome: "Curso online", Tipo: catalogo.TipoProdutoVirtual, PrecoCentavos: 9900, Duracao: inteiro(30), DuracaoUnidade: catalogo.UnidadeDia, Ativo: true},
		{ID: "item-inativo", Nome: "Serviço antigo", Tipo: catalogo.TipoServico, PrecoCentavos: 1000, Duracao: inteiro(60), DuracaoUnidade: catalogo.UnidadeMinuto, Ativo: false},
	}
}

var agoraTeste = time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC) // segunda-feira, 08:00

type ambiente struct {
	svc  *Service
	repo *repoFake
	ag   *agente.Agente
}

func novoAmbiente(agenteAtual *agente.Agente) *ambiente {
	repo := &repoFake{}
	svc := Novo(Dependencias{
		Widgets:  widgetFake{agente: agenteAtual},
		Empresas: empresaFake{nome: "Barbearia da Ana"},
		Catalogo: catalogoFake{itens: itensTeste()},
		Repo:     repo,
		Agora:    func() time.Time { return agoraTeste },
	})
	return &ambiente{svc: svc, repo: repo, ag: agenteAtual}
}

func exigirAppErr(t *testing.T, err error, status int, codigo string) *apperr.Error {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) {
		t.Fatalf("esperava *apperr.Error, veio %T (%v)", err, err)
	}
	if e.Status != status || e.Codigo != codigo {
		t.Fatalf("erro = %d/%s (%s), quer %d/%s", e.Status, e.Codigo, e.Mensagem, status, codigo)
	}
	return e
}

func TestAbrirVitrine(t *testing.T) {
	agoraTeste = time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	a := novoAmbiente(agenteTeste())
	vitrine, err := a.svc.Abrir(context.Background(), "chave")
	if err != nil {
		t.Fatalf("Abrir: %v", err)
	}
	if vitrine.Agente.Nome != "Bia" || vitrine.Agente.Apresentacao != "Atendimento da Barbearia da Ana" || vitrine.Empresa.Nome != "Barbearia da Ana" {
		t.Fatalf("vitrine inesperada: %+v", vitrine)
	}
	if len(vitrine.Catalogo) != 4 {
		t.Fatalf("deveria listar 4 itens ativos (sem o inativo); veio %+v", vitrine.Catalogo)
	}
	for _, item := range vitrine.Catalogo {
		if item.ID == "item-inativo" {
			t.Fatal("item inativo não pode aparecer na vitrine")
		}
	}
	corte := vitrine.Catalogo[0]
	if corte.ID != "item-corte" || corte.PrecoCentavos != 4500 || corte.Duracao == nil || *corte.Duracao != 40 || corte.DuracaoUnidade != catalogo.UnidadeMinuto {
		t.Fatalf("item corte inesperado: %+v", corte)
	}
	if !vitrine.Agendamento.Habilitado || len(vitrine.Agendamento.DiasFuncionamento) != 5 || len(vitrine.Agendamento.HorariosPorDia) != 5 {
		t.Fatalf("agenda pública inesperada: %+v", vitrine.Agendamento)
	}

	// Sem gerenciamento de agenda (ou sem agendamentos): vitrine sem agenda.
	semAgenda := agenteTeste()
	semAgenda.Regras.GerenciaAgenda = false
	b := novoAmbiente(semAgenda)
	vitrineB, err := b.svc.Abrir(context.Background(), "chave")
	if err != nil {
		t.Fatalf("Abrir sem agenda: %v", err)
	}
	if vitrineB.Agendamento.Habilitado || len(vitrineB.Agendamento.DiasFuncionamento) != 0 || len(vitrineB.Agendamento.HorariosPorDia) != 0 {
		t.Fatalf("agenda deveria estar desabilitada: %+v", vitrineB.Agendamento)
	}

	// Erro de gating do widget é propagado.
	c := &ambiente{repo: &repoFake{}}
	c.svc = Novo(Dependencias{
		Widgets:  widgetFake{err: apperr.NaoEncontrado("widget_nao_encontrado", "Widget não encontrado.")},
		Empresas: empresaFake{}, Catalogo: catalogoFake{}, Repo: c.repo,
	})
	_, err = c.svc.Abrir(context.Background(), "chave-errada")
	exigirAppErr(t, err, http.StatusNotFound, "widget_nao_encontrado")
}

func TestHorarios(t *testing.T) {
	agoraTeste = time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	a := novoAmbiente(agenteTeste())
	ctx := context.Background()

	// Segunda 28/12/2026, duração 40 min, 09:00-18:00 com intervalo 12:00-13:00.
	disp, err := a.svc.Horarios(ctx, "chave", "item-corte", "2026-12-28")
	if err != nil {
		t.Fatalf("Horarios: %v", err)
	}
	esperados := []string{"09:00", "09:40", "10:20", "11:00", "13:00", "13:40", "14:20", "15:00", "15:40", "16:20", "17:00"}
	if !reflect.DeepEqual(disp.Horarios, esperados) {
		t.Fatalf("horários = %v, quer %v", disp.Horarios, esperados)
	}
	if disp.Data != "2026-12-28" || disp.ItemID != "item-corte" || disp.DuracaoMinutos != 40 {
		t.Fatalf("disponibilidade inesperada: %+v", disp)
	}

	// Sábado/domingo não são dias de funcionamento.
	for _, data := range []string{"2027-01-02", "2027-01-03"} {
		disp, err := a.svc.Horarios(ctx, "chave", "item-corte", data)
		if err != nil {
			t.Fatalf("Horarios fim de semana: %v", err)
		}
		if len(disp.Horarios) != 0 {
			t.Fatalf("fim de semana (%s) não deveria ter horários: %v", data, disp.Horarios)
		}
	}

	// Data no passado não tem horários.
	disp, err = a.svc.Horarios(ctx, "chave", "item-corte", "2026-12-25")
	if err != nil || len(disp.Horarios) != 0 {
		t.Fatalf("data passada deveria vir vazia: %+v / %v", disp, err)
	}

	// Duração em horas (Barba 30 min): grade de 30 em 30.
	disp, err = a.svc.Horarios(ctx, "chave", "item-barba", "2026-12-28")
	if err != nil {
		t.Fatalf("Horarios barba: %v", err)
	}
	if disp.DuracaoMinutos != 30 || disp.Horarios[0] != "09:00" || len(disp.Horarios) != 16 {
		t.Fatalf("grade de 30 min inesperada: %+v", disp)
	}
	// 09:00, 09:30, 10:00, 10:30, 11:00, 11:30 (11:30-12:00 ok), 12:00/12:30 excluídos pelo intervalo, 13:00..17:30 = 10 → total 16.

	// Agora 10:00: horários até 10:00 são descartados.
	agoraTeste = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	a.repo.itens = nil
	disp, err = a.svc.Horarios(ctx, "chave", "item-corte", "2026-12-28")
	if err != nil {
		t.Fatalf("Horarios agora 10h: %v", err)
	}
	if disp.Horarios[0] != "10:20" {
		t.Fatalf("primeiro horário deveria ser 10:20: %v", disp.Horarios)
	}

	// Item agendado (10:20-11:00) some da lista; vizinhos que só encostam continuam.
	agoraTeste = time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	a.repo.itens = []Agendamento{{ID: "ag-1", AgenteID: "agente-1", Data: "2026-12-28", HoraInicio: "10:20", HoraFim: "11:00", Status: StatusConfirmado}}
	disp, err = a.svc.Horarios(ctx, "chave", "item-corte", "2026-12-28")
	if err != nil {
		t.Fatalf("Horarios com agendamento: %v", err)
	}
	for _, hora := range disp.Horarios {
		if hora == "10:20" {
			t.Fatalf("horário ocupado não deveria aparecer: %v", disp.Horarios)
		}
	}
	if disp.Horarios[1] != "09:40" || disp.Horarios[2] != "11:00" || len(disp.Horarios) != 10 {
		t.Fatalf("grade com um agendamento inesperada: %v", disp.Horarios)
	}

	// Item sem duração (produto físico), duração em dias (produto virtual), inativo/inexistente.
	e := exigirAppErr(t, func() error { _, err := a.svc.Horarios(ctx, "chave", "item-camiseta", "2026-12-28"); return err }(), http.StatusUnprocessableEntity, "validacao")
	if e.Campos["item_id"] == "" {
		t.Fatalf("faltou erro do campo item_id: %+v", e.Campos)
	}
	exigirAppErr(t, func() error { _, err := a.svc.Horarios(ctx, "chave", "item-curso", "2026-12-28"); return err }(), http.StatusUnprocessableEntity, "validacao")
	exigirAppErr(t, func() error { _, err := a.svc.Horarios(ctx, "chave", "item-inativo", "2026-12-28"); return err }(), http.StatusNotFound, "item_nao_encontrado")
	exigirAppErr(t, func() error { _, err := a.svc.Horarios(ctx, "chave", "nao-existe", "2026-12-28"); return err }(), http.StatusNotFound, "item_nao_encontrado")
	e = exigirAppErr(t, func() error { _, err := a.svc.Horarios(ctx, "chave", "item-corte", "28/12/2026"); return err }(), http.StatusUnprocessableEntity, "validacao")
	if e.Campos["data"] == "" {
		t.Fatalf("faltou erro do campo data: %+v", e.Campos)
	}

	// Agenda fechada: 409 agendamento_indisponivel.
	fechado := agenteTeste()
	fechado.Regras.HorariosPorDia = map[string]agente.HorarioDia{}
	f := novoAmbiente(fechado)
	exigirAppErr(t, func() error { _, err := f.svc.Horarios(ctx, "chave", "item-corte", "2026-12-28"); return err }(), http.StatusConflict, "agendamento_indisponivel")
}

func TestAgendar(t *testing.T) {
	agoraTeste = time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	a := novoAmbiente(agenteTeste())
	ctx := context.Background()
	entrada := EntradaAgendar{
		ItemID: "item-corte", Data: "2026-12-28", HoraInicio: "09:40",
		ClienteNome: "Carlos", ClienteContato: "11988887777", Observacao: "Primeira visita",
	}

	// Validação de campos obrigatórios.
	_, err := a.svc.Agendar(ctx, "chave", EntradaAgendar{ItemID: "item-corte"})
	e := exigirAppErr(t, err, http.StatusUnprocessableEntity, "validacao")
	for _, campo := range []string{"data", "hora_inicio", "cliente_nome", "cliente_contato"} {
		if e.Campos[campo] == "" {
			t.Errorf("faltou erro do campo %q: %+v", campo, e.Campos)
		}
	}
	if len(a.repo.itens) != 0 {
		t.Fatal("validação inválida não pode gravar agendamento")
	}

	// Horário fora da grade (09:10) e data passada são validação 422.
	e = exigirAppErr(t, func() error {
		_, err := a.svc.Agendar(ctx, "chave", EntradaAgendar{ItemID: "item-corte", Data: "2026-12-28", HoraInicio: "09:10", ClienteNome: "Carlos", ClienteContato: "11988887777"})
		return err
	}(), http.StatusUnprocessableEntity, "validacao")
	if e.Campos["hora_inicio"] == "" {
		t.Fatalf("faltou erro de hora_inicio: %+v", e.Campos)
	}
	e = exigirAppErr(t, func() error {
		_, err := a.svc.Agendar(ctx, "chave", EntradaAgendar{ItemID: "item-corte", Data: "2026-12-25", HoraInicio: "09:00", ClienteNome: "Carlos", ClienteContato: "11988887777"})
		return err
	}(), http.StatusUnprocessableEntity, "validacao")
	if e.Campos["data"] == "" {
		t.Fatalf("faltou erro de data: %+v", e.Campos)
	}
	// Horário no intervalo (12:20) é recusado como validação.
	e = exigirAppErr(t, func() error {
		_, err := a.svc.Agendar(ctx, "chave", EntradaAgendar{ItemID: "item-corte", Data: "2026-12-28", HoraInicio: "12:20", ClienteNome: "Carlos", ClienteContato: "11988887777"})
		return err
	}(), http.StatusUnprocessableEntity, "validacao")
	if e.Campos["hora_inicio"] == "" {
		t.Fatalf("faltou erro de hora_inicio (intervalo): %+v", e.Campos)
	}

	// Agendamento válido.
	novo, err := a.svc.Agendar(ctx, "chave", entrada)
	if err != nil {
		t.Fatalf("Agendar: %v", err)
	}
	if novo.ID == "" || novo.AgenteID != "agente-1" || novo.ItemID != "item-corte" || novo.ItemNome != "Corte masculino" ||
		novo.Data != "2026-12-28" || novo.HoraInicio != "09:40" || novo.HoraFim != "10:20" || novo.Status != StatusConfirmado ||
		novo.ClienteNome != "Carlos" || novo.ClienteContato != "11988887777" || novo.Observacao != "Primeira visita" {
		t.Fatalf("agendamento criado inesperado: %+v", novo)
	}
	if len(a.repo.itens) != 1 {
		t.Fatalf("agendamento deveria estar no repositório: %+v", a.repo.itens)
	}

	// Mesmo horário de novo: 409 horario_indisponivel.
	exigirAppErr(t, func() error { _, err := a.svc.Agendar(ctx, "chave", entrada); return err }(), http.StatusConflict, "horario_indisponivel")
	// Horário da grade que encosta no agendamento (10:20) continua livre; o 10:20 já está livre e o 09:40 ocupado.
	seguinte := entrada
	seguinte.HoraInicio = "10:20"
	seguinte.ClienteNome = "Dora"
	if _, err := a.svc.Agendar(ctx, "chave", seguinte); err != nil {
		t.Fatalf("horário vizinho (10:20) deveria estar livre: %v", err)
	}
	// 10:20 agora ocupado (10:20-11:00): 11:00 continua livre, mas 10:20 já não.
	exigirAppErr(t, func() error { _, err := a.svc.Agendar(ctx, "chave", seguinte); return err }(), http.StatusConflict, "horario_indisponivel")

	// Item de 30 min em grade própria: 09:00 e 09:30 ok, 09:15 fora da grade.
	barba := EntradaAgendar{ItemID: "item-barba", Data: "2026-12-28", HoraInicio: "09:00", ClienteNome: "Eva", ClienteContato: "eva@exemplo.com"}
	agendada, err := a.svc.Agendar(ctx, "chave", barba)
	if err != nil || agendada.HoraFim != "09:30" {
		t.Fatalf("agendamento de 30 min inesperado: %+v / %v", agendada, err)
	}
	barba.HoraInicio = "09:15"
	exigirAppErr(t, func() error { _, err := a.svc.Agendar(ctx, "chave", barba); return err }(), http.StatusUnprocessableEntity, "validacao")

	// Corrida na gravação (repositório devolve ErrHorarioOcupado): 409 horario_indisponivel.
	b := novoAmbiente(agenteTeste())
	b.repo.erro = ErrHorarioOcupado
	exigirAppErr(t, func() error { _, err := b.svc.Agendar(ctx, "chave", entrada); return err }(), http.StatusConflict, "horario_indisponivel")

	// Erro genérico do repositório é propagado.
	b.repo.erro = errors.New("banco fora do ar")
	if _, err := b.svc.Agendar(ctx, "chave", entrada); err == nil || errors.As(err, new(*apperr.Error)) {
		t.Fatalf("erro interno do repositório deveria ser propagado: %v", err)
	}
}

func TestDuracaoEUtilitarios(t *testing.T) {
	casos := []struct {
		item    catalogo.Item
		minutos int
		ok      bool
	}{
		{catalogo.Item{Duracao: inteiro(40), DuracaoUnidade: catalogo.UnidadeMinuto}, 40, true},
		{catalogo.Item{Duracao: inteiro(2), DuracaoUnidade: catalogo.UnidadeHora}, 120, true},
		{catalogo.Item{Duracao: inteiro(30), DuracaoUnidade: catalogo.UnidadeDia}, 0, false},
		{catalogo.Item{Duracao: nil, DuracaoUnidade: catalogo.UnidadeMinuto}, 0, false},
		{catalogo.Item{Duracao: inteiro(0), DuracaoUnidade: catalogo.UnidadeMinuto}, 0, false},
	}
	for _, caso := range casos {
		minutos, ok := duracaoAgendavel(caso.item)
		if ok != caso.ok || minutos != caso.minutos {
			t.Errorf("duracaoAgendavel(%+v) = %d/%v, quer %d/%v", caso.item, minutos, ok, caso.minutos, caso.ok)
		}
	}
	for valor, esperado := range map[string]int{"00:00": 0, "09:00": 540, "18:30": 1110, "23:59": 1439} {
		if obtido, ok := minutosDoHorario(valor); !ok || obtido != esperado {
			t.Errorf("minutosDoHorario(%q) = %d/%v, quer %d", valor, obtido, ok, esperado)
		}
	}
	for _, invalido := range []string{"", "9:00", "24:00", "12:60", "12h00", "ab:cd", "12:0"} {
		if _, ok := minutosDoHorario(invalido); ok {
			t.Errorf("minutosDoHorario(%q) deveria ser inválido", invalido)
		}
	}
	if formatarMinutos(540) != "09:00" || formatarMinutos(1110) != "18:30" || formatarMinutos(0) != "00:00" {
		t.Errorf("formatarMinutos inesperado: %q %q %q", formatarMinutos(540), formatarMinutos(1110), formatarMinutos(0))
	}
	if strings.TrimSpace(formatarMinutos(1439)) != "23:59" {
		t.Errorf("formatarMinutos(1439) = %q", formatarMinutos(1439))
	}
}

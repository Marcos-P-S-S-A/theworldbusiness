package agente

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

func erroApp(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var erro *apperr.Error
	if !errors.As(err, &erro) {
		t.Fatalf("esperava *apperr.Error, veio %T (%v)", err, err)
	}
	return erro
}

type repoFake struct {
	agentes      map[string]*Agente
	manuais      map[string][]byte
	nomesManuais map[string]string
}

func novoRepoFake() *repoFake {
	return &repoFake{
		agentes:      map[string]*Agente{},
		manuais:      map[string][]byte{},
		nomesManuais: map[string]string{},
	}
}

func copiarAgente(a *Agente) *Agente {
	copia := *a
	copia.Regras.Modalidades = append([]string{}, a.Regras.Modalidades...)
	copia.Regras.DiasFuncionamento = append([]int{}, a.Regras.DiasFuncionamento...)
	copia.Regras.TiposProduto = append([]string{}, a.Regras.TiposProduto...)
	copia.Regras.HorariosPorDia = map[string]HorarioDia{}
	for k, v := range a.Regras.HorariosPorDia {
		copia.Regras.HorariosPorDia[k] = v
	}
	return &copia
}

func (r *repoFake) ListarPorEmpresa(_ context.Context, empresaID string) ([]Agente, error) {
	lista := make([]Agente, 0)
	for _, a := range r.agentes {
		if a.EmpresaID == empresaID {
			lista = append(lista, *copiarAgente(a))
		}
	}
	return lista, nil
}

func (r *repoFake) BuscarPorID(_ context.Context, id string) (*Agente, error) {
	a, ok := r.agentes[id]
	if !ok {
		return nil, ErrNaoEncontrado
	}
	return copiarAgente(a), nil
}

func (r *repoFake) Criar(_ context.Context, a *Agente) error {
	agora := time.Now()
	a.CriadoEm, a.AtualizadoEm = agora, agora
	r.agentes[a.ID] = copiarAgente(a)
	return nil
}

func (r *repoFake) Atualizar(_ context.Context, a *Agente) error {
	if _, ok := r.agentes[a.ID]; !ok {
		return ErrNaoEncontrado
	}
	a.AtualizadoEm = time.Now()
	r.agentes[a.ID] = copiarAgente(a)
	return nil
}

func (r *repoFake) Excluir(_ context.Context, id string) error {
	delete(r.agentes, id)
	delete(r.manuais, id)
	delete(r.nomesManuais, id)
	return nil
}

func (r *repoFake) AtualizarStatus(_ context.Context, id, status string) error {
	a, ok := r.agentes[id]
	if !ok {
		return ErrNaoEncontrado
	}
	a.Status = status
	return nil
}

func (r *repoFake) SalvarManualPDF(_ context.Context, id, nome string, conteudo []byte) error {
	r.manuais[id] = append([]byte{}, conteudo...)
	r.nomesManuais[id] = nome
	return nil
}

func (r *repoFake) RemoverManualPDF(_ context.Context, id string) error {
	delete(r.manuais, id)
	delete(r.nomesManuais, id)
	return nil
}

func (r *repoFake) BuscarManualPDF(_ context.Context, id string) (string, []byte, error) {
	conteudo, ok := r.manuais[id]
	if !ok {
		return "", nil, ErrManualNaoEncontrado
	}
	return r.nomesManuais[id], append([]byte{}, conteudo...), nil
}

type empresasFake struct {
	porUsuario map[string]string
	nomes      map[string]string
}

func (f empresasFake) IDDoUsuario(_ context.Context, usuarioID string) (string, error) {
	id, ok := f.porUsuario[usuarioID]
	if !ok {
		return "", apperr.Conflito("empresa_nao_cadastrada", "Cadastre a empresa antes de continuar.")
	}
	return id, nil
}

func (f empresasFake) NomeDoUsuario(_ context.Context, usuarioID string) (string, error) {
	return f.nomes[usuarioID], nil
}

type assinaturasFake struct {
	ativas map[string]bool
}

func (f assinaturasFake) TemAtiva(_ context.Context, agenteID string) (bool, error) {
	return f.ativas[agenteID], nil
}

func entradaCompleta() Entrada {
	return Entrada{
		Nome:                  " Bia ",
		Apresentacao:          " Atendimento da Barbearia do Zé ",
		NomeResponsavel:       " Ana ",
		WhatsAppResponsavel:   "(11) 99999-0000",
		WhatsAppTransferencia: "+55 11 98888-7777",
		Regras: Regras{
			RealizaAgendamentos: true,
			Modalidades:         []string{ModalidadeLocalAtendimento, ModalidadeLocalAtendimento, ModalidadeVaiAteCliente},
			GerenciaAgenda:      true,
			DiasFuncionamento:   []int{0, 2},
			HorariosPorDia: map[string]HorarioDia{
				"0": {Abertura: "09:00", Fechamento: "18:00", IntervaloInicio: "12:00", IntervaloFim: "13:00"},
				"2": {Abertura: "09:00", Fechamento: "17:00"},
			},
			VendeProdutos: true,
			TiposProduto:  []string{TipoProdutoVirtual, TipoProdutoVirtual, TipoProdutoFisico},
			RegrasLimite:  "  Nunca dar desconto.  ",
		},
	}
}

func TestValidarRegras(t *testing.T) {
	valida := NormalizarRegras(entradaCompleta().Regras)
	if campos := ValidarRegras(valida); len(campos) != 0 {
		t.Fatalf("regras válidas rejeitadas: %+v", campos)
	}

	casos := []struct {
		nome   string
		editar func(r *Regras)
		campo  string
	}{
		{"agendamentos sem modalidade", func(r *Regras) { r.Modalidades = []string{} }, "regras.modalidades"},
		{"modalidade inválida", func(r *Regras) { r.Modalidades = []string{"telepatia"} }, "regras.modalidades"},
		{"agenda sem dias", func(r *Regras) { r.DiasFuncionamento = []int{}; r.HorariosPorDia = map[string]HorarioDia{} }, "regras.dias_funcionamento"},
		{"dia fora do intervalo", func(r *Regras) { r.DiasFuncionamento = []int{0, 9} }, "regras.dias_funcionamento"},
		{"dia sem horário", func(r *Regras) { delete(r.HorariosPorDia, "2") }, "regras.horarios_por_dia"},
		{"horário para dia não selecionado", func(r *Regras) {
			r.HorariosPorDia["1"] = HorarioDia{Abertura: "08:00", Fechamento: "12:00"}
		}, "regras.horarios_por_dia"},
		{"abertura fora do formato 24h", func(r *Regras) {
			r.HorariosPorDia["0"] = HorarioDia{Abertura: "9:00", Fechamento: "18:00"}
		}, "regras.horarios_por_dia"},
		{"hora 24 inválida", func(r *Regras) {
			r.HorariosPorDia["0"] = HorarioDia{Abertura: "24:00", Fechamento: "18:00"}
		}, "regras.horarios_por_dia"},
		{"fechamento antes da abertura", func(r *Regras) {
			r.HorariosPorDia["2"] = HorarioDia{Abertura: "17:00", Fechamento: "09:00"}
		}, "regras.horarios_por_dia"},
		{"intervalo só com início", func(r *Regras) {
			r.HorariosPorDia["2"] = HorarioDia{Abertura: "09:00", Fechamento: "17:00", IntervaloInicio: "12:00"}
		}, "regras.horarios_por_dia"},
		{"intervalo fora do expediente", func(r *Regras) {
			r.HorariosPorDia["2"] = HorarioDia{Abertura: "09:00", Fechamento: "17:00", IntervaloInicio: "08:00", IntervaloFim: "12:00"}
		}, "regras.horarios_por_dia"},
		{"tipo de produto inválido", func(r *Regras) { r.TiposProduto = []string{"servico"} }, "regras.tipos_produto"},
		{"regras_limite longa", func(r *Regras) { r.RegrasLimite = strings.Repeat("a", 5001) }, "regras.regras_limite"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			regras := NormalizarRegras(entradaCompleta().Regras)
			caso.editar(&regras)
			campos := ValidarRegras(regras)
			if campos[caso.campo] == "" {
				t.Fatalf("esperava erro em %s; veio %+v", caso.campo, campos)
			}
		})
	}
}

func TestNormalizarRegrasHierarquia(t *testing.T) {
	r := NormalizarRegras(Regras{
		RealizaAgendamentos: false,
		Modalidades:         []string{ModalidadeLocalAtendimento},
		GerenciaAgenda:      true,
		DiasFuncionamento:   []int{0},
		HorariosPorDia:      map[string]HorarioDia{"0": {Abertura: "09:00", Fechamento: "18:00"}},
		VendeProdutos:       false,
		TiposProduto:        []string{TipoProdutoVirtual},
	})
	if len(r.Modalidades) != 0 || r.GerenciaAgenda || len(r.DiasFuncionamento) != 0 || len(r.HorariosPorDia) != 0 {
		t.Fatalf("sem agendamentos, níveis inferiores deveriam ser limpos: %+v", r)
	}
	if len(r.TiposProduto) != 0 {
		t.Fatalf("sem vendas, tipos de produto deveriam ser limpos: %+v", r)
	}
	if campos := ValidarRegras(r); len(campos) != 0 {
		t.Fatalf("regras normalizadas deveriam ser válidas: %+v", campos)
	}

	// Sem agendamentos, mas com gerencia_agenda marcada: a normalização limpa o nível.
	r2 := NormalizarRegras(Regras{RealizaAgendamentos: false, GerenciaAgenda: true})
	if r2.GerenciaAgenda {
		t.Fatal("gerencia_agenda deveria ser limpa sem agendamentos")
	}

	// Entrada completa é normalizada (dedupe, trim).
	completa := NormalizarRegras(entradaCompleta().Regras)
	if len(completa.Modalidades) != 2 {
		t.Fatalf("modalidades deveriam ser deduplicadas: %+v", completa.Modalidades)
	}
	if len(completa.TiposProduto) != 2 || completa.RegrasLimite != "Nunca dar desconto." {
		t.Fatalf("normalização inesperada: %+v", completa)
	}
	if len(completa.DiasFuncionamento) != 2 {
		t.Fatalf("dias inesperados: %+v", completa.DiasFuncionamento)
	}
}

func TestAgenteCriarPublicarEExcluir(t *testing.T) {
	ctx := context.Background()
	repo := novoRepoFake()
	empresas := empresasFake{porUsuario: map[string]string{"u1": "e1", "u2": "e2"}}
	assinaturas := assinaturasFake{ativas: map[string]bool{}}
	svc := Novo(repo, empresas, assinaturas)

	// Sem empresa cadastrada.
	semEmpresa := Novo(repo, empresasFake{porUsuario: map[string]string{}}, assinaturas)
	_, err := semEmpresa.Criar(ctx, "u9", entradaCompleta())
	if ae := erroApp(t, err); ae.Status != 409 || ae.Codigo != "empresa_nao_cadastrada" {
		t.Fatalf("sem empresa: %+v", ae)
	}

	// Entrada inválida.
	invalida := entradaCompleta()
	invalida.Nome = ""
	invalida.WhatsAppTransferencia = "abc"
	invalida.Regras.Modalidades = nil
	_, err = svc.Criar(ctx, "u1", invalida)
	ae := erroApp(t, err)
	if ae.Status != 422 || ae.Campos["nome"] == "" || ae.Campos["whatsapp_transferencia"] == "" || ae.Campos["regras.modalidades"] == "" {
		t.Fatalf("validação da entrada: %+v", ae)
	}

	criado, err := svc.Criar(ctx, "u1", entradaCompleta())
	if err != nil {
		t.Fatalf("Criar: %v", err)
	}
	if criado.ID == "" || criado.EmpresaID != "e1" || criado.Status != StatusRascunho {
		t.Fatalf("agente criado inesperado: %+v", criado)
	}
	if criado.Nome != "Bia" || criado.Regras.RegrasLimite != "Nunca dar desconto." || len(criado.Regras.Modalidades) != 2 {
		t.Fatalf("agente criado não foi normalizado: %+v", criado)
	}

	// Listagem por empresa.
	lista, err := svc.Listar(ctx, "u1")
	if err != nil || len(lista) != 1 || lista[0].ID != criado.ID {
		t.Fatalf("Listar = %+v, %v", lista, err)
	}
	if listaOutro, err := svc.Listar(ctx, "u2"); err != nil || len(listaOutro) != 0 {
		t.Fatalf("Listar de outro usuário = %+v, %v", listaOutro, err)
	}

	// Isolamento entre empresas.
	if _, err := svc.Obter(ctx, "u2", criado.ID); erroApp(t, err).Codigo != "agente_nao_encontrado" {
		t.Fatal("outro usuário não pode ver o agente")
	}
	if _, err := svc.Obter(ctx, "u1", "inexistente"); erroApp(t, err).Status != 404 {
		t.Fatal("agente inexistente deveria ser 404")
	}

	// Publicar sem assinatura ativa é bloqueado (gating).
	_, err = svc.Publicar(ctx, "u1", criado.ID)
	if ae := erroApp(t, err); ae.Status != 402 || ae.Codigo != "assinatura_inativa" {
		t.Fatalf("publicar sem assinatura: %+v", ae)
	}
	if repo.agentes[criado.ID].Status != StatusRascunho {
		t.Fatal("status não deveria mudar sem assinatura")
	}

	assinaturas.ativas[criado.ID] = true
	publicado, err := svc.Publicar(ctx, "u1", criado.ID)
	if err != nil || publicado.Status != StatusPublicado {
		t.Fatalf("Publicar = %+v, %v", publicado, err)
	}
	if repo.agentes[criado.ID].Status != StatusPublicado {
		t.Fatal("status deveria ser publicado no repositório")
	}
	// Publicar de novo é idempotente.
	if _, err := svc.Publicar(ctx, "u1", criado.ID); err != nil {
		t.Fatalf("Publicar repetido: %v", err)
	}
	despublicado, err := svc.Despublicar(ctx, "u1", criado.ID)
	if err != nil || despublicado.Status != StatusRascunho {
		t.Fatalf("Despublicar = %+v, %v", despublicado, err)
	}

	// Atualizar.
	entrada := entradaCompleta()
	entrada.Nome = "Bia 2"
	entrada.Regras.RealizaAgendamentos = false
	atualizado, err := svc.Atualizar(ctx, "u1", criado.ID, entrada)
	if err != nil {
		t.Fatalf("Atualizar: %v", err)
	}
	if atualizado.Nome != "Bia 2" || atualizado.Regras.RealizaAgendamentos || len(atualizado.Regras.Modalidades) != 0 {
		t.Fatalf("atualização inesperada: %+v", atualizado)
	}
	if _, err := svc.Atualizar(ctx, "u2", criado.ID, entrada); erroApp(t, err).Status != 404 {
		t.Fatal("outro usuário não pode atualizar")
	}

	// Resumo para o catálogo.
	resumo, err := svc.ResumoCatalogo(ctx, "u1", criado.ID)
	if err != nil || resumo.RealizaAgendamentos || !resumo.VendeProdutos || len(resumo.TiposProduto) != 2 {
		t.Fatalf("ResumoCatalogo = %+v, %v", resumo, err)
	}
}

func TestManualPdfDoAgente(t *testing.T) {
	ctx := context.Background()
	repo := novoRepoFake()
	svc := Novo(repo, empresasFake{porUsuario: map[string]string{"u1": "e1", "u2": "e2"}}, assinaturasFake{})

	agente, err := svc.Criar(ctx, "u1", entradaCompleta())
	if err != nil {
		t.Fatalf("Criar: %v", err)
	}

	if nome, conteudo, err := svc.ManualPDF(ctx, "u1", agente.ID); err != nil || nome != "" || len(conteudo) != 0 {
		t.Fatalf("agente sem manual deveria devolver vazio: nome=%q conteudo=%d err=%v", nome, len(conteudo), err)
	}

	if err := svc.SalvarManualPDF(ctx, "u1", agente.ID, "manual.pdf", []byte("nao sou pdf")); erroApp(t, err).Campos["arquivo"] == "" {
		t.Fatal("arquivo não-PDF deveria ser rejeitado")
	}
	if err := svc.SalvarManualPDF(ctx, "u1", agente.ID, "manual.pdf", nil); erroApp(t, err).Campos["arquivo"] == "" {
		t.Fatal("arquivo vazio deveria ser rejeitado")
	}
	grande := append([]byte("%PDF-1.7\n"), make([]byte, TamanhoMaximoManualPDF)...)
	if err := svc.SalvarManualPDF(ctx, "u1", agente.ID, "manual.pdf", grande); erroApp(t, err).Campos["arquivo"] == "" {
		t.Fatal("PDF acima de 10 MB deveria ser rejeitado")
	}

	conteudo := []byte("%PDF-1.7\nconteudo do manual")
	if err := svc.SalvarManualPDF(ctx, "u1", agente.ID, "../../ruim/Manual da Barbearia.PDF", conteudo); err != nil {
		t.Fatalf("SalvarManualPDF: %v", err)
	}
	nome, salvo, err := repo.BuscarManualPDF(ctx, agente.ID)
	if err != nil {
		t.Fatalf("BuscarManualPDF: %v", err)
	}
	if nome != "Manual da Barbearia.PDF" {
		t.Fatalf("nome do arquivo = %q", nome)
	}
	if string(salvo) != string(conteudo) {
		t.Fatal("conteúdo salvo difere do enviado")
	}
	if nomeLido, conteudoLido, err := svc.ManualPDF(ctx, "u1", agente.ID); err != nil || nomeLido != "Manual da Barbearia.PDF" || string(conteudoLido) != string(conteudo) {
		t.Fatalf("ManualPDF = %q, %q, %v", nomeLido, string(conteudoLido), err)
	}
	if _, _, err := svc.ManualPDF(ctx, "u2", agente.ID); erroApp(t, err).Status != 404 {
		t.Fatal("outro usuário não pode ler o manual")
	}

	if err := svc.SalvarManualPDF(ctx, "u2", agente.ID, "manual.pdf", conteudo); erroApp(t, err).Status != 404 {
		t.Fatal("outro usuário não pode enviar manual")
	}
	if err := svc.RemoverManualPDF(ctx, "u2", agente.ID); erroApp(t, err).Status != 404 {
		t.Fatal("outro usuário não pode remover manual")
	}
	if err := svc.RemoverManualPDF(ctx, "u1", agente.ID); err != nil {
		t.Fatalf("RemoverManualPDF: %v", err)
	}
	if _, _, err := repo.BuscarManualPDF(ctx, agente.ID); !errors.Is(err, ErrManualNaoEncontrado) {
		t.Fatalf("manual deveria ter sido removido: %v", err)
	}
}

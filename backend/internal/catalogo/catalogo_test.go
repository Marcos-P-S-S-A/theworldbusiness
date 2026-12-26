package catalogo

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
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
	itens map[string]*Item
}

func novoRepoFake() *repoFake { return &repoFake{itens: map[string]*Item{}} }

func copiarItem(i *Item) *Item {
	copia := *i
	if i.Duracao != nil {
		d := *i.Duracao
		copia.Duracao = &d
	}
	return &copia
}

func (r *repoFake) nomeEmUso(agenteID, nomeNormalizado, ignorarID string) bool {
	for _, item := range r.itens {
		if item.ID != ignorarID && item.AgenteID == agenteID && item.NomeNormalizado == nomeNormalizado {
			return true
		}
	}
	return false
}

func (r *repoFake) ListarPorAgente(_ context.Context, agenteID string) ([]Item, error) {
	lista := make([]Item, 0)
	for _, item := range r.itens {
		if item.AgenteID == agenteID {
			lista = append(lista, *copiarItem(item))
		}
	}
	sort.Slice(lista, func(a, b int) bool { return lista[a].Nome < lista[b].Nome })
	return lista, nil
}

func (r *repoFake) BuscarPorID(_ context.Context, id string) (*Item, error) {
	item, ok := r.itens[id]
	if !ok {
		return nil, ErrNaoEncontrado
	}
	return copiarItem(item), nil
}

func (r *repoFake) Criar(_ context.Context, item *Item) error {
	if r.nomeEmUso(item.AgenteID, item.NomeNormalizado, "") {
		return ErrNomeDuplicado
	}
	agora := time.Now()
	item.CriadoEm, item.AtualizadoEm = agora, agora
	r.itens[item.ID] = copiarItem(item)
	return nil
}

func (r *repoFake) Atualizar(_ context.Context, item *Item) error {
	if _, ok := r.itens[item.ID]; !ok {
		return ErrNaoEncontrado
	}
	if r.nomeEmUso(item.AgenteID, item.NomeNormalizado, item.ID) {
		return ErrNomeDuplicado
	}
	item.AtualizadoEm = time.Now()
	r.itens[item.ID] = copiarItem(item)
	return nil
}

func (r *repoFake) Excluir(_ context.Context, id string) error {
	delete(r.itens, id)
	return nil
}

func (r *repoFake) ContarPorAgente(_ context.Context, agenteID string) (int, error) {
	total := 0
	for _, item := range r.itens {
		if item.AgenteID == agenteID {
			total++
		}
	}
	return total, nil
}

type agentesFake struct {
	donos   map[string]string // agenteID -> usuarioID
	resumos map[string]agente.ResumoCatalogo
}

func (f agentesFake) ResumoCatalogo(_ context.Context, usuarioID, agenteID string) (agente.ResumoCatalogo, error) {
	if dono, ok := f.donos[agenteID]; !ok || dono != usuarioID {
		return agente.ResumoCatalogo{}, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
	}
	return f.resumos[agenteID], nil
}

func TestNormalizar(t *testing.T) {
	casos := map[string]string{
		"  Corte Degradê  ":         "corte degrade",
		"Açaí / Tapioca!!":          "acai tapioca",
		"Pão de Queijo":             "pao de queijo",
		"SERVIÇO":                   "servico",
		"Coração-Ñ":                 "coracao n",
		"!!!":                       "",
		"   ":                       "",
		"Curso 100% Online (2026!)": "curso 100 online 2026",
	}
	for entrada, esperado := range casos {
		if obtido := Normalizar(entrada); obtido != esperado {
			t.Errorf("Normalizar(%q) = %q, quer %q", entrada, obtido, esperado)
		}
	}
}

func TestValidarEntrada(t *testing.T) {
	resumoCompleto := agente.ResumoCatalogo{RealizaAgendamentos: true, VendeProdutos: true}
	duracao := func(v int) *int { return &v }

	casos := []struct {
		nome    string
		entrada Entrada
		resumo  agente.ResumoCatalogo
		campo   string
	}{
		{"serviço válido", Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 4500, Duracao: duracao(30)}, resumoCompleto, ""},
		{"produto físico sem duração", Entrada{Nome: "Pomada", Tipo: TipoProdutoFisico, PrecoCentavos: 3990}, resumoCompleto, ""},
		{"produto virtual com duração em dia", Entrada{Nome: "Curso", Tipo: TipoProdutoVirtual, PrecoCentavos: 9970, Duracao: duracao(7)}, resumoCompleto, ""},
		{"imóvel válido", Entrada{Nome: "Apartamento", Tipo: TipoImovel, PrecoCentavos: 35000000}, resumoCompleto, ""},
		{"nome vazio", Entrada{Nome: "  ", Tipo: TipoServico, PrecoCentavos: 10, Duracao: duracao(10)}, resumoCompleto, "nome"},
		{"nome sem letras", Entrada{Nome: "!!!", Tipo: TipoServico, PrecoCentavos: 10, Duracao: duracao(10)}, resumoCompleto, "nome"},
		{"tipo inválido", Entrada{Nome: "X", Tipo: "aluguel", PrecoCentavos: 10}, resumoCompleto, "tipo"},
		{"preço negativo", Entrada{Nome: "X", Tipo: TipoServico, PrecoCentavos: -1, Duracao: duracao(10)}, resumoCompleto, "preco_centavos"},
		{"serviço sem duração", Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 100}, resumoCompleto, "duracao"},
		{"produto virtual sem duração", Entrada{Nome: "Curso", Tipo: TipoProdutoVirtual, PrecoCentavos: 100}, resumoCompleto, "duracao"},
		{"duração zero", Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 100, Duracao: duracao(0)}, resumoCompleto, "duracao"},
		{"unidade sem duração", Entrada{Nome: "Pomada", Tipo: TipoProdutoFisico, PrecoCentavos: 100, DuracaoUnidade: "hora"}, resumoCompleto, "duracao_unidade"},
		{"unidade inválida", Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 100, Duracao: duracao(10), DuracaoUnidade: "semana"}, resumoCompleto, "duracao_unidade"},
		{"produto virtual em horas", Entrada{Nome: "Curso", Tipo: TipoProdutoVirtual, PrecoCentavos: 100, Duracao: duracao(2), DuracaoUnidade: "hora"}, resumoCompleto, "duracao_unidade"},
		{"link inválido", Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 100, Duracao: duracao(10), Link: "ftp://exemplo.com"}, resumoCompleto, "link"},
		{"link sem host", Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 100, Duracao: duracao(10), Link: "https://"}, resumoCompleto, "link"},
		{"serviço sem agendamentos no agente", Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 100, Duracao: duracao(10)}, agente.ResumoCatalogo{VendeProdutos: true}, "tipo"},
		{"produto sem vendas no agente", Entrada{Nome: "Pomada", Tipo: TipoProdutoFisico, PrecoCentavos: 100}, agente.ResumoCatalogo{RealizaAgendamentos: true}, "tipo"},
		{"tipo não habilitado", Entrada{Nome: "Casa", Tipo: TipoImovel, PrecoCentavos: 100}, agente.ResumoCatalogo{RealizaAgendamentos: true, VendeProdutos: true, TiposProduto: []string{TipoProdutoFisico}}, "tipo"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			validado, campos := validarEntrada(caso.entrada, caso.resumo)
			if caso.campo == "" {
				if len(campos) != 0 {
					t.Fatalf("não esperava erros; veio %+v", campos)
				}
				if validado.nomeNormalizado == "" {
					t.Fatal("nome normalizado não pode ser vazio")
				}
				return
			}
			if campos[caso.campo] == "" {
				t.Fatalf("esperava erro no campo %s; veio %+v", caso.campo, campos)
			}
		})
	}

	// Unidade padrão: minuto para serviço, dia para produto virtual.
	servico, _ := validarEntrada(Entrada{Nome: "Corte", Tipo: TipoServico, PrecoCentavos: 4500, Duracao: duracao(30)}, resumoCompleto)
	if servico.duracaoUnidade != UnidadeMinuto {
		t.Fatalf("unidade padrão do serviço = %q", servico.duracaoUnidade)
	}
	virtual, _ := validarEntrada(Entrada{Nome: "Curso", Tipo: TipoProdutoVirtual, PrecoCentavos: 9970, Duracao: duracao(7)}, resumoCompleto)
	if virtual.duracaoUnidade != UnidadeDia {
		t.Fatalf("unidade padrão do produto virtual = %q", virtual.duracaoUnidade)
	}
	fisico, _ := validarEntrada(Entrada{Nome: "Pomada", Tipo: TipoProdutoFisico, PrecoCentavos: 3990}, resumoCompleto)
	if fisico.duracao != nil || fisico.duracaoUnidade != "" {
		t.Fatalf("produto físico sem duração: %+v", fisico)
	}
}

func TestCatalogoFluxoELimites(t *testing.T) {
	ctx := context.Background()
	repo := novoRepoFake()
	agentes := agentesFake{
		donos: map[string]string{"a1": "u1", "a2": "u1"},
		resumos: map[string]agente.ResumoCatalogo{
			"a1": {RealizaAgendamentos: true, VendeProdutos: true},
			"a2": {RealizaAgendamentos: true, VendeProdutos: false},
		},
	}
	svc := Novo(repo, agentes)

	duracao := 30
	criado, err := svc.Criar(ctx, "u1", "a1", Entrada{
		Nome: "Corte Degradê", Tipo: TipoServico, PrecoCentavos: 4500, Duracao: &duracao,
	})
	if err != nil {
		t.Fatalf("Criar: %v", err)
	}
	if criado.ID == "" || criado.AgenteID != "a1" || !criado.Ativo || criado.NomeNormalizado != "corte degrade" || criado.DuracaoUnidade != UnidadeMinuto {
		t.Fatalf("item criado inesperado: %+v", criado)
	}

	// Nome duplicado (normalizado).
	_, err = svc.Criar(ctx, "u1", "a1", Entrada{Nome: "corte degrade!", Tipo: TipoServico, PrecoCentavos: 5000, Duracao: &duracao})
	if ae := erroApp(t, err); ae.Status != 409 || ae.Codigo != "nome_duplicado" {
		t.Fatalf("duplicado: %+v", ae)
	}

	// Validação de negócio (produto não habilitado no agente).
	_, err = svc.Criar(ctx, "u1", "a2", Entrada{Nome: "Pomada", Tipo: TipoProdutoFisico, PrecoCentavos: 3990})
	if ae := erroApp(t, err); ae.Status != 422 || ae.Campos["tipo"] == "" {
		t.Fatalf("produto não habilitado: %+v", ae)
	}

	// Outro usuário não enxerga nem altera o agente.
	if _, err := svc.Listar(ctx, "u2", "a1"); erroApp(t, err).Codigo != "agente_nao_encontrado" {
		t.Fatal("outro usuário não pode listar o catálogo")
	}

	// Atualizar e isolar por dono.
	desativado := false
	atualizado, err := svc.Atualizar(ctx, "u1", criado.ID, Entrada{
		Nome: "Corte Máquina", Tipo: TipoServico, PrecoCentavos: 3500, Duracao: &duracao, Ativo: &desativado,
	})
	if err != nil {
		t.Fatalf("Atualizar: %v", err)
	}
	if atualizado.Nome != "Corte Máquina" || atualizado.NomeNormalizado != "corte maquina" || atualizado.Ativo {
		t.Fatalf("item atualizado inesperado: %+v", atualizado)
	}
	if _, err := svc.Atualizar(ctx, "u2", criado.ID, Entrada{Nome: "X", Tipo: TipoServico, PrecoCentavos: 1, Duracao: &duracao}); erroApp(t, err).Codigo != "item_nao_encontrado" {
		t.Fatal("outro usuário não pode atualizar o item")
	}

	itens, err := svc.Listar(ctx, "u1", "a1")
	if err != nil || len(itens) != 1 || itens[0].ID != criado.ID {
		t.Fatalf("Listar = %+v, %v", itens, err)
	}

	if err := svc.Excluir(ctx, "u2", criado.ID); erroApp(t, err).Codigo != "item_nao_encontrado" {
		t.Fatal("outro usuário não pode excluir o item")
	}
	if err := svc.Excluir(ctx, "u1", criado.ID); err != nil {
		t.Fatalf("Excluir: %v", err)
	}
	if _, err := svc.Atualizar(ctx, "u1", criado.ID, Entrada{Nome: "Y", Tipo: TipoServico, PrecoCentavos: 1, Duracao: &duracao}); erroApp(t, err).Status != 404 {
		t.Fatal("item excluído deveria ser 404")
	}

	// Limite de 10 itens por agente.
	for i := 0; i < MaxItensPorAgente; i++ {
		d := 20
		if _, err := svc.Criar(ctx, "u1", "a1", Entrada{
			Nome: fmt.Sprintf("Serviço %d", i), Tipo: TipoServico, PrecoCentavos: int64(1000 + i), Duracao: &d,
		}); err != nil {
			t.Fatalf("Criar item %d: %v", i, err)
		}
	}
	_, err = svc.Criar(ctx, "u1", "a1", Entrada{Nome: "Serviço extra", Tipo: TipoServico, PrecoCentavos: 1000, Duracao: &duracao})
	if ae := erroApp(t, err); ae.Status != 409 || ae.Codigo != "limite_catalogo" {
		t.Fatalf("11º item deveria ser bloqueado: %+v", ae)
	}
}

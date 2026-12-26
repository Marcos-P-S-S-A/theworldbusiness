package empresa

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

type repoFake struct {
	porUsuario map[string]*Empresa
}

func novoRepoFake() *repoFake { return &repoFake{porUsuario: map[string]*Empresa{}} }

func (r *repoFake) BuscarPorUsuario(_ context.Context, usuarioID string) (*Empresa, error) {
	e, ok := r.porUsuario[usuarioID]
	if !ok {
		return nil, ErrNaoEncontrada
	}
	copia := *e
	copia.Municipios = append([]string{}, e.Municipios...)
	return &copia, nil
}

func (r *repoFake) Salvar(_ context.Context, e *Empresa) error {
	agora := time.Now()
	existente, ok := r.porUsuario[e.UsuarioID]
	if ok {
		e.CriadoEm = existente.CriadoEm
		e.ID = existente.ID
	} else {
		e.CriadoEm = agora
	}
	e.AtualizadoEm = agora
	copia := *e
	copia.Municipios = append([]string{}, e.Municipios...)
	r.porUsuario[e.UsuarioID] = &copia
	return nil
}

func erroApp(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var erro *apperr.Error
	if !errors.As(err, &erro) {
		t.Fatalf("esperava *apperr.Error, veio %T (%v)", err, err)
	}
	return erro
}

func TestEmpresaCriarAtualizarEObter(t *testing.T) {
	ctx := context.Background()
	svc := Novo(novoRepoFake())

	if _, err := svc.Obter(ctx, "u1"); erroApp(t, err).Codigo != "empresa_nao_encontrada" {
		t.Fatalf("Obter sem empresa deveria ser 404")
	}
	if _, err := svc.IDDoUsuario(ctx, "u1"); erroApp(t, err).Codigo != "empresa_nao_cadastrada" {
		t.Fatalf("IDDoUsuario sem empresa deveria ser conflito")
	}
	if nome, err := svc.NomeDoUsuario(ctx, "u1"); err != nil || nome != "" {
		t.Fatalf("NomeDoUsuario sem empresa = %q, %v", nome, err)
	}

	criada, err := svc.Atualizar(ctx, "u1", Entrada{
		Nome:         "  Barbearia do Zé ",
		SegmentoCNAE: " 9602-5/01 ",
		Estado:       "sp",
		Municipios:   []string{" São Paulo ", "São Paulo", "", "  "},
	})
	if err != nil {
		t.Fatalf("Atualizar: %v", err)
	}
	if criada.ID == "" || criada.UsuarioID != "u1" {
		t.Fatalf("empresa criada inesperada: %+v", criada)
	}
	if criada.Nome != "Barbearia do Zé" || criada.Estado != "SP" || criada.SegmentoCNAE != "9602-5/01" {
		t.Fatalf("campos normalizados inesperados: %+v", criada)
	}
	if len(criada.Municipios) != 1 || criada.Municipios[0] != "São Paulo" {
		t.Fatalf("municípios inesperados: %+v", criada.Municipios)
	}

	id, err := svc.IDDoUsuario(ctx, "u1")
	if err != nil || id != criada.ID {
		t.Fatalf("IDDoUsuario = %q, %v", id, err)
	}
	if nome, err := svc.NomeDoUsuario(ctx, "u1"); err != nil || nome != "Barbearia do Zé" {
		t.Fatalf("NomeDoUsuario = %q, %v", nome, err)
	}

	// Segunda gravação atualiza mantendo o mesmo ID.
	atualizada, err := svc.Atualizar(ctx, "u1", Entrada{
		Nome:         "Barbearia do Zé Ltda",
		SegmentoCNAE: "9602501",
		Estado:       "RJ",
	})
	if err != nil {
		t.Fatalf("Atualizar: %v", err)
	}
	if atualizada.ID != criada.ID {
		t.Fatalf("ID mudou: %q -> %q", criada.ID, atualizada.ID)
	}
	if len(atualizada.Municipios) != 0 || atualizada.Estado != "RJ" {
		t.Fatalf("atualização inesperada: %+v", atualizada)
	}

	// Limpar estado limpa municípios.
	limpa, err := svc.Atualizar(ctx, "u1", Entrada{Nome: "Barbearia", Estado: "", Municipios: []string{"Niterói"}})
	if ae := erroApp(t, err); ae.Status != 422 || ae.Campos["municipios"] == "" {
		t.Fatalf("municípios sem estado deveriam falhar: %+v", ae)
	}
	if limpa != nil {
		t.Fatal("não deveria retornar empresa com erro")
	}

	obtida, err := svc.Obter(ctx, "u1")
	if err != nil || obtida.Nome != "Barbearia do Zé Ltda" {
		t.Fatalf("Obter = %+v, %v", obtida, err)
	}
}

func TestEmpresaValidacoes(t *testing.T) {
	ctx := context.Background()
	svc := Novo(novoRepoFake())

	casos := []struct {
		nome    string
		entrada Entrada
		campo   string
	}{
		{"nome vazio", Entrada{Nome: "   "}, "nome"},
		{"nome longo", Entrada{Nome: string(make([]rune, 121))}, "nome"},
		{"cnae inválido", Entrada{Nome: "Loja", SegmentoCNAE: "abc"}, "segmento_cnae"},
		{"cnae curto", Entrada{Nome: "Loja", SegmentoCNAE: "123456"}, "segmento_cnae"},
		{"uf inválida", Entrada{Nome: "Loja", Estado: "XX"}, "estado"},
		{"municipio longo", Entrada{Nome: "Loja", Estado: "SP", Municipios: []string{string(make([]rune, 121))}}, "municipios"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			_, err := svc.Atualizar(ctx, "u1", caso.entrada)
			ae := erroApp(t, err)
			if ae.Status != 422 || ae.Campos[caso.campo] == "" {
				t.Fatalf("esperava erro no campo %s; veio %+v", caso.campo, ae)
			}
		})
	}

	// CNAE com 7 dígitos é aceito.
	if _, err := svc.Atualizar(ctx, "u1", Entrada{Nome: "Loja", SegmentoCNAE: "6201501"}); err != nil {
		t.Fatalf("CNAE de 7 dígitos deveria ser aceito: %v", err)
	}
}

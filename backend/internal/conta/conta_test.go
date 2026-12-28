package conta

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
)

type repoFake struct {
	usuarios    map[string]*auth.Usuario
	assinaturas []assinatura.Assinatura
	excluidos   []string
	errBuscar   error
	errListar   error
	errExcluir  error
	consultouID string
	consultouAs string
}

func (r *repoFake) BuscarUsuarioPorID(_ context.Context, id string) (*auth.Usuario, error) {
	r.consultouID = id
	if r.errBuscar != nil {
		return nil, r.errBuscar
	}
	u, ok := r.usuarios[id]
	if !ok {
		return nil, auth.ErrUsuarioNaoEncontrado
	}
	return u, nil
}

func (r *repoFake) ListarAssinaturasComGatewayDoUsuario(_ context.Context, usuarioID string) ([]assinatura.Assinatura, error) {
	r.consultouAs = usuarioID
	if r.errListar != nil {
		return nil, r.errListar
	}
	return append([]assinatura.Assinatura{}, r.assinaturas...), nil
}

func (r *repoFake) ExcluirUsuario(_ context.Context, id string) error {
	if r.errExcluir != nil {
		return r.errExcluir
	}
	if _, ok := r.usuarios[id]; !ok {
		return auth.ErrUsuarioNaoEncontrado
	}
	delete(r.usuarios, id)
	r.excluidos = append(r.excluidos, id)
	return nil
}

type gatewayFake struct {
	configurado bool
	canceladas  []string
	err         error
}

func (g *gatewayFake) Configurado() bool { return g.configurado }

func (g *gatewayFake) CancelarAssinaturaCartao(_ context.Context, assinaturaGatewayID string) error {
	g.canceladas = append(g.canceladas, assinaturaGatewayID)
	return g.err
}

func novoUsuario(t *testing.T, id, email, senha string) *auth.Usuario {
	t.Helper()
	hash, err := auth.HashSenha(senha)
	if err != nil {
		t.Fatalf("HashSenha: %v", err)
	}
	return &auth.Usuario{ID: id, Email: email, SenhaHash: hash, Nome: "Ana", Papel: "empresario"}
}

func novoRepositorio(t *testing.T) (*repoFake, *auth.Usuario) {
	t.Helper()
	u := novoUsuario(t, "u1", "ana@exemplo.com", "senha-forte-1")
	return &repoFake{usuarios: map[string]*auth.Usuario{"u1": u}}, u
}

func novoService(repo Repositorio, gw CanceladorGateway) *Service {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return Novo(Dependencias{Repo: repo, Gateway: gw, Logger: logger})
}

func exigirAppErr(t *testing.T, err error, status int, codigo, campo string) {
	t.Helper()
	if err == nil {
		t.Fatalf("esperava erro %d/%s; veio nil", status, codigo)
	}
	var erroApp *apperr.Error
	if !errors.As(err, &erroApp) {
		t.Fatalf("esperava *apperr.Error; veio %T (%v)", err, err)
	}
	if erroApp.Status != status || erroApp.Codigo != codigo {
		t.Fatalf("erro inesperado: status=%d codigo=%q (esperado %d/%q)", erroApp.Status, erroApp.Codigo, status, codigo)
	}
	if campo != "" {
		if _, ok := erroApp.Campos[campo]; !ok {
			t.Fatalf("esperava erro no campo %q; campos=%v", campo, erroApp.Campos)
		}
	}
}

func TestExcluirContaCancelaRecorrenciaNoGatewayEApagaUsuario(t *testing.T) {
	repo, _ := novoRepositorio(t)
	repo.assinaturas = []assinatura.Assinatura{
		{ID: "a1", AgenteID: "ag1", Status: assinatura.StatusAtiva, GatewayID: "sub-cartao-1"},
		{ID: "a2", AgenteID: "ag1", Status: assinatura.StatusPendente, GatewayID: "sub-cartao-2"},
		{ID: "a3", AgenteID: "ag1", Status: assinatura.StatusPendente, GatewayID: ""}, // PIX: não há recorrência no gateway
	}
	gw := &gatewayFake{configurado: true}
	svc := novoService(repo, gw)

	if err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1"); err != nil {
		t.Fatalf("ExcluirConta: %v", err)
	}
	if len(repo.excluidos) != 1 || repo.excluidos[0] != "u1" || len(repo.usuarios) != 0 {
		t.Fatalf("usuário deveria ter sido excluído uma vez; excluídos=%v restantes=%d", repo.excluidos, len(repo.usuarios))
	}
	if repo.consultouID != "u1" || repo.consultouAs != "u1" {
		t.Fatalf("repositório consultado com id inesperado: %q / %q", repo.consultouID, repo.consultouAs)
	}
	if len(gw.canceladas) != 2 || gw.canceladas[0] != "sub-cartao-1" || gw.canceladas[1] != "sub-cartao-2" {
		t.Fatalf("cancelamentos no gateway inesperados: %v", gw.canceladas)
	}
}

func TestExcluirContaSenhaVaziaOuIncorretaNaoApagaNada(t *testing.T) {
	repo, _ := novoRepositorio(t)
	gw := &gatewayFake{configurado: true}
	svc := novoService(repo, gw)

	for _, senha := range []string{"", "   "} {
		err := svc.ExcluirConta(context.Background(), "u1", senha)
		exigirAppErr(t, err, http.StatusUnprocessableEntity, "validacao", "senha")
	}
	// Senha vazia nem chega a consultar o repositório.
	if repo.consultouID != "" || len(repo.excluidos) != 0 || len(gw.canceladas) != 0 {
		t.Fatalf("senha vazia não deveria consultar o repositório nem o gateway")
	}

	err := svc.ExcluirConta(context.Background(), "u1", "senha-errada")
	exigirAppErr(t, err, http.StatusForbidden, "senha_invalida", "")
	if len(repo.usuarios) != 1 || len(repo.excluidos) != 0 || len(gw.canceladas) != 0 || repo.consultouAs != "" {
		t.Fatalf("senha incorreta não pode excluir usuário nem cancelar assinaturas")
	}
}

func TestExcluirContaGatewayDesligadoOuComFalhaAindaApagaConta(t *testing.T) {
	casos := []struct {
		nome        string
		configurado bool
		errGateway  error
		esperaCalls int
	}{
		{nome: "gateway desligado", configurado: false, esperaCalls: 0},
		{nome: "gateway com falha", configurado: true, errGateway: errors.New("efi fora do ar"), esperaCalls: 1},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			repo, _ := novoRepositorio(t)
			repo.assinaturas = []assinatura.Assinatura{{ID: "a1", Status: assinatura.StatusAtiva, GatewayID: "sub-1"}}
			gw := &gatewayFake{configurado: caso.configurado, err: caso.errGateway}
			svc := novoService(repo, gw)
			if err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1"); err != nil {
				t.Fatalf("ExcluirConta: %v", err)
			}
			if len(repo.excluidos) != 1 {
				t.Fatalf("a conta deveria ser apagada mesmo assim; excluídos=%v", repo.excluidos)
			}
			if len(gw.canceladas) != caso.esperaCalls {
				t.Fatalf("chamadas ao gateway: %v (esperado %d)", gw.canceladas, caso.esperaCalls)
			}
		})
	}
}

func TestExcluirContaSemGatewayConfiguradoNoServico(t *testing.T) {
	repo, _ := novoRepositorio(t)
	svc := novoService(repo, nil)
	if err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1"); err != nil {
		t.Fatalf("ExcluirConta sem gateway: %v", err)
	}
	if len(repo.excluidos) != 1 {
		t.Fatalf("usuário deveria ter sido excluído")
	}
}

func TestExcluirContaUsuarioInexistente(t *testing.T) {
	repo, _ := novoRepositorio(t)
	svc := novoService(repo, &gatewayFake{configurado: true})
	err := svc.ExcluirConta(context.Background(), "nao-existe", "senha-forte-1")
	exigirAppErr(t, err, http.StatusNotFound, "usuario_nao_encontrado", "")
}

func TestExcluirContaErrosDeRepositorio(t *testing.T) {
	t.Run("buscar", func(t *testing.T) {
		repo, _ := novoRepositorio(t)
		repo.errBuscar = errors.New("banco fora")
		svc := novoService(repo, nil)
		if err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1"); err == nil || err.Error() != "banco fora" {
			t.Fatalf("erro inesperado: %v", err)
		}
	})
	t.Run("listar assinaturas", func(t *testing.T) {
		repo, _ := novoRepositorio(t)
		repo.errListar = errors.New("falha ao listar")
		gw := &gatewayFake{configurado: true}
		svc := novoService(repo, gw)
		if err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1"); err == nil || err.Error() != "falha ao listar" {
			t.Fatalf("erro inesperado: %v", err)
		}
		if len(repo.excluidos) != 0 || len(gw.canceladas) != 0 {
			t.Fatalf("não deveria excluir nem cancelar quando a listagem falha")
		}
	})
	t.Run("excluir", func(t *testing.T) {
		repo, _ := novoRepositorio(t)
		repo.errExcluir = errors.New("falha ao excluir")
		svc := novoService(repo, nil)
		if err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1"); err == nil || err.Error() != "falha ao excluir" {
			t.Fatalf("erro inesperado: %v", err)
		}
	})
	t.Run("excluir some com o usuário no meio do caminho", func(t *testing.T) {
		repo, _ := novoRepositorio(t)
		repo.errExcluir = auth.ErrUsuarioNaoEncontrado
		svc := novoService(repo, nil)
		err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1")
		exigirAppErr(t, err, http.StatusNotFound, "usuario_nao_encontrado", "")
	})
}

func TestExcluirContaServicoIndisponivel(t *testing.T) {
	var svc *Service
	err := svc.ExcluirConta(context.Background(), "u1", "senha-forte-1")
	exigirAppErr(t, err, http.StatusServiceUnavailable, "servico_indisponivel", "")

	vazio := Novo(Dependencias{})
	err = vazio.ExcluirConta(context.Background(), "u1", "senha-forte-1")
	exigirAppErr(t, err, http.StatusServiceUnavailable, "servico_indisponivel", "")
}

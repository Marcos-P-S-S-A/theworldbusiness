package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conta"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/database"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/httpapi"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/push"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// gatewayContaFake registra os cancelamentos de assinatura recorrente pedidos na exclusão da conta.
type gatewayContaFake struct {
	mu          sync.Mutex
	configurado bool
	canceladas  []string
}

func (g *gatewayContaFake) Configurado() bool { return g.configurado }

func (g *gatewayContaFake) CancelarAssinaturaCartao(_ context.Context, assinaturaGatewayID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.canceladas = append(g.canceladas, assinaturaGatewayID)
	return nil
}

func (g *gatewayContaFake) copiaCanceladas() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string{}, g.canceladas...)
}

func TestExclusaoDeContaComPostgres(t *testing.T) {
	urlBanco := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if urlBanco == "" {
		t.Skip("TEST_DATABASE_URL não definida; teste de integração com PostgreSQL ignorado")
	}
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, urlBanco)
	if err != nil {
		t.Fatalf("abrir pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("postgres de teste indisponível: %v", err)
	}
	if err := database.Migrar(ctx, pool); err != nil {
		t.Fatalf("migrar banco de teste: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		TRUNCATE usuarios, empresas, agentes, agente_regras, catalogo_itens, canais,
		         conversas, mensagens, assinaturas, pagamentos, webhook_eventos,
		         auth_refresh_tokens, agendamentos, dispositivos_push CASCADE`); err != nil {
		t.Fatalf("limpar banco de teste: %v", err)
	}

	st := store.Novo(pool)
	authSvc, err := auth.Novo(st.Auth(), auth.Opcoes{Secret: "segredo-de-integracao"})
	if err != nil {
		t.Fatalf("auth.Novo: %v", err)
	}
	empresaSvc := empresa.Novo(st.Empresas())
	assinaturaSvc := assinatura.Novo(assinatura.Dependencias{Repo: st.Assinaturas()})
	agenteSvc := agente.Novo(st.Agentes(), empresaSvc, assinaturaSvc)
	gateway := &gatewayContaFake{configurado: true}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	contaSvc := conta.Novo(conta.Dependencias{Repo: st.Contas(), Gateway: gateway, Logger: logger})
	pushSvc := push.Novo(push.Dependencias{Dispositivos: st.Dispositivos(), Logger: logger})

	handler := httpapi.NewRouter(httpapi.Deps{
		Logger:     logger,
		Ready:      st.Ping,
		Auth:       authSvc,
		Empresa:    empresaSvc,
		Agente:     agenteSvc,
		Assinatura: assinaturaSvc,
		Push:       pushSvc,
		Conta:      contaSvc,
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	c := &cliente{t: t, srv: srv}

	registrar := func(nome, email string) (string, string) {
		t.Helper()
		sessao := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
			"nome": nome, "email": email, "senha": "senha-forte-1",
		}, "", http.StatusCreated))
		return sessao.AccessToken, sessao.Usuario.ID
	}
	contar := func(consulta string, args ...any) int {
		t.Helper()
		var total int
		if err := pool.QueryRow(ctx, consulta, args...).Scan(&total); err != nil {
			t.Fatalf("contar (%s): %v", consulta, err)
		}
		return total
	}

	tokenAna, idAna := registrar("Ana Souza", "ana@exemplo.com")
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome: "Barbearia da Ana", SegmentoCNAE: "9602-5/01", Estado: "SP", Municipios: []string{"São Paulo"},
	}, tokenAna, http.StatusOK)
	agenteID := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), tokenAna, http.StatusCreated)).ID
	// Assinatura recorrente no cartão (gateway_id) + assinatura PIX pendente (sem gateway_id).
	assinaturaCartao := uid.Novo()
	if _, err := pool.Exec(ctx, `
		INSERT INTO assinaturas (id, agente_id, plano, status, inicio_em, fim_em, gateway_id)
		VALUES ($1, $2, 'anual', 'ativa', now(), now() + interval '365 days', 'sub-cartao-ana')`, assinaturaCartao, agenteID); err != nil {
		t.Fatalf("inserir assinatura de cartão: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO assinaturas (id, agente_id, plano, status, gateway_id)
		VALUES ($1, $2, 'mensal', 'pendente', '')`, uid.Novo(), agenteID); err != nil {
		t.Fatalf("inserir assinatura PIX pendente: %v", err)
	}
	c.exigir(http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-ana-1", "plataforma": "android"}, tokenAna, http.StatusNoContent)

	tokenBruno, idBruno := registrar("Bruno", "bruno@exemplo.com")
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{Nome: "Oficina do Bruno", SegmentoCNAE: "9602-5/01", Estado: "RJ"}, tokenBruno, http.StatusOK)
	c.exigir(http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-bruno-1", "plataforma": "ios"}, tokenBruno, http.StatusNoContent)

	// ---------------------------------------------------------------------
	// Validações: sem token, sem senha e senha incorreta não apagam nada.
	// ---------------------------------------------------------------------
	exigirErroEm(t, http.MethodDelete, "/v1/me", map[string]string{"senha": "senha-forte-1"}, "", c, http.StatusUnauthorized, "token_ausente")
	exigirErroEm(t, http.MethodDelete, "/v1/me", map[string]string{}, tokenAna, c, http.StatusUnprocessableEntity, "validacao", "senha")
	exigirErroEm(t, http.MethodDelete, "/v1/me", map[string]string{"senha": "senha-errada"}, tokenAna, c, http.StatusForbidden, "senha_invalida")

	if total := contar(`SELECT count(*) FROM usuarios WHERE id = $1`, idAna); total != 1 {
		t.Fatalf("conta da Ana não deveria ter sido excluída com senha incorreta; usuários=%d", total)
	}
	if total := contar(`SELECT count(*) FROM assinaturas WHERE agente_id = $1`, agenteID); total != 2 {
		t.Fatalf("assinaturas da Ana deveriam continuar após senha incorreta; total=%d", total)
	}
	if total := contar(`SELECT count(*) FROM dispositivos_push WHERE usuario_id = $1`, idAna); total != 1 {
		t.Fatalf("dispositivo da Ana deveria continuar após senha incorreta; total=%d", total)
	}
	if canceladas := gateway.copiaCanceladas(); len(canceladas) != 0 {
		t.Fatalf("gateway não deveria ser chamado com senha incorreta: %v", canceladas)
	}

	// ---------------------------------------------------------------------
	// Exclusão com a senha correta: cancela a recorrência no gateway e apaga
	// usuário, empresa, agentes, assinaturas, dispositivos e refresh tokens.
	// ---------------------------------------------------------------------
	c.exigir(http.MethodDelete, "/v1/me", map[string]string{"senha": "senha-forte-1"}, tokenAna, http.StatusNoContent)

	canceladas := gateway.copiaCanceladas()
	if len(canceladas) != 1 || canceladas[0] != "sub-cartao-ana" {
		t.Fatalf("cancelamento no gateway inesperado: %v", canceladas)
	}
	verificacoes := []struct {
		nome     string
		consulta string
		arg      any
	}{
		{"usuários", `SELECT count(*) FROM usuarios WHERE id = $1`, idAna},
		{"empresas", `SELECT count(*) FROM empresas WHERE usuario_id = $1`, idAna},
		{"agentes", `SELECT count(*) FROM agentes WHERE id = $1`, agenteID},
		{"assinaturas", `SELECT count(*) FROM assinaturas WHERE agente_id = $1`, agenteID},
		{"dispositivos de push", `SELECT count(*) FROM dispositivos_push WHERE usuario_id = $1`, idAna},
		{"refresh tokens", `SELECT count(*) FROM auth_refresh_tokens WHERE usuario_id = $1`, idAna},
	}
	for _, v := range verificacoes {
		if total := contar(v.consulta, v.arg); total != 0 {
			t.Errorf("%s da Ana deveriam ter sido apagados; restam %d", v.nome, total)
		}
	}

	// Conta do Bruno e dispositivo dele continuam intactos.
	if total := contar(`SELECT count(*) FROM usuarios WHERE id = $1`, idBruno); total != 1 {
		t.Errorf("conta do Bruno não deveria ser afetada; usuários=%d", total)
	}
	if total := contar(`SELECT count(*) FROM dispositivos_push WHERE token = 'token-bruno-1'`); total != 1 {
		t.Errorf("dispositivo do Bruno não deveria ser afetado; total=%d", total)
	}

	// Token antigo, login e nova exclusão: a conta não existe mais (o access token
	// continua assinado até expirar, mas o perfil e a exclusão respondem que ela sumiu).
	exigirErroEm(t, http.MethodGet, "/v1/me", nil, tokenAna, c, http.StatusUnauthorized, "token_invalido")
	exigirErroEm(t, http.MethodPost, "/v1/auth/login", map[string]string{"email": "ana@exemplo.com", "senha": "senha-forte-1"}, "", c, http.StatusUnauthorized, "credenciais_invalidas")
	exigirErroEm(t, http.MethodDelete, "/v1/me", map[string]string{"senha": "senha-forte-1"}, tokenAna, c, http.StatusNotFound, "usuario_nao_encontrado")

	// O e-mail fica livre para um novo cadastro.
	novo := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
		"nome": "Ana de Novo", "email": "ana@exemplo.com", "senha": "outra-senha-forte-2",
	}, "", http.StatusCreated))
	if novo.Usuario.ID == idAna {
		t.Fatalf("novo cadastro deveria gerar outro id de usuário")
	}

	// O Bruno continua fazendo login normalmente.
	c.exigir(http.MethodPost, "/v1/auth/login", map[string]string{"email": "bruno@exemplo.com", "senha": "senha-forte-1"}, "", http.StatusOK)
}

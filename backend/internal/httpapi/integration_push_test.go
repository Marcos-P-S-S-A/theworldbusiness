package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agendamento"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/canais"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/database"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/httpapi"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/meta"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/motor"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/push"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

type envioPushIntegracao struct {
	Token  string
	Titulo string
	Corpo  string
	Dados  map[string]string
}

type enviadorPushIntegracao struct {
	mu        sync.Mutex
	envios    []envioPushIntegracao
	invalidos map[string]bool
}

func (e *enviadorPushIntegracao) Configurado() bool { return true }

func (e *enviadorPushIntegracao) Enviar(_ context.Context, token, titulo, corpo string, dados map[string]string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	copia := make(map[string]string, len(dados))
	for k, v := range dados {
		copia[k] = v
	}
	e.envios = append(e.envios, envioPushIntegracao{Token: token, Titulo: titulo, Corpo: corpo, Dados: copia})
	if e.invalidos[token] {
		return push.ErrTokenInvalido
	}
	return nil
}

func (e *enviadorPushIntegracao) copiaEnvios() []envioPushIntegracao {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]envioPushIntegracao{}, e.envios...)
}

func TestNotificacoesPushComPostgres(t *testing.T) {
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
	catalogoSvc := catalogo.Novo(st.Catalogo(), agenteSvc)
	motorSvc := motor.Novo(agenteSvc, catalogoSvc, nil)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	canaisSvc, err := canais.Novo(canais.Dependencias{
		Repo:               st.Canais(),
		Eventos:            st.Webhooks(),
		Agentes:            agenteSvc,
		Assinaturas:        assinaturaSvc,
		Conversas:          conversa.Novo(st.Conversas()),
		Motor:              motorSvc,
		Meta:               meta.Novo(meta.Opcoes{}),
		ChaveCifra:         efiChaveCifraTeste,
		RedirectURI:        "https://api.exemplo.com.br/v1/canais/meta/callback",
		WebhookVerifyToken: "token-verificacao",
		Logger:             logger,
	})
	if err != nil {
		t.Fatalf("canais.Novo: %v", err)
	}
	enviador := &enviadorPushIntegracao{invalidos: map[string]bool{}}
	pushSvc := push.Novo(push.Dependencias{Dispositivos: st.Dispositivos(), Enviador: enviador, Logger: logger})
	agendamentoSvc := agendamento.Novo(agendamento.Dependencias{
		Widgets:  canaisSvc,
		Empresas: empresaSvc,
		Catalogo: catalogoSvc,
		Repo:     st.Agendamentos(),
		Logger:   logger,
		AvisarAgendamento: func(ctx context.Context, agenteID string, a *agendamento.Agendamento) error {
			dono, err := st.Agentes().UsuarioDoAgente(ctx, agenteID)
			if err != nil {
				return err
			}
			data, err := time.Parse("2006-01-02", a.Data)
			dataTexto := a.Data
			if err == nil {
				dataTexto = data.Format("02/01/2006")
			}
			return pushSvc.NotificarUsuario(ctx, dono, "Novo agendamento", fmt.Sprintf("%s — %s às %s (%s)", a.ItemNome, dataTexto, a.HoraInicio, a.ClienteNome), map[string]string{"rota": "/painel"})
		},
	})

	handler := httpapi.NewRouter(httpapi.Deps{
		Logger:      logger,
		Ready:       st.Ping,
		Auth:        authSvc,
		Empresa:     empresaSvc,
		Agente:      agenteSvc,
		Catalogo:    catalogoSvc,
		Assinatura:  assinaturaSvc,
		Motor:       motorSvc,
		Canais:      canaisSvc,
		Agendamento: agendamentoSvc,
		Push:        pushSvc,
		FrontendURL: "https://app.theworldbusiness.com.br",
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
	token1, usuario1 := registrar("Ana Souza", "ana@exemplo.com")
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome: "Barbearia da Ana", SegmentoCNAE: "9602-5/01", Estado: "SP", Municipios: []string{"São Paulo"},
	}, token1, http.StatusOK)
	agenteID := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), token1, http.StatusCreated)).ID
	assinaturaID := uid.Novo()
	if _, err := pool.Exec(ctx, `
		INSERT INTO assinaturas (id, agente_id, plano, status, inicio_em, fim_em)
		VALUES ($1, $2, 'mensal', 'ativa', now(), now() + interval '30 days')`, assinaturaID, agenteID); err != nil {
		t.Fatalf("inserir assinatura ativa: %v", err)
	}
	c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/publicar", nil, token1, http.StatusOK)

	token2, _ := registrar("Bruno", "bruno@exemplo.com")
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{Nome: "Oficina do Bruno", SegmentoCNAE: "9602-5/01", Estado: "RJ"}, token2, http.StatusOK)

	contarDispositivos := func(usuarioID string) int {
		t.Helper()
		var total int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM dispositivos_push WHERE usuario_id = $1`, usuarioID).Scan(&total); err != nil {
			t.Fatalf("contar dispositivos: %v", err)
		}
		return total
	}

	// ---------------------------------------------------------------------
	// Registro/atualização/remoção de dispositivos e validações.
	// ---------------------------------------------------------------------
	exigirErroEm(t, http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-aparelho-1", "plataforma": "android"}, "", c, http.StatusUnauthorized, "token_ausente")
	exigirErroEm(t, http.MethodPost, "/v1/dispositivos", map[string]string{"plataforma": "android"}, token1, c, http.StatusUnprocessableEntity, "validacao", "token")
	exigirErroEm(t, http.MethodPost, "/v1/dispositivos", map[string]string{"token": "curto", "plataforma": "android"}, token1, c, http.StatusUnprocessableEntity, "validacao", "token")
	exigirErroEm(t, http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-aparelho-1", "plataforma": "windows"}, token1, c, http.StatusUnprocessableEntity, "validacao", "plataforma")

	c.exigir(http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-aparelho-1", "plataforma": "android"}, token1, http.StatusNoContent)
	var plataformaBanco, donoBanco string
	if err := pool.QueryRow(ctx, `SELECT plataforma, usuario_id FROM dispositivos_push WHERE token = 'token-aparelho-1'`).Scan(&plataformaBanco, &donoBanco); err != nil {
		t.Fatalf("dispositivo não persistido: %v", err)
	}
	if plataformaBanco != "android" || donoBanco != usuario1 {
		t.Fatalf("dispositivo no banco inesperado: %s / %s", plataformaBanco, donoBanco)
	}
	// Re-registrar o mesmo token atualiza a plataforma sem duplicar.
	c.exigir(http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-aparelho-1", "plataforma": "web"}, token1, http.StatusNoContent)
	if err := pool.QueryRow(ctx, `SELECT plataforma FROM dispositivos_push WHERE token = 'token-aparelho-1'`).Scan(&plataformaBanco); err != nil || plataformaBanco != "web" || contarDispositivos(usuario1) != 1 {
		t.Fatalf("upsert do dispositivo inesperado: %q / total=%d (err=%v)", plataformaBanco, contarDispositivos(usuario1), err)
	}
	c.exigir(http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-aparelho-2", "plataforma": "ios"}, token1, http.StatusNoContent)
	c.exigir(http.MethodPost, "/v1/dispositivos", map[string]string{"token": "token-bruno-1", "plataforma": "android"}, token2, http.StatusNoContent)
	if contarDispositivos(usuario1) != 2 {
		t.Fatalf("Ana deveria ter 2 dispositivos; veio %d", contarDispositivos(usuario1))
	}

	// Remoção isolada por usuário: Bruno não remove o aparelho da Ana.
	c.exigir(http.MethodDelete, "/v1/dispositivos", map[string]string{"token": "token-aparelho-2"}, token2, http.StatusNoContent)
	if contarDispositivos(usuario1) != 2 {
		t.Fatalf("token de outro usuário não pode ser removido; Ana tem %d", contarDispositivos(usuario1))
	}
	exigirErroEm(t, http.MethodDelete, "/v1/dispositivos", map[string]string{}, token1, c, http.StatusUnprocessableEntity, "validacao", "token")

	// ---------------------------------------------------------------------
	// Novo agendamento dispara push (best-effort) para os dispositivos do dono do agente.
	// ---------------------------------------------------------------------
	canaisDoAgente := decodificar[struct {
		Canais []canais.Canal `json:"canais"`
	}](t, c.exigir(http.MethodGet, "/v1/agentes/"+agenteID+"/canais", nil, token1, http.StatusOK)).Canais
	chave := ""
	for _, canal := range canaisDoAgente {
		if canal.Tipo == canais.TipoWidget {
			chave = canal.IdentificadorExterno
		}
	}
	dur := 40
	itemCorte := decodificar[catalogo.Item](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Corte masculino", Tipo: catalogo.TipoServico, PrecoCentavos: 4500, Duracao: &dur, DuracaoUnidade: catalogo.UnidadeMinuto,
	}, token1, http.StatusCreated))
	proximaSegunda := time.Now().AddDate(0, 0, 7)
	for proximaSegunda.Weekday() != time.Monday {
		proximaSegunda = proximaSegunda.AddDate(0, 0, 1)
	}
	data := proximaSegunda.Format("2006-01-02")

	agendar := func(hora, nome string) {
		t.Helper()
		status, corpo := c.json(http.MethodPost, "/v1/widget/"+chave+"/agendamentos", map[string]any{
			"item_id": itemCorte.ID, "data": data, "hora_inicio": hora,
			"cliente_nome": nome, "cliente_contato": "11988887777",
		}, "")
		if status != http.StatusCreated {
			t.Fatalf("agendar %s: status %d; corpo: %s", hora, status, corpo)
		}
	}
	agendar("09:00", "Carlos Silva")
	envios := enviador.copiaEnvios()
	if len(envios) != 2 {
		t.Fatalf("novo agendamento deveria gerar 2 pushes (dispositivos da Ana); veio %+v", envios)
	}
	destinos := map[string]bool{}
	for _, envio := range envios {
		destinos[envio.Token] = true
		if envio.Titulo != "Novo agendamento" {
			t.Errorf("título inesperado: %q", envio.Titulo)
		}
		if !strings.Contains(envio.Corpo, "Corte masculino") || !strings.Contains(envio.Corpo, "09:00") || !strings.Contains(envio.Corpo, "Carlos Silva") {
			t.Errorf("corpo do push inesperado: %q", envio.Corpo)
		}
		if envio.Dados["rota"] != "/painel" {
			t.Errorf("rota do push inesperada: %+v", envio.Dados)
		}
	}
	if !destinos["token-aparelho-1"] || !destinos["token-aparelho-2"] || len(destinos) != 2 {
		t.Fatalf("destinos do push inesperados: %v", destinos)
	}

	// Remover o aparelho 2: o próximo agendamento só notifica o aparelho 1.
	c.exigir(http.MethodDelete, "/v1/dispositivos", map[string]string{"token": "token-aparelho-2"}, token1, http.StatusNoContent)
	if contarDispositivos(usuario1) != 1 {
		t.Fatalf("aparelho 2 deveria ter sido removido; Ana tem %d", contarDispositivos(usuario1))
	}
	c.exigir(http.MethodDelete, "/v1/dispositivos", map[string]string{"token": "token-aparelho-2"}, token1, http.StatusNoContent) // idempotente
	agendar("09:40", "Dora")
	envios = enviador.copiaEnvios()
	if len(envios) != 3 || envios[2].Token != "token-aparelho-1" || !strings.Contains(envios[2].Corpo, "09:40") {
		t.Fatalf("segundo agendamento deveria notificar só o aparelho 1: %+v", envios)
	}

	// Token recusado pelo FCM (UNREGISTERED) é removido automaticamente; o agendamento continua valendo.
	enviador.mu.Lock()
	enviador.invalidos["token-aparelho-1"] = true
	enviador.mu.Unlock()
	agendar("10:20", "Eva")
	if contarDispositivos(usuario1) != 0 {
		t.Fatalf("token inválido deveria ter sido removido; Ana tem %d", contarDispositivos(usuario1))
	}
	if len(enviador.copiaEnvios()) != 4 {
		t.Fatalf("deveria haver 4 tentativas de envio no total; veio %d", len(enviador.copiaEnvios()))
	}
	// Sem dispositivos, novo agendamento não gera envio.
	agendar("11:00", "Fábio")
	if len(enviador.copiaEnvios()) != 4 {
		t.Fatalf("sem dispositivos não deveria haver envio; total %d", len(enviador.copiaEnvios()))
	}
	if _, err := st.Agendamentos().ListarConfirmadosNoDia(ctx, agenteID, data); err != nil {
		t.Fatalf("agendamentos deveriam continuar persistidos: %v", err)
	}
}

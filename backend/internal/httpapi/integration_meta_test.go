package httpapi_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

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
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

const (
	metaAppIDTeste      = "app-1"
	metaAppSecretTeste  = "segredo-app"
	metaSegredoWebhook  = "segredo-app"
	metaChaveCifraTeste = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	metaVerifyToken     = "token-verificacao"
	metaRedirectURITest = "http://api.exemplo.com.br/v1/canais/meta/callback"
)

type envioMeta struct {
	Caminho string
	Token   string
	Corpo   map[string]any
}

// graphMetaFake simula OAuth e Graph API da Meta, registrando inscrições e envios.
type graphMetaFake struct {
	mu         sync.Mutex
	envios     []envioMeta
	inscricoes []string
	falhar     bool
}

func (g *graphMetaFake) definirFalhar(v bool) {
	g.mu.Lock()
	g.falhar = v
	g.mu.Unlock()
}

func (g *graphMetaFake) totalEnvios() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.envios)
}

func (g *graphMetaFake) ultimoEnvio(t *testing.T) envioMeta {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.envios) == 0 {
		t.Fatal("nenhum envio registrado na Graph API falsa")
	}
	return g.envios[len(g.envios)-1]
}

func (g *graphMetaFake) inscricoesCopia() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string{}, g.inscricoes...)
}

func (g *graphMetaFake) handler() http.HandlerFunc {
	responder := func(w http.ResponseWriter, status int, corpo any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(corpo)
	}
	erro := func(w http.ResponseWriter, status int, msg string) {
		responder(w, status, map[string]any{"error": map[string]any{"message": msg, "code": status}})
	}
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v21.0/oauth/access_token":
			q := r.URL.Query()
			if q.Get("client_id") != metaAppIDTeste || q.Get("client_secret") != metaAppSecretTeste {
				erro(w, 400, "credenciais invalidas")
				return
			}
			if q.Get("grant_type") == "fb_exchange_token" {
				if q.Get("fb_exchange_token") != "token-curto" {
					erro(w, 400, "token curto invalido")
					return
				}
				responder(w, 200, map[string]any{"access_token": "token-longo"})
				return
			}
			if q.Get("code") != "codigo-ok" || q.Get("redirect_uri") != metaRedirectURITest {
				erro(w, 400, "codigo invalido")
				return
			}
			responder(w, 200, map[string]any{"access_token": "token-curto"})
		case r.Method == http.MethodGet && r.URL.Path == "/v21.0/me/accounts":
			if r.URL.Query().Get("access_token") != "token-longo" {
				erro(w, 400, "token invalido")
				return
			}
			responder(w, 200, map[string]any{"data": []map[string]any{{
				"id": "pagina-1", "name": "Barbearia da Ana", "access_token": "token-pagina",
				"instagram_business_account": map[string]any{"id": "ig-1", "username": "barbearia"},
			}}})
		case r.Method == http.MethodPost && (r.URL.Path == "/v21.0/pagina-1/subscribed_apps" || r.URL.Path == "/v21.0/waba-1/subscribed_apps"):
			if err := r.ParseForm(); err != nil {
				erro(w, 400, "form invalido")
				return
			}
			alvo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v21.0/"), "/subscribed_apps")
			g.mu.Lock()
			g.inscricoes = append(g.inscricoes, alvo)
			g.mu.Unlock()
			responder(w, 200, map[string]any{"success": true})
		case r.Method == http.MethodGet && r.URL.Path == "/v21.0/me/whatsapp_business_accounts":
			if r.URL.Query().Get("access_token") != "token-longo" {
				erro(w, 400, "token invalido")
				return
			}
			responder(w, 200, map[string]any{"data": []map[string]any{{
				"id": "waba-1", "name": "WABA",
				"phone_numbers": map[string]any{"data": []map[string]any{{
					"id": "phone-1", "display_phone_number": "5511999990000", "verified_name": "Barbearia da Ana",
				}}},
			}}})
		case r.Method == http.MethodPost && (r.URL.Path == "/v21.0/pagina-1/messages" || r.URL.Path == "/v21.0/ig-1/messages" || r.URL.Path == "/v21.0/phone-1/messages"):
			dados, _ := io.ReadAll(r.Body)
			var corpo map[string]any
			_ = json.Unmarshal(dados, &corpo)
			g.mu.Lock()
			g.envios = append(g.envios, envioMeta{Caminho: r.URL.Path, Token: r.Header.Get("Authorization"), Corpo: corpo})
			falhar := g.falhar
			g.mu.Unlock()
			if falhar {
				erro(w, 500, "falha simulada na graph api")
				return
			}
			if r.URL.Path == "/v21.0/phone-1/messages" {
				responder(w, 200, map[string]any{"messages": []map[string]any{{"id": "wamid.resposta"}}})
				return
			}
			responder(w, 200, map[string]any{"recipient_id": "contato", "message_id": "m-resposta"})
		default:
			erro(w, 404, "rota desconhecida")
		}
	}
}

func assinaturaMetaTeste(segredo string, corpo []byte) string {
	mac := hmac.New(sha256.New, []byte(segredo))
	mac.Write(corpo)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func postarWebhookMeta(t *testing.T, srv *httptest.Server, corpo []byte, assinatura string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/webhooks/meta", bytes.NewReader(corpo))
	if err != nil {
		t.Fatalf("montar webhook: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if assinatura != "" {
		req.Header.Set("X-Hub-Signature-256", assinatura)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("executar webhook: %v", err)
	}
	defer resp.Body.Close()
	dados, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ler resposta do webhook: %v", err)
	}
	return resp.StatusCode, dados
}

func payloadMessengerMeta(pagina, remetente, mid, texto string) []byte {
	return []byte(fmt.Sprintf(`{"object":"page","entry":[{"id":%q,"messaging":[{"sender":{"id":%q},"recipient":{"id":%q},"timestamp":1000,"message":{"mid":%q,"text":%q}}]}]}`,
		pagina, remetente, pagina, mid, texto))
}

func TestIntegracoesMetaComPostgres(t *testing.T) {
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
		         auth_refresh_tokens CASCADE`); err != nil {
		t.Fatalf("limpar banco de teste: %v", err)
	}

	grafo := &graphMetaFake{}
	srvGrafo := httptest.NewServer(grafo.handler())
	defer srvGrafo.Close()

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
	metaCliente := meta.Novo(meta.Opcoes{
		AppID:     metaAppIDTeste,
		AppSecret: metaAppSecretTeste,
		Versao:    "v21.0",
		GraphURL:  srvGrafo.URL,
		OAuthURL:  srvGrafo.URL,
	})
	canaisSvc, err := canais.Novo(canais.Dependencias{
		Repo:               st.Canais(),
		Eventos:            st.Webhooks(),
		Agentes:            agenteSvc,
		Assinaturas:        assinaturaSvc,
		Conversas:          conversa.Novo(st.Conversas()),
		Motor:              motorSvc,
		Meta:               metaCliente,
		ChaveCifra:         metaChaveCifraTeste,
		RedirectURI:        metaRedirectURITest,
		WebhookVerifyToken: metaVerifyToken,
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("canais.Novo: %v", err)
	}

	handler := httpapi.NewRouter(httpapi.Deps{
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Ready:       st.Ping,
		Auth:        authSvc,
		Empresa:     empresaSvc,
		Agente:      agenteSvc,
		Catalogo:    catalogoSvc,
		Assinatura:  assinaturaSvc,
		Motor:       motorSvc,
		Canais:      canaisSvc,
		FrontendURL: "https://app.theworldbusiness.com.br",
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	c := &cliente{t: t, srv: srv}

	// ---------------------------------------------------------------------
	// Contas: duas empresárias, cada uma com empresa e agente próprios.
	// ---------------------------------------------------------------------
	var listarCanais func(token, agenteID string) []canais.Canal
	listarCanais = func(token, agenteID string) []canais.Canal {
		t.Helper()
		corpo := c.exigir(http.MethodGet, "/v1/agentes/"+agenteID+"/canais", nil, token, http.StatusOK)
		if bytes.Contains(corpo, []byte("credenciais")) || bytes.Contains(corpo, []byte("token")) {
			t.Fatalf("listagem de canais não pode expor credenciais: %s", corpo)
		}
		envelope := decodificar[struct {
			Canais []canais.Canal `json:"canais"`
		}](t, corpo)
		return envelope.Canais
	}
	prepararConta := func(nome, email string) (token, agenteID string, canaisDoAgente []canais.Canal) {
		t.Helper()
		sessao := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
			"nome": nome, "email": email, "senha": "senha-forte-1",
		}, "", http.StatusCreated))
		token = sessao.AccessToken
		c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
			Nome: "Barbearia " + nome, SegmentoCNAE: "9602-5/01", Estado: "SP", Municipios: []string{"São Paulo"},
		}, token, http.StatusOK)
		criado := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), token, http.StatusCreated))
		agenteID = criado.ID
		canaisDoAgente = listarCanais(token, agenteID)
		return token, agenteID, canaisDoAgente
	}
	postarWidget := func(chave string, corpo map[string]string) (int, []byte) {
		t.Helper()
		return c.json(http.MethodPost, "/v1/widget/"+chave+"/mensagens", corpo, "")
	}
	ativarAssinatura := func(agenteID string) string {
		t.Helper()
		id := uid.Novo()
		if _, err := pool.Exec(ctx, `
			INSERT INTO assinaturas (id, agente_id, plano, status, inicio_em, fim_em)
			VALUES ($1, $2, 'mensal', 'ativa', now(), now() + interval '30 days')`, id, agenteID); err != nil {
			t.Fatalf("inserir assinatura ativa: %v", err)
		}
		return id
	}
	iniciarMeta := func(token, agenteID string) string {
		t.Helper()
		corpo := c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/canais/meta", nil, token, http.StatusOK)
		resp := decodificar[struct {
			URL string `json:"url"`
		}](t, corpo)
		u, err := url.Parse(resp.URL)
		if err != nil {
			t.Fatalf("url de autorização inválida: %q (%v)", resp.URL, err)
		}
		if u.Path != "/v21.0/dialog/oauth" {
			t.Fatalf("caminho do OAuth inesperado: %s", resp.URL)
		}
		q := u.Query()
		if q.Get("client_id") != metaAppIDTeste || q.Get("redirect_uri") != metaRedirectURITest || q.Get("response_type") != "code" {
			t.Fatalf("parâmetros do OAuth inesperados: %v", q)
		}
		for _, escopo := range []string{"pages_messaging", "instagram_manage_messages", "whatsapp_business_messaging"} {
			if !strings.Contains(q.Get("scope"), escopo) {
				t.Errorf("scope do OAuth deveria conter %q: %q", escopo, q.Get("scope"))
			}
		}
		if q.Get("state") == "" {
			t.Fatal("URL do OAuth sem state")
		}
		return q.Get("state")
	}
	callback := func(codigo, estado string) (int, []byte) {
		t.Helper()
		q := url.Values{}
		if codigo != "" {
			q.Set("code", codigo)
		}
		if estado != "" {
			q.Set("state", estado)
		}
		return c.requisitar(http.MethodGet, "/v1/canais/meta/callback?"+q.Encode(), "", nil, "")
	}

	token1, agente1, canais1 := prepararConta("Ana", "ana@exemplo.com")
	if len(canais1) != 1 {
		t.Fatalf("agente novo deveria ter apenas o canal widget; veio %+v", canais1)
	}
	widget1 := canais1[0]
	chave1 := widget1.IdentificadorExterno
	if widget1.Tipo != canais.TipoWidget || widget1.Status != canais.StatusConectado || widget1.ID == "" {
		t.Fatalf("canal widget inesperado: %+v", widget1)
	}
	if len(chave1) != 64 {
		t.Fatalf("chave pública do widget deveria ter 64 hex; veio %q (%d)", chave1, len(chave1))
	}
	for _, r := range chave1 {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Fatalf("chave do widget com caractere inválido: %q", chave1)
		}
	}

	// Widget em rascunho: 403. Iniciar OAuth Meta sem assinatura ativa: gating 402.
	status, corpo := postarWidget(chave1, map[string]string{"mensagem": "Olá"})
	exigirErro(t, status, corpo, http.StatusForbidden, "agente_nao_publicado")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/canais/meta", nil, token1, c, http.StatusPaymentRequired, "assinatura_inativa")
	// Chave de widget desconhecida: 404 mesmo antes de qualquer gating.
	status, corpo = postarWidget(strings.Repeat("a", 64), map[string]string{"mensagem": "Olá"})
	exigirErro(t, status, corpo, http.StatusNotFound, "widget_nao_encontrado")

	// Assinatura ativa + publicação do agente 1.
	assinatura1 := ativarAssinatura(agente1)
	publicado := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes/"+agente1+"/publicar", nil, token1, http.StatusOK))
	if publicado.Status != agente.StatusPublicado {
		t.Fatalf("agente deveria estar publicado: %+v", publicado)
	}

	// ---------------------------------------------------------------------
	// OAuth Meta: state inválido, erro do usuário, código ausente e sucesso.
	// ---------------------------------------------------------------------
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/canais/meta", nil, "", c, http.StatusUnauthorized, "token_ausente")
	status, corpo = callback("codigo-ok", "state-adulterado")
	exigirErro(t, status, corpo, http.StatusBadRequest, "state_invalido")
	status, corpo = callback("", "")
	exigirErro(t, status, corpo, http.StatusBadRequest, "state_invalido")
	status, corpo = c.requisitar(http.MethodGet, "/v1/canais/meta/callback?error=access_denied&error_description=User+denied", "", nil, "")
	exigirErro(t, status, corpo, http.StatusBadRequest, "oauth_negado")

	estado1 := iniciarMeta(token1, agente1)
	token2, agente2, canais2 := prepararConta("Bruno", "bruno@exemplo.com")
	if len(canais2) != 1 || canais2[0].Tipo != canais.TipoWidget || canais2[0].IdentificadorExterno == chave1 {
		t.Fatalf("agente 2 deveria ter apenas seu próprio widget: %+v", canais2)
	}
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/canais/meta", nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	status, corpo = callback("", estado1)
	exigirErro(t, status, corpo, http.StatusBadRequest, "codigo_ausente")
	status, corpo = callback("codigo-errado", estado1)
	exigirErro(t, status, corpo, http.StatusBadGateway, "meta_oauth_falhou")

	status, corpo = callback("codigo-ok", estado1)
	if status != http.StatusOK {
		t.Fatalf("callback OAuth: status %d; corpo: %s", status, corpo)
	}
	resultado := decodificar[canais.ResultadoMeta](t, corpo)
	if resultado.AgenteID != agente1 || len(resultado.Canais) != 4 {
		t.Fatalf("callback deveria conectar 3 canais Meta + widget; veio %+v", resultado)
	}
	if bytes.Contains(corpo, []byte("token-pagina")) || bytes.Contains(corpo, []byte("token-longo")) ||
		bytes.Contains(corpo, []byte("credenciais")) || bytes.Contains(corpo, []byte("token-curto")) {
		t.Fatalf("callback não pode expor credenciais: %s", corpo)
	}
	if inscricoes := strings.Join(grafo.inscricoesCopia(), ","); inscricoes != "pagina-1,waba-1" {
		t.Fatalf("inscrições de webhook inesperadas: %q", inscricoes)
	}
	porTipo := map[string]canais.Canal{}
	for _, canal := range resultado.Canais {
		porTipo[canal.Tipo] = canal
	}
	for _, tipo := range []string{canais.TipoWhatsApp, canais.TipoMessenger, canais.TipoInstagram} {
		canal, ok := porTipo[tipo]
		if !ok {
			t.Fatalf("faltou o canal %s: %+v", tipo, resultado.Canais)
		}
		if canal.Status != canais.StatusConectado || canal.IdentificadorExterno == "" || len(canal.CredenciaisCifradas) != 0 {
			t.Errorf("canal %s inesperado na resposta: %+v", tipo, canal)
		}
	}
	if porTipo[canais.TipoMessenger].IdentificadorExterno != "pagina-1" ||
		porTipo[canais.TipoInstagram].IdentificadorExterno != "ig-1" ||
		porTipo[canais.TipoWhatsApp].IdentificadorExterno != "phone-1" {
		t.Fatalf("identificadores externos inesperados: %+v", porTipo)
	}

	// Credenciais cifradas no banco (AES-256-GCM) e nunca em texto puro.
	cifra, err := canais.NovaCifra(metaChaveCifraTeste)
	if err != nil {
		t.Fatalf("NovaCifra: %v", err)
	}
	tokensEsperados := map[string]string{
		canais.TipoWhatsApp:  "token-longo",
		canais.TipoMessenger: "token-pagina",
		canais.TipoInstagram: "token-pagina",
	}
	for tipo, tokenEsperado := range tokensEsperados {
		var cifradas []byte
		if err := pool.QueryRow(ctx, `SELECT credenciais_cifradas FROM canais WHERE agente_id = $1 AND tipo = $2`, agente1, tipo).Scan(&cifradas); err != nil {
			t.Fatalf("consultar credenciais de %s: %v", tipo, err)
		}
		if len(cifradas) == 0 {
			t.Fatalf("canal %s sem credenciais cifradas no banco", tipo)
		}
		if bytes.Contains(cifradas, []byte("token-")) {
			t.Errorf("credenciais do canal %s gravadas em texto puro", tipo)
		}
		aberto, err := cifra.Decifrar(cifradas)
		if err != nil {
			t.Fatalf("decifrar credenciais de %s: %v", tipo, err)
		}
		var credenciais canais.Credenciais
		if err := json.Unmarshal(aberto, &credenciais); err != nil {
			t.Fatalf("credenciais de %s inválidas: %v", tipo, err)
		}
		if credenciais.Token != tokenEsperado {
			t.Errorf("token do canal %s = %q, quer %q", tipo, credenciais.Token, tokenEsperado)
		}
	}

	// Reconexão do mesmo agente é idempotente (atualiza, não duplica).
	status, corpo = callback("codigo-ok", iniciarMeta(token1, agente1))
	if status != http.StatusOK || len(decodificar[canais.ResultadoMeta](t, corpo).Canais) != 4 {
		t.Fatalf("reconexão deveria manter 4 canais: status %d; corpo: %s", status, corpo)
	}
	var totalCanaisAgente1 int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM canais WHERE agente_id = $1`, agente1).Scan(&totalCanaisAgente1); err != nil {
		t.Fatalf("contar canais: %v", err)
	}
	if totalCanaisAgente1 != 4 {
		t.Fatalf("reconexão não deveria duplicar canais; total = %d", totalCanaisAgente1)
	}

	// ---------------------------------------------------------------------
	// Widget do site: validações, resposta pelo motor e persistência.
	// ---------------------------------------------------------------------
	status, corpo = postarWidget(chave1, map[string]string{"mensagem": ""})
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "mensagem")
	status, corpo = postarWidget(chave1, map[string]string{"mensagem": strings.Repeat("a", canais.TamanhoMaximoMensagemWidget+1)})
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "mensagem")
	status, corpo = postarWidget(chave1, map[string]string{"mensagem": "Oi", "contato": "invalido com espaco"})
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "contato")

	status, corpo = postarWidget(chave1, map[string]string{"mensagem": "Olá", "contato": "visitante-1"})
	if status != http.StatusOK {
		t.Fatalf("widget: status %d; corpo: %s", status, corpo)
	}
	primeira := decodificar[canais.RespostaWidget](t, corpo)
	if primeira.Resposta == "" || primeira.ConversaID == "" {
		t.Fatalf("resposta do widget incompleta: %+v", primeira)
	}
	if grafo.totalEnvios() != 0 {
		t.Fatalf("widget não pode enviar pela Graph API; envios = %d", grafo.totalEnvios())
	}
	var contatoConversa string
	if err := pool.QueryRow(ctx, `SELECT contato_externo FROM conversas WHERE id = $1 AND agente_id = $2 AND canal_id = $3`,
		primeira.ConversaID, agente1, widget1.ID).Scan(&contatoConversa); err != nil {
		t.Fatalf("conversa do widget não persistida: %v", err)
	}
	if contatoConversa != "visitante-1" {
		t.Fatalf("contato_externo = %q, quer visitante-1", contatoConversa)
	}
	var direcao, statusEnvio string
	if err := pool.QueryRow(ctx, `
		SELECT direcao, status_envio FROM mensagens
		WHERE conversa_id = $1 AND conteudo = $2 ORDER BY criado_em DESC LIMIT 1`,
		primeira.ConversaID, "Olá").Scan(&direcao, &statusEnvio); err != nil {
		t.Fatalf("mensagem de entrada do widget não persistida: %v", err)
	}
	if direcao != conversa.DirecaoEntrada || statusEnvio != conversa.StatusRecebida {
		t.Fatalf("entrada do widget = %s/%s, quer entrada/recebida", direcao, statusEnvio)
	}
	if err := pool.QueryRow(ctx, `
		SELECT direcao, status_envio FROM mensagens
		WHERE conversa_id = $1 AND conteudo = $2 ORDER BY criado_em DESC LIMIT 1`,
		primeira.ConversaID, primeira.Resposta).Scan(&direcao, &statusEnvio); err != nil {
		t.Fatalf("resposta do widget não persistida: %v", err)
	}
	if direcao != conversa.DirecaoSaida || statusEnvio != conversa.StatusEntregue {
		t.Fatalf("saída do widget = %s/%s, quer saida/entregue", direcao, statusEnvio)
	}

	// Mesmo contato reutiliza a conversa e acumula histórico.
	status, corpo = postarWidget(chave1, map[string]string{"mensagem": "E os preços?", "contato": "visitante-1"})
	if status != http.StatusOK {
		t.Fatalf("segunda mensagem no widget: status %d; corpo: %s", status, corpo)
	}
	segunda := decodificar[canais.RespostaWidget](t, corpo)
	if segunda.ConversaID != primeira.ConversaID || segunda.Resposta == "" {
		t.Fatalf("mesmo contato deveria reutilizar a conversa: %+v vs %+v", segunda, primeira)
	}
	var totalMensagens int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM mensagens WHERE conversa_id = $1`, primeira.ConversaID).Scan(&totalMensagens); err != nil {
		t.Fatalf("contar mensagens: %v", err)
	}
	if totalMensagens != 4 {
		t.Fatalf("conversa do widget deveria ter 4 mensagens; veio %d", totalMensagens)
	}

	// Sem contato informado, usa o contato padrão "visitante".
	status, corpo = postarWidget(chave1, map[string]string{"mensagem": "Oi"})
	if status != http.StatusOK {
		t.Fatalf("widget sem contato: status %d; corpo: %s", status, corpo)
	}
	anonima := decodificar[canais.RespostaWidget](t, corpo)
	if anonima.ConversaID == "" || anonima.ConversaID == primeira.ConversaID {
		t.Fatalf("contato padrão deveria gerar outra conversa: %+v", anonima)
	}
	if err := pool.QueryRow(ctx, `SELECT contato_externo FROM conversas WHERE id = $1`, anonima.ConversaID).Scan(&contatoConversa); err != nil {
		t.Fatalf("conversa padrão do widget: %v", err)
	}
	if contatoConversa != canais.ContatoPadraoWidget {
		t.Fatalf("contato padrão = %q, quer %q", contatoConversa, canais.ContatoPadraoWidget)
	}

	// ---------------------------------------------------------------------
	// Desconexão de canais: widget protegido, posse isolada, exclusão real.
	// ---------------------------------------------------------------------
	exigirErroEm(t, http.MethodDelete, "/v1/canais/"+widget1.ID, nil, token1, c, http.StatusConflict, "canal_widget_protegido")
	messengerID := porTipo[canais.TipoMessenger].ID
	exigirErroEm(t, http.MethodDelete, "/v1/canais/"+messengerID, nil, token2, c, http.StatusNotFound, "canal_nao_encontrado")
	exigirErroEm(t, http.MethodDelete, "/v1/canais/"+uid.Novo(), nil, token1, c, http.StatusNotFound, "canal_nao_encontrado")
	c.exigir(http.MethodDelete, "/v1/canais/"+messengerID, nil, token1, http.StatusNoContent)
	if restantes := listarCanais(token1, agente1); len(restantes) != 3 {
		t.Fatalf("após excluir messenger deveriam restar 3 canais; veio %d", len(restantes))
	}
	// Reconectar recria o canal excluído.
	status, corpo = callback("codigo-ok", iniciarMeta(token1, agente1))
	if status != http.StatusOK || len(decodificar[canais.ResultadoMeta](t, corpo).Canais) != 4 {
		t.Fatalf("reconexão após exclusão: status %d; corpo: %s", status, corpo)
	}

	// ---------------------------------------------------------------------
	// Conflito entre agentes: o mesmo canal externo não pertence a dois agentes.
	// ---------------------------------------------------------------------
	ativarAssinatura(agente2)
	estado2 := iniciarMeta(token2, agente2)
	status, corpo = callback("codigo-ok", estado2)
	exigirErro(t, status, corpo, http.StatusConflict, "canal_em_uso")
	if canaisAgente2 := listarCanais(token2, agente2); len(canaisAgente2) != 1 || canaisAgente2[0].Tipo != canais.TipoWidget {
		t.Fatalf("conflito não pode gravar nenhum canal parcial no agente 2: %+v", canaisAgente2)
	}
	var totalCanaisAgente2 int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM canais WHERE agente_id = $1`, agente2).Scan(&totalCanaisAgente2); err != nil {
		t.Fatalf("contar canais do agente 2: %v", err)
	}
	if totalCanaisAgente2 != 1 {
		t.Fatalf("agente 2 deveria permanecer só com o widget; total = %d", totalCanaisAgente2)
	}

	// ---------------------------------------------------------------------
	// Verificação do webhook (GET) e entrega de eventos (POST).
	// ---------------------------------------------------------------------
	status, corpo = c.requisitar(http.MethodGet, "/webhooks/meta?hub.mode=subscribe&hub.verify_token="+metaVerifyToken+"&hub.challenge=desafio-123", "", nil, "")
	if status != http.StatusOK || string(corpo) != "desafio-123" {
		t.Fatalf("verificação do webhook = %d/%q, quer 200/desafio-123", status, corpo)
	}
	exigirErroEm(t, http.MethodGet, "/webhooks/meta?hub.mode=subscribe&hub.verify_token=errado&hub.challenge=x", nil, "", c, http.StatusForbidden, "verificacao_invalida")
	exigirErroEm(t, http.MethodGet, "/webhooks/meta?hub.mode=unsubscribe&hub.verify_token="+metaVerifyToken+"&hub.challenge=x", nil, "", c, http.StatusBadRequest, "modo_invalido")

	processarWebhook := func(payload []byte) canais.ResultadoWebhook {
		t.Helper()
		status, resp := postarWebhookMeta(t, srv, payload, assinaturaMetaTeste(metaSegredoWebhook, payload))
		if status != http.StatusOK {
			t.Fatalf("webhook: status %d; corpo: %s", status, resp)
		}
		return decodificar[canais.ResultadoWebhook](t, resp)
	}
	exigirResumo := func(obtido canais.ResultadoWebhook, recebidos, processados, duplicados, ignorados int) {
		t.Helper()
		if obtido.Recebidos != recebidos || obtido.Processados != processados || obtido.Duplicados != duplicados || obtido.Ignorados != ignorados {
			t.Fatalf("resumo do webhook = %+v, quer recebidos=%d processados=%d duplicados=%d ignorados=%d",
				obtido, recebidos, processados, duplicados, ignorados)
		}
	}

	// Messenger: mensagem recebida vira conversa, motor responde e a Graph API envia.
	payloadMsg := payloadMessengerMeta("pagina-1", "usuario-1", "m_1", "Olá")
	exigirResumo(processarWebhook(payloadMsg), 1, 1, 0, 0)
	envio := grafo.ultimoEnvio(t)
	if envio.Caminho != "/v21.0/pagina-1/messages" || envio.Token != "Bearer token-pagina" {
		t.Fatalf("envio messenger inesperado: caminho=%q token=%q", envio.Caminho, envio.Token)
	}
	destino, _ := envio.Corpo["recipient"].(map[string]any)
	mensagem, _ := envio.Corpo["message"].(map[string]any)
	if destino["id"] != "usuario-1" || envio.Corpo["messaging_type"] != "RESPONSE" {
		t.Fatalf("corpo messenger inesperado: %v", envio.Corpo)
	}
	var respostaTexto string
	if err := pool.QueryRow(ctx, `
		SELECT m.conteudo FROM mensagens m
		JOIN conversas c ON c.id = m.conversa_id
		WHERE c.agente_id = $1 AND c.contato_externo = 'usuario-1' AND m.direcao = 'saida'
		ORDER BY m.criado_em DESC LIMIT 1`, agente1).Scan(&respostaTexto); err != nil {
		t.Fatalf("resposta ao messenger não persistida: %v", err)
	}
	if respostaTexto == "" || mensagem["text"] != respostaTexto {
		t.Fatalf("texto enviado à Meta = %v, quer a resposta persistida %q", mensagem["text"], respostaTexto)
	}
	exigirStatusMensagem := func(contato, texto, direcaoEsperada, statusEsperado string) {
		t.Helper()
		var total int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM mensagens m
			JOIN conversas c ON c.id = m.conversa_id
			WHERE c.agente_id = $1 AND c.contato_externo = $2 AND m.direcao = $3 AND m.conteudo = $4 AND m.status_envio = $5`,
			agente1, contato, direcaoEsperada, texto, statusEsperado).Scan(&total); err != nil {
			t.Fatalf("consultar mensagem: %v", err)
		}
		if total != 1 {
			t.Fatalf("mensagem %s/%s de %q com status %q: total = %d, quer 1", direcaoEsperada, texto, contato, statusEsperado, total)
		}
	}
	exigirStatusMensagem("usuario-1", "Olá", conversa.DirecaoEntrada, conversa.StatusRecebida)
	exigirStatusMensagem("usuario-1", respostaTexto, conversa.DirecaoSaida, conversa.StatusEnviada)
	var eventoProcessado bool
	if err := pool.QueryRow(ctx, `
		SELECT processado_em IS NOT NULL FROM webhook_eventos
		WHERE origem = 'meta' AND chave = 'msg:m_1'`).Scan(&eventoProcessado); err != nil || !eventoProcessado {
		t.Fatalf("evento msg:m_1 deveria estar registrado e processado (err=%v)", err)
	}

	// Reentrega do mesmo evento: duplicado, sem nova mensagem nem novo envio.
	enviosAntes := grafo.totalEnvios()
	exigirResumo(processarWebhook(payloadMsg), 1, 0, 1, 0)
	if grafo.totalEnvios() != enviosAntes {
		t.Fatalf("reentrega não pode enviar nova mensagem à Meta: %d -> %d", enviosAntes, grafo.totalEnvios())
	}
	var totalSaidas int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM mensagens m
		JOIN conversas c ON c.id = m.conversa_id
		WHERE c.agente_id = $1 AND c.contato_externo = 'usuario-1' AND m.direcao = 'saida'`, agente1).Scan(&totalSaidas); err != nil {
		t.Fatalf("contar saídas: %v", err)
	}
	if totalSaidas != 1 {
		t.Fatalf("reentrega não pode duplicar mensagem; saídas = %d", totalSaidas)
	}

	// Assinatura inválida e payload inválido.
	status, corpo = postarWebhookMeta(t, srv, payloadMsg, "sha256="+strings.Repeat("0", 64))
	exigirErro(t, status, corpo, http.StatusForbidden, "assinatura_invalida")
	status, corpo = postarWebhookMeta(t, srv, payloadMsg, "")
	exigirErro(t, status, corpo, http.StatusForbidden, "assinatura_invalida")
	invalido := []byte(`{"object":`)
	status, corpo = postarWebhookMeta(t, srv, invalido, assinaturaMetaTeste(metaSegredoWebhook, invalido))
	exigirErro(t, status, corpo, http.StatusBadRequest, "payload_invalido")

	// WhatsApp: endpoint do phone_number_id, token do WABA e payload whatsapp.
	payloadWhats := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"waba-1","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"display_phone_number":"5511999990000","phone_number_id":"phone-1"},"messages":[{"from":"5511888887777","id":"wamid.A","timestamp":"1700000000","type":"text","text":{"body":"Olá pelo WhatsApp"}}]}}]}]}`)
	exigirResumo(processarWebhook(payloadWhats), 1, 1, 0, 0)
	envio = grafo.ultimoEnvio(t)
	if envio.Caminho != "/v21.0/phone-1/messages" || envio.Token != "Bearer token-longo" {
		t.Fatalf("envio whatsapp inesperado: caminho=%q token=%q", envio.Caminho, envio.Token)
	}
	textoWhats, _ := envio.Corpo["text"].(map[string]any)
	if envio.Corpo["messaging_product"] != "whatsapp" || envio.Corpo["to"] != "5511888887777" || envio.Corpo["type"] != "text" || textoWhats["body"] == "" {
		t.Fatalf("corpo whatsapp inesperado: %v", envio.Corpo)
	}
	exigirStatusMensagem("5511888887777", "Olá pelo WhatsApp", conversa.DirecaoEntrada, conversa.StatusRecebida)
	var respostaWhats string
	if err := pool.QueryRow(ctx, `
		SELECT m.conteudo FROM mensagens m
		JOIN conversas c ON c.id = m.conversa_id
		WHERE c.agente_id = $1 AND c.contato_externo = '5511888887777' AND m.direcao = 'saida'`, agente1).Scan(&respostaWhats); err != nil {
		t.Fatalf("resposta ao whatsapp não persistida: %v", err)
	}
	if textoWhats["body"] != respostaWhats {
		t.Fatalf("texto whatsapp enviado = %v, quer %q", textoWhats["body"], respostaWhats)
	}
	exigirStatusMensagem("5511888887777", respostaWhats, conversa.DirecaoSaida, conversa.StatusEnviada)

	// Instagram: usa o id da conta IG e o token da página.
	payloadIG := []byte(`{"object":"instagram","entry":[{"id":"ig-1","messaging":[{"sender":{"id":"igsid-1"},"recipient":{"id":"ig-1"},"timestamp":2000,"message":{"mid":"m_ig","text":"Oi pelo Instagram"}}]}]}`)
	exigirResumo(processarWebhook(payloadIG), 1, 1, 0, 0)
	envio = grafo.ultimoEnvio(t)
	if envio.Caminho != "/v21.0/ig-1/messages" || envio.Token != "Bearer token-pagina" {
		t.Fatalf("envio instagram inesperado: caminho=%q token=%q", envio.Caminho, envio.Token)
	}
	destino, _ = envio.Corpo["recipient"].(map[string]any)
	mensagem, _ = envio.Corpo["message"].(map[string]any)
	var respostaIG string
	if err := pool.QueryRow(ctx, `
		SELECT m.conteudo FROM mensagens m
		JOIN conversas c ON c.id = m.conversa_id
		WHERE c.agente_id = $1 AND c.contato_externo = 'igsid-1' AND m.direcao = 'saida'`, agente1).Scan(&respostaIG); err != nil {
		t.Fatalf("resposta ao instagram não persistida: %v", err)
	}
	if destino["id"] != "igsid-1" || mensagem["text"] != respostaIG || envio.Corpo["messaging_type"] != "RESPONSE" {
		t.Fatalf("corpo instagram inesperado: %v", envio.Corpo)
	}
	exigirStatusMensagem("igsid-1", respostaIG, conversa.DirecaoSaida, conversa.StatusEnviada)

	// Página não conectada: evento ignorado, sem envio.
	enviosAntes = grafo.totalEnvios()
	exigirResumo(processarWebhook(payloadMessengerMeta("pagina-desconhecida", "usuario-x", "m_x", "Oi")), 1, 0, 0, 1)
	if grafo.totalEnvios() != enviosAntes {
		t.Fatal("página desconhecida não pode gerar envio")
	}

	// Falha no envio pela Graph API: resposta fica com status erro e o webhook responde 200.
	grafo.definirFalhar(true)
	exigirResumo(processarWebhook(payloadMessengerMeta("pagina-1", "usuario-1", "m_2", "Outra pergunta")), 1, 1, 0, 0)
	grafo.definirFalhar(false)
	var totalErro int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM mensagens m
		JOIN conversas c ON c.id = m.conversa_id
		WHERE c.agente_id = $1 AND c.contato_externo = 'usuario-1' AND m.direcao = 'saida' AND m.status_envio = 'erro'`, agente1).Scan(&totalErro); err != nil {
		t.Fatalf("contar mensagens com erro: %v", err)
	}
	if totalErro != 1 {
		t.Fatalf("falha de envio deveria deixar 1 resposta com status erro; veio %d", totalErro)
	}

	// ---------------------------------------------------------------------
	// Gating: assinatura expirada e agente despublicado bloqueiam widget e webhook.
	// ---------------------------------------------------------------------
	if _, err := pool.Exec(ctx, `UPDATE assinaturas SET status = 'expirada' WHERE id = $1`, assinatura1); err != nil {
		t.Fatalf("expirar assinatura: %v", err)
	}
	status, corpo = postarWidget(chave1, map[string]string{"mensagem": "Oi"})
	exigirErro(t, status, corpo, http.StatusPaymentRequired, "assinatura_inativa")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/canais/meta", nil, token1, c, http.StatusPaymentRequired, "assinatura_inativa")
	enviosAntes = grafo.totalEnvios()
	exigirResumo(processarWebhook(payloadMessengerMeta("pagina-1", "usuario-1", "m_3", "Sem assinatura")), 1, 0, 0, 1)
	if grafo.totalEnvios() != enviosAntes {
		t.Fatal("agente sem assinatura ativa não pode gerar envio")
	}
	if _, err := pool.Exec(ctx, `UPDATE assinaturas SET status = 'ativa' WHERE id = $1`, assinatura1); err != nil {
		t.Fatalf("reativar assinatura: %v", err)
	}

	despublicado := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes/"+agente1+"/despublicar", nil, token1, http.StatusOK))
	if despublicado.Status == agente.StatusPublicado {
		t.Fatalf("agente deveria ter sido despublicado: %+v", despublicado)
	}
	status, corpo = postarWidget(chave1, map[string]string{"mensagem": "Oi"})
	exigirErro(t, status, corpo, http.StatusForbidden, "agente_nao_publicado")
	enviosAntes = grafo.totalEnvios()
	exigirResumo(processarWebhook(payloadMessengerMeta("pagina-1", "usuario-1", "m_4", "Despublicado")), 1, 0, 0, 1)
	if grafo.totalEnvios() != enviosAntes {
		t.Fatal("agente despublicado não pode gerar envio")
	}
}

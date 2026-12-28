package httpapi_test

import (
	"context"
	"encoding/json"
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
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/pagamento"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
)

const (
	efiTokenWebhookTeste = "segredo-webhook"
	efiChaveCifraTeste   = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
)

// efiIntegracaoFake simula as APIs da Efí Pay (OAuth, PIX, Cobranças/Assinaturas e Notificações).
type efiIntegracaoFake struct {
	mu          sync.Mutex
	chamadas    []string
	pix         map[string]map[string]any
	pagos       map[string]string // txid -> horário RFC3339 do pagamento
	planos      int
	assinaturas []map[string]any
	canceladas  []string
}

func novoEfiIntegracaoFake() *efiIntegracaoFake {
	return &efiIntegracaoFake{pix: map[string]map[string]any{}, pagos: map[string]string{}}
}

func (f *efiIntegracaoFake) marcarPago(txid string) {
	f.mu.Lock()
	f.pagos[txid] = time.Now().UTC().Format(time.RFC3339)
	f.mu.Unlock()
}

func (f *efiIntegracaoFake) canceladasCopia() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.canceladas...)
}

func (f *efiIntegracaoFake) totalPix() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.pix)
}

func (f *efiIntegracaoFake) handler() http.HandlerFunc {
	responder := func(w http.ResponseWriter, status int, corpo any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(corpo)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.chamadas = append(f.chamadas, r.Method+" "+r.URL.Path)
		f.mu.Unlock()

		if r.URL.Path == "/oauth/token" {
			usuario, senha, ok := r.BasicAuth()
			if !ok || usuario != "client-1" || senha != "segredo-1" {
				responder(w, 401, map[string]any{"error": "invalid_client", "error_description": "credenciais invalidas"})
				return
			}
			responder(w, 200, map[string]any{"access_token": "token-oauth", "expires_in": 3600})
			return
		}
		if r.Header.Get("Authorization") != "Bearer token-oauth" {
			responder(w, 401, map[string]any{"nome": "naoAutorizado", "mensagem": "token invalido", "codigo": 401})
			return
		}
		dados, _ := io.ReadAll(r.Body)
		var corpo map[string]any
		_ = json.Unmarshal(dados, &corpo)
		caminho := r.URL.Path

		switch {
		case r.Method == http.MethodPut && strings.HasPrefix(caminho, "/v2/webhook/"):
			responder(w, 200, map[string]any{})
		case r.Method == http.MethodPut && strings.HasPrefix(caminho, "/v2/cob/"):
			txid := strings.TrimPrefix(caminho, "/v2/cob/")
			f.mu.Lock()
			f.pix[txid] = corpo
			f.mu.Unlock()
			responder(w, 201, map[string]any{
				"txid": txid, "status": "ATIVA", "pixCopiaECola": "000201-pix-" + txid,
				"calendario": map[string]any{"criacao": time.Now().UTC().Format(time.RFC3339), "expiracao": 3600},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(caminho, "/v2/cob/"):
			txid := strings.TrimPrefix(caminho, "/v2/cob/")
			f.mu.Lock()
			horario, pago := f.pagos[txid]
			f.mu.Unlock()
			if pago {
				responder(w, 200, map[string]any{
					"txid": txid, "status": "CONCLUIDA", "valor": map[string]any{"original": "1.00"},
					"pix": []map[string]any{{"endToEndId": "E-" + txid, "txid": txid, "valor": "1.00", "horario": horario}},
				})
				return
			}
			responder(w, 200, map[string]any{"txid": txid, "status": "ATIVA", "valor": map[string]any{"original": "1.00"}})
		case r.Method == http.MethodPost && caminho == "/v1/plan":
			f.mu.Lock()
			f.planos++
			id := 1017 + f.planos
			f.mu.Unlock()
			responder(w, 200, map[string]any{"code": 200, "data": map[string]any{"plan_id": id, "name": corpo["name"], "interval": corpo["interval"], "repeats": corpo["repeats"]}})
		case r.Method == http.MethodPost && strings.HasPrefix(caminho, "/v1/plan/") && strings.HasSuffix(caminho, "/subscription/one-step"):
			f.mu.Lock()
			f.assinaturas = append(f.assinaturas, corpo)
			n := len(f.assinaturas)
			f.mu.Unlock()
			subID := 20000 + n
			chargeID := 30000 + n
			token := ""
			if bloco, ok := corpo["payment"].(map[string]any); ok {
				if cartao, ok := bloco["credit_card"].(map[string]any); ok {
					token, _ = cartao["payment_token"].(string)
				}
			}
			if token == "tok-recusado" {
				responder(w, 200, map[string]any{"code": 200, "data": map[string]any{
					"subscription_id": subID, "status": "new",
					"charge": map[string]any{"id": chargeID, "status": "unpaid", "parcel": 1, "total": 19990},
				}})
				return
			}
			responder(w, 200, map[string]any{"code": 200, "data": map[string]any{
				"subscription_id": subID, "status": "active",
				"charge": map[string]any{"id": chargeID, "status": "approved", "parcel": 1, "total": 19990},
			}})
		case r.Method == http.MethodPut && strings.HasPrefix(caminho, "/v1/subscription/") && strings.HasSuffix(caminho, "/cancel"):
			id := strings.TrimSuffix(strings.TrimPrefix(caminho, "/v1/subscription/"), "/cancel")
			f.mu.Lock()
			f.canceladas = append(f.canceladas, id)
			f.mu.Unlock()
			responder(w, 200, map[string]any{"code": 200, "data": map[string]any{"subscription_id": id, "status": "canceled"}})
		default:
			responder(w, 404, map[string]any{"nome": "naoEncontrado", "mensagem": "rota desconhecida", "codigo": 404})
		}
	}
}

func TestAssinaturaRecorrenteComPostgres(t *testing.T) {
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

	efi := novoEfiIntegracaoFake()
	srvEfi := httptest.NewServer(efi.handler())
	defer srvEfi.Close()

	st := store.Novo(pool)
	authSvc, err := auth.Novo(st.Auth(), auth.Opcoes{Secret: "segredo-de-integracao"})
	if err != nil {
		t.Fatalf("auth.Novo: %v", err)
	}
	empresaSvc := empresa.Novo(st.Empresas())
	gateway, err := pagamento.NovoEfi(pagamento.OpcoesEfi{
		ClientID:     "client-1",
		ClientSecret: "segredo-1",
		Ambiente:     "homologacao",
		CobrancasURL: srvEfi.URL,
		PixURL:       srvEfi.URL,
		PixChave:     "chave-pix",
		WebhookURL:   "https://api.exemplo.com.br/webhooks/efipay?token=" + efiTokenWebhookTeste,
		HTTPClient:   srvEfi.Client(),
	})
	if err != nil {
		t.Fatalf("pagamento.NovoEfi: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	var agenteSvc *agente.Service
	assinaturaSvc := assinatura.Novo(assinatura.Dependencias{
		Repo:       st.Assinaturas(),
		Pagamentos: st.Assinaturas(),
		Eventos:    st.Webhooks(),
		Gateway:    gateway,
		ObterAgente: func(ctx context.Context, usuarioID, agenteID string) (*assinatura.AgenteResumo, error) {
			a, err := agenteSvc.Obter(ctx, usuarioID, agenteID)
			if err != nil {
				return nil, err
			}
			return &assinatura.AgenteResumo{ID: a.ID, Status: a.Status}, nil
		},
		ObterAgentePorID: func(ctx context.Context, agenteID string) (*assinatura.AgenteResumo, error) {
			a, err := agenteSvc.ObterPorID(ctx, agenteID)
			if err != nil {
				return nil, err
			}
			return &assinatura.AgenteResumo{ID: a.ID, Status: a.Status}, nil
		},
		DefinirStatusAgente: func(ctx context.Context, agenteID, status string) error {
			return agenteSvc.DefinirStatus(ctx, agenteID, status)
		},
		WebhookToken: efiTokenWebhookTeste,
		Logger:       logger,
	})
	agenteSvc = agente.Novo(st.Agentes(), empresaSvc, assinaturaSvc)
	catalogoSvc := catalogo.Novo(st.Catalogo(), agenteSvc)
	motorSvc := motor.Novo(agenteSvc, catalogoSvc, nil)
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
		FrontendURL: "https://app.theworldbusiness.com.br",
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	c := &cliente{t: t, srv: srv}

	// Conta: Ana (empresa + agente) e Bruno (para testar isolamento de posse).
	registrar := func(nome, email string) (token string) {
		t.Helper()
		sessao := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
			"nome": nome, "email": email, "senha": "senha-forte-1",
		}, "", http.StatusCreated))
		return sessao.AccessToken
	}
	token1 := registrar("Ana", "ana@exemplo.com")
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome: "Barbearia da Ana", SegmentoCNAE: "9602-5/01", Estado: "SP", Municipios: []string{"São Paulo"},
	}, token1, http.StatusOK)
	agente1 := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), token1, http.StatusCreated)).ID
	token2 := registrar("Bruno", "bruno@exemplo.com")
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome: "Oficina do Bruno", SegmentoCNAE: "9602-5/01", Estado: "RJ",
	}, token2, http.StatusOK)

	consultarAssinatura := func(token, agenteID string) assinatura.Assinatura {
		t.Helper()
		return decodificar[assinatura.Assinatura](t, c.exigir(http.MethodGet, "/v1/agentes/"+agenteID+"/assinatura", nil, token, http.StatusOK))
	}
	chaveWidget := func(agenteID string) string {
		t.Helper()
		envelope := decodificar[struct {
			Canais []canais.Canal `json:"canais"`
		}](t, c.exigir(http.MethodGet, "/v1/agentes/"+agenteID+"/canais", nil, token1, http.StatusOK))
		for _, canal := range envelope.Canais {
			if canal.Tipo == canais.TipoWidget {
				return canal.IdentificadorExterno
			}
		}
		t.Fatalf("agente %s sem canal widget", agenteID)
		return ""
	}
	conversarWidget := func(agenteID string) (int, []byte) {
		t.Helper()
		return c.json(http.MethodPost, "/v1/widget/"+chaveWidget(agenteID)+"/mensagens", map[string]string{"mensagem": "Olá"}, "")
	}

	// ---------------------------------------------------------------------
	// 1) Assinatura PIX mensal: cobrança pendente, gating de publicação e ativação pelo webhook.
	// ---------------------------------------------------------------------
	exigirErroEm(t, http.MethodGet, "/v1/agentes/"+agente1+"/assinatura", nil, token1, c, http.StatusNotFound, "assinatura_nao_encontrada")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{"plano": "vitalicio", "forma_pagamento": "pix"}, token1, c, http.StatusUnprocessableEntity, "validacao", "plano")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{"plano": "mensal", "forma_pagamento": "cartao"}, token1, c,
		http.StatusUnprocessableEntity, "validacao", "payment_token")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{"plano": "mensal", "forma_pagamento": "pix"}, token2, c, http.StatusNotFound, "agente_nao_encontrado")

	antes := time.Now().UTC()
	criada := decodificar[assinatura.ResultadoIniciar](t, c.exigir(http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{
		"plano": "mensal", "forma_pagamento": "pix",
	}, token1, http.StatusCreated))
	if criada.Assinatura == nil || criada.Assinatura.Status != assinatura.StatusPendente || criada.Assinatura.Plano != "mensal" ||
		criada.Pagamento == nil || criada.Pagamento.Status != pagamento.StatusPendente || criada.Pagamento.ValorCentavos != 19990 || criada.Pagamento.Tipo != assinatura.TipoPagamentoAssinatura {
		t.Fatalf("contratação PIX inesperada: %+v / %+v", criada.Assinatura, criada.Pagamento)
	}
	if criada.Pix == nil || criada.Pix.TxID == "" || criada.Pix.CopiaECola != "000201-pix-"+criada.Pix.TxID || criada.Pagamento.GatewayID != criada.Pix.TxID {
		t.Fatalf("PIX da contratação inesperado: %+v (pagamento %+v)", criada.Pix, criada.Pagamento)
	}
	if criada.Pix.ExpiraEm == nil || criada.Pix.ExpiraEm.Before(antes.Add(55*time.Minute)) || criada.Pix.ExpiraEm.After(antes.Add(65*time.Minute)) {
		t.Fatalf("expiração do PIX fora do esperado: %v", criada.Pix.ExpiraEm)
	}
	var copiaBanco, statusAssinaturaBanco string
	if err := pool.QueryRow(ctx, `SELECT payload->>'copia_e_cola' FROM pagamentos WHERE id = $1`, criada.Pagamento.ID).Scan(&copiaBanco); err != nil {
		t.Fatalf("consultar payload do pagamento: %v", err)
	}
	if copiaBanco != criada.Pix.CopiaECola {
		t.Fatalf("copia_e_cola no banco = %q, quer %q", copiaBanco, criada.Pix.CopiaECola)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM assinaturas WHERE id = $1`, criada.Assinatura.ID).Scan(&statusAssinaturaBanco); err != nil || statusAssinaturaBanco != assinatura.StatusPendente {
		t.Fatalf("assinatura no banco deveria estar pendente: %q / %v", statusAssinaturaBanco, err)
	}

	// Repetir a contratação com a cobrança pendente devolve a mesma cobrança.
	repetida := decodificar[assinatura.ResultadoIniciar](t, c.exigir(http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{
		"plano": "mensal", "forma_pagamento": "pix",
	}, token1, http.StatusCreated))
	if repetida.Pagamento.ID != criada.Pagamento.ID || efi.totalPix() != 1 {
		t.Fatalf("cobrança pendente deveria ser reaproveitada: %+v (pix no gateway=%d)", repetida.Pagamento, efi.totalPix())
	}

	// Consulta mostra a assinatura pendente com o PIX pendente.
	pendente := consultarAssinatura(token1, agente1)
	if pendente.Status != assinatura.StatusPendente || pendente.PagamentoPendente == nil || pendente.PagamentoPendente.ID != criada.Pagamento.ID {
		t.Fatalf("consulta da assinatura pendente inesperada: %+v", pendente)
	}
	if pendente.PagamentoPendente == nil || !strings.Contains(string(pendente.PagamentoPendente.Payload), criada.Pix.CopiaECola) {
		t.Fatal("pagamento pendente deveria trazer o payload do PIX")
	}

	// Gating: publicar sem assinatura ativa -> 402.
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/publicar", nil, token1, c, http.StatusPaymentRequired, "assinatura_inativa")

	// Webhook: token errado -> 403; PIX ainda não pago -> ignorado.
	corpoPix := []byte(fmt.Sprintf(`{"pix":[{"txid":%q,"valor":"199.90"}]}`, criada.Pix.TxID))
	status, corpo := c.requisitar(http.MethodPost, "/webhooks/efipay?token=errado", "application/json", corpoPix, "")
	exigirErro(t, status, corpo, http.StatusForbidden, "webhook_invalido")
	corpoInvalido := []byte(`{"sem":"pix"}`)
	status, corpo = c.requisitar(http.MethodPost, "/webhooks/efipay?token="+efiTokenWebhookTeste, "application/json", corpoInvalido, "")
	exigirErro(t, status, corpo, http.StatusBadRequest, "payload_invalido")
	resultado := decodificar[assinatura.ResultadoWebhook](t, c.exigir(http.MethodPost, "/webhooks/efipay?token="+efiTokenWebhookTeste, json.RawMessage(corpoPix), "", http.StatusOK))
	if resultado.Recebidos != 1 || resultado.Ignorados != 1 || resultado.Processados != 0 {
		t.Fatalf("webhook de PIX pendente inesperado: %+v", resultado)
	}
	if consultarAssinatura(token1, agente1).Status != assinatura.StatusPendente {
		t.Fatal("PIX não pago não pode ativar a assinatura")
	}

	// PIX pago no gateway (o fake confirma na consulta) -> webhook ativa a assinatura.
	efi.marcarPago(criada.Pix.TxID)
	resultado = decodificar[assinatura.ResultadoWebhook](t, c.exigir(http.MethodPost, "/webhooks/efipay?token="+efiTokenWebhookTeste, json.RawMessage(corpoPix), "", http.StatusOK))
	if resultado.Recebidos != 1 || resultado.Processados != 1 || resultado.Ignorados != 0 || resultado.Duplicados != 0 {
		t.Fatalf("webhook de PIX pago inesperado: %+v", resultado)
	}
	ativa := consultarAssinatura(token1, agente1)
	if ativa.Status != assinatura.StatusAtiva || ativa.InicioEm == nil || ativa.FimEm == nil || ativa.PagamentoPendente != nil {
		t.Fatalf("assinatura não ativada: %+v", ativa)
	}
	if !ativa.InicioEm.After(antes.Add(-time.Minute)) || ativa.FimEm.Before(antes.AddDate(0, 1, 0).Add(-time.Minute)) || ativa.FimEm.After(time.Now().AddDate(0, 1, 0).Add(time.Minute)) {
		t.Fatalf("vigência da assinatura mensal inesperada: %v -> %v", ativa.InicioEm, ativa.FimEm)
	}
	var statusPagamento string
	var pagoEm *time.Time
	if err := pool.QueryRow(ctx, `SELECT status, pago_em FROM pagamentos WHERE id = $1`, criada.Pagamento.ID).Scan(&statusPagamento, &pagoEm); err != nil {
		t.Fatalf("consultar pagamento: %v", err)
	}
	if statusPagamento != pagamento.StatusPago || pagoEm == nil {
		t.Fatalf("pagamento deveria estar pago: %s / %v", statusPagamento, pagoEm)
	}
	var processado bool
	if err := pool.QueryRow(ctx, `SELECT processado_em IS NOT NULL FROM webhook_eventos WHERE origem = 'efipay' AND chave = $1`, "pix:"+criada.Pix.TxID).Scan(&processado); err != nil || !processado {
		t.Fatalf("evento do webhook deveria estar processado: %v / %v", processado, err)
	}

	// Reentrega do mesmo webhook é duplicada.
	resultado = decodificar[assinatura.ResultadoWebhook](t, c.exigir(http.MethodPost, "/webhooks/efipay?token="+efiTokenWebhookTeste, json.RawMessage(corpoPix), "", http.StatusOK))
	if resultado.Duplicados != 1 || resultado.Processados != 0 || resultado.Recebidos != 1 {
		t.Fatalf("reentrega do webhook deveria ser duplicada: %+v", resultado)
	}

	// Com assinatura ativa: publica e o widget do site passa a atender.
	publicado := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes/"+agente1+"/publicar", nil, token1, http.StatusOK))
	if publicado.Status != agente.StatusPublicado {
		t.Fatalf("agente deveria estar publicado: %+v", publicado)
	}
	status, corpo = conversarWidget(agente1)
	if status != http.StatusOK {
		t.Fatalf("widget com assinatura ativa: status %d; corpo: %s", status, corpo)
	}
	if resposta := decodificar[canais.RespostaWidget](t, corpo); resposta.Resposta == "" {
		t.Fatal("widget deveria responder com assinatura ativa")
	}

	// Mesmo plano ativo -> 409; cartão sem token -> 422.
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{"plano": "mensal", "forma_pagamento": "pix"}, token1, c, http.StatusConflict, "assinatura_ja_ativa")

	// ---------------------------------------------------------------------
	// 2) Upgrade mensal -> anual: crédito proporcional e novo ciclo de 12 meses.
	// ---------------------------------------------------------------------
	upgrade := decodificar[assinatura.ResultadoIniciar](t, c.exigir(http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{
		"plano": "anual", "forma_pagamento": "pix",
	}, token1, http.StatusCreated))
	if upgrade.Pagamento.Tipo != assinatura.TipoPagamentoUpgrade || upgrade.Pagamento.ValorCentavos <= 0 || upgrade.Pagamento.ValorCentavos >= 179880 {
		t.Fatalf("pagamento de upgrade inesperado: %+v", upgrade.Pagamento)
	}
	if upgrade.Pix == nil || upgrade.Pix.TxID == "" {
		t.Fatalf("upgrade deveria gerar PIX: %+v", upgrade)
	}
	if aindaMensal := consultarAssinatura(token1, agente1); aindaMensal.Plano != "mensal" || aindaMensal.Status != assinatura.StatusAtiva || aindaMensal.PagamentoPendente == nil || aindaMensal.PagamentoPendente.Tipo != assinatura.TipoPagamentoUpgrade {
		t.Fatalf("upgrade não pode mudar a assinatura antes do pagamento: %+v", aindaMensal)
	}
	efi.marcarPago(upgrade.Pix.TxID)
	corpoUpgrade := []byte(fmt.Sprintf(`{"pix":[{"txid":%q}]}`, upgrade.Pix.TxID))
	resultado = decodificar[assinatura.ResultadoWebhook](t, c.exigir(http.MethodPost, "/webhooks/efipay?token="+efiTokenWebhookTeste, json.RawMessage(corpoUpgrade), "", http.StatusOK))
	if resultado.Processados != 1 {
		t.Fatalf("webhook do upgrade inesperado: %+v", resultado)
	}
	anual := consultarAssinatura(token1, agente1)
	if anual.Plano != "anual" || anual.Status != assinatura.StatusAtiva || anual.InicioEm == nil || anual.FimEm == nil {
		t.Fatalf("upgrade não aplicado: %+v", anual)
	}
	if anual.FimEm.Before(anual.InicioEm.AddDate(0, 12, 0).Add(-time.Minute)) || anual.FimEm.After(anual.InicioEm.AddDate(0, 12, 0).Add(time.Minute)) {
		t.Fatalf("ciclo anual inesperado: %v -> %v", anual.InicioEm, anual.FimEm)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM pagamentos WHERE id = $1`, upgrade.Pagamento.ID).Scan(&statusPagamento); err != nil || statusPagamento != pagamento.StatusPago {
		t.Fatalf("pagamento do upgrade deveria estar pago: %q / %v", statusPagamento, err)
	}
	// Troca anual -> mensal não é upgrade suportado.
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/assinatura", map[string]string{"plano": "mensal", "forma_pagamento": "pix"}, token1, c, http.StatusConflict, "plano_nao_suportado")

	// ---------------------------------------------------------------------
	// 3) Cartão recorrente: ativação imediata, cancelamento no gateway e gating.
	// ---------------------------------------------------------------------
	agente2 := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), token1, http.StatusCreated)).ID
	entradaCartao := map[string]any{
		"plano": "mensal", "forma_pagamento": "cartao", "payment_token": "tok-aprovado",
		"cliente":  map[string]string{"nome": "Ana Souza", "cpf": "123.456.789-09", "email": "ana@exemplo.com", "telefone": "(11) 99999-0000", "nascimento": "1990-05-20"},
		"endereco": map[string]string{"rua": "Av. Paulista", "numero": "1000", "bairro": "Bela Vista", "cep": "01310-100", "cidade": "São Paulo", "estado": "SP"},
	}
	cartao := decodificar[assinatura.ResultadoIniciar](t, c.exigir(http.MethodPost, "/v1/agentes/"+agente2+"/assinatura", entradaCartao, token1, http.StatusCreated))
	if cartao.Pix != nil || cartao.Assinatura == nil || cartao.Assinatura.Status != assinatura.StatusAtiva || cartao.Assinatura.GatewayID == "" {
		t.Fatalf("assinatura no cartão deveria nascer ativa: %+v", cartao)
	}
	if cartao.Pagamento.Status != pagamento.StatusPago || cartao.Pagamento.ValorCentavos != 19990 {
		t.Fatalf("pagamento no cartão deveria ser aprovado na hora: %+v", cartao.Pagamento)
	}
	var gatewayIDBanco string
	if err := pool.QueryRow(ctx, `SELECT gateway_id FROM assinaturas WHERE id = $1`, cartao.Assinatura.ID).Scan(&gatewayIDBanco); err != nil || gatewayIDBanco != cartao.Assinatura.GatewayID {
		t.Fatalf("gateway_id da assinatura no banco = %q, quer %q (err=%v)", gatewayIDBanco, cartao.Assinatura.GatewayID, err)
	}
	var formaBanco string
	if err := pool.QueryRow(ctx, `SELECT payload->>'forma_pagamento' FROM pagamentos WHERE id = $1`, cartao.Pagamento.ID).Scan(&formaBanco); err != nil || formaBanco != "cartao" {
		t.Fatalf("forma de pagamento no banco = %q, quer cartao (err=%v)", formaBanco, err)
	}

	// Publica o agente 2; outro usuário não pode cancelar a assinatura.
	c.exigir(http.MethodPost, "/v1/agentes/"+agente2+"/publicar", nil, token1, http.StatusOK)
	exigirErroEm(t, http.MethodPost, "/v1/assinaturas/"+cartao.Assinatura.ID+"/cancelar", nil, token2, c, http.StatusNotFound, "assinatura_nao_encontrada")
	exigirErroEm(t, http.MethodPost, "/v1/assinaturas/"+criada.Assinatura.ID+"/cancelar", nil, token2, c, http.StatusNotFound, "assinatura_nao_encontrada")
	exigirErroEm(t, http.MethodPost, "/v1/assinaturas/11111111-1111-4111-8111-111111111111/cancelar", nil, token1, c, http.StatusNotFound, "assinatura_nao_encontrada")

	cancelada := decodificar[assinatura.Assinatura](t, c.exigir(http.MethodPost, "/v1/assinaturas/"+cartao.Assinatura.ID+"/cancelar", nil, token1, http.StatusOK))
	if cancelada.Status != assinatura.StatusCancelada {
		t.Fatalf("assinatura deveria estar cancelada: %+v", cancelada)
	}
	canceladasGateway := efi.canceladasCopia()
	if len(canceladasGateway) != 1 || canceladasGateway[0] != cartao.Assinatura.GatewayID {
		t.Fatalf("cancelamento no gateway inesperado: %v (esperado %q)", canceladasGateway, cartao.Assinatura.GatewayID)
	}
	var statusAgente2 string
	if err := pool.QueryRow(ctx, `SELECT status FROM agentes WHERE id = $1`, agente2).Scan(&statusAgente2); err != nil || statusAgente2 != agente.StatusSuspenso {
		t.Fatalf("agente 2 deveria estar suspenso após cancelar: %q / %v", statusAgente2, err)
	}
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente2+"/publicar", nil, token1, c, http.StatusPaymentRequired, "assinatura_inativa")
	status, corpo = conversarWidget(agente2)
	exigirErro(t, status, corpo, http.StatusForbidden, "agente_nao_publicado")
	exigirErroEm(t, http.MethodPost, "/v1/assinaturas/"+cartao.Assinatura.ID+"/cancelar", nil, token1, c, http.StatusConflict, "assinatura_nao_cancelavel")

	// ---------------------------------------------------------------------
	// 4) Manutenção do worker: expiração com suspensão e renovação PIX com regularização.
	// ---------------------------------------------------------------------
	if _, err := pool.Exec(ctx, `UPDATE assinaturas SET fim_em = now() - interval '1 hour' WHERE id = $1`, criada.Assinatura.ID); err != nil {
		t.Fatalf("vencer assinatura: %v", err)
	}
	relatorio, err := assinaturaSvc.Manutencao(ctx)
	if err != nil {
		t.Fatalf("Manutencao: %v", err)
	}
	if relatorio.Expiradas != 1 || relatorio.RenovacoesCriadas != 0 {
		t.Fatalf("relatório de manutenção inesperado: %+v", relatorio)
	}
	if vencida := consultarAssinatura(token1, agente1); vencida.Status != assinatura.StatusExpirada {
		t.Fatalf("assinatura deveria estar expirada: %+v", vencida)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM agentes WHERE id = $1`, agente1).Scan(&statusAgente2); err != nil || statusAgente2 != agente.StatusSuspenso {
		t.Fatalf("agente 1 deveria estar suspenso após expirar: %q / %v", statusAgente2, err)
	}
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agente1+"/publicar", nil, token1, c, http.StatusPaymentRequired, "assinatura_inativa")
	status, corpo = conversarWidget(agente1)
	exigirErro(t, status, corpo, http.StatusForbidden, "agente_nao_publicado")

	// Reativa a assinatura (sem republicar manualmente) vencendo em 2 dias: o worker gera a renovação PIX.
	var fimAnterior time.Time
	if err := pool.QueryRow(ctx, `
		UPDATE assinaturas SET status = 'ativa', fim_em = now() + interval '2 days'
		WHERE id = $1 RETURNING fim_em`, criada.Assinatura.ID).Scan(&fimAnterior); err != nil {
		t.Fatalf("preparar renovação: %v", err)
	}
	relatorio, err = assinaturaSvc.Manutencao(ctx)
	if err != nil {
		t.Fatalf("Manutencao (renovação): %v", err)
	}
	if relatorio.Expiradas != 0 || relatorio.RenovacoesCriadas != 1 {
		t.Fatalf("relatório de renovação inesperado: %+v", relatorio)
	}
	renovacao := consultarAssinatura(token1, agente1).PagamentoPendente
	if renovacao == nil || renovacao.Tipo != assinatura.TipoPagamentoRenovacao || renovacao.ValorCentavos != 179880 || renovacao.Status != pagamento.StatusPendente {
		t.Fatalf("renovação pendente inesperada: %+v", renovacao)
	}
	var copiaRenovacao string
	if err := pool.QueryRow(ctx, `SELECT payload->>'copia_e_cola' FROM pagamentos WHERE id = $1`, renovacao.ID).Scan(&copiaRenovacao); err != nil || copiaRenovacao != "000201-pix-"+renovacao.GatewayID {
		t.Fatalf("PIX da renovação no banco inesperado: %q / %v", copiaRenovacao, err)
	}
	// Rodar de novo não duplica a renovação pendente.
	relatorio, err = assinaturaSvc.Manutencao(ctx)
	if err != nil || relatorio.RenovacoesCriadas != 0 {
		t.Fatalf("renovação não deveria duplicar: %+v / %v", relatorio, err)
	}

	efi.marcarPago(renovacao.GatewayID)
	corpoRenovacao := []byte(fmt.Sprintf(`{"pix":[{"txid":%q}]}`, renovacao.GatewayID))
	resultado = decodificar[assinatura.ResultadoWebhook](t, c.exigir(http.MethodPost, "/webhooks/efipay?token="+efiTokenWebhookTeste, json.RawMessage(corpoRenovacao), "", http.StatusOK))
	if resultado.Processados != 1 {
		t.Fatalf("webhook da renovação inesperado: %+v", resultado)
	}
	renovada := consultarAssinatura(token1, agente1)
	if renovada.Status != assinatura.StatusAtiva || renovada.FimEm == nil || renovada.PagamentoPendente != nil {
		t.Fatalf("assinatura não renovada: %+v", renovada)
	}
	if diff := renovada.FimEm.Sub(fimAnterior.AddDate(0, 12, 0)); diff < -time.Minute || diff > time.Minute {
		t.Fatalf("fim_em deveria avançar 12 meses a partir do fim anterior: %v (anterior %v)", renovada.FimEm, fimAnterior)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM agentes WHERE id = $1`, agente1).Scan(&statusAgente2); err != nil || statusAgente2 != agente.StatusPublicado {
		t.Fatalf("pagamento da renovação deveria regularizar o agente 1: %q / %v", statusAgente2, err)
	}
	status, corpo = conversarWidget(agente1)
	if status != http.StatusOK {
		t.Fatalf("widget deveria voltar a atender após a regularização: %d / %s", status, corpo)
	}

	// Assinatura expirada manualmente (status expirada) com agente ainda publicado: widget responde 402.
	if _, err := pool.Exec(ctx, `UPDATE assinaturas SET status = 'expirada' WHERE id = $1`, criada.Assinatura.ID); err != nil {
		t.Fatalf("marcar assinatura expirada: %v", err)
	}
	status, corpo = conversarWidget(agente1)
	exigirErro(t, status, corpo, http.StatusPaymentRequired, "assinatura_inativa")
}

package pagamento

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

var agoraTeste = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

type efiFake struct {
	mu            sync.Mutex
	chamadas      []string
	oauthChamadas int
	pixCobrancas  map[string]map[string]any
	pixPagos      map[string]string // txid -> horario do pagamento
	webhooks      []string
	planos        []map[string]any
	assinaturas   []map[string]any
	canceladas    []string
	notificacoes  map[string][]map[string]any
}

func novoEfiFake() *efiFake {
	return &efiFake{
		pixCobrancas: map[string]map[string]any{},
		pixPagos:     map[string]string{},
		notificacoes: map[string][]map[string]any{},
	}
}

func (f *efiFake) handler(t *testing.T) http.HandlerFunc {
	t.Helper()
	responder := func(w http.ResponseWriter, status int, corpo any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(corpo)
	}
	erroCobrancas := func(w http.ResponseWriter, status int, code any, desc string) {
		responder(w, status, map[string]any{"code": code, "error": "invalid_parameter", "error_description": desc})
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
			if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "client_credentials" {
				responder(w, 400, map[string]any{"error": "invalid_request"})
				return
			}
			f.mu.Lock()
			f.oauthChamadas++
			f.mu.Unlock()
			responder(w, 200, map[string]any{"access_token": "token-oauth", "token_type": "Bearer", "expires_in": 3600})
			return
		}
		if r.Header.Get("Authorization") != "Bearer token-oauth" {
			responder(w, 401, map[string]any{"nome": "naoAutorizado", "mensagem": "token ausente ou invalido", "codigo": 401})
			return
		}
		dados, _ := io.ReadAll(r.Body)
		var corpo map[string]any
		_ = json.Unmarshal(dados, &corpo)

		caminho := r.URL.Path
		switch {
		case r.Method == http.MethodPut && strings.HasPrefix(caminho, "/v2/webhook/"):
			f.mu.Lock()
			f.webhooks = append(f.webhooks, r.URL.Path)
			f.mu.Unlock()
			if chave := strings.TrimPrefix(caminho, "/v2/webhook/"); chave != "chave-pix" {
				responder(w, 400, map[string]any{"nome": "requisicaoInvalida", "mensagem": "chave invalida", "codigo": 400})
				return
			}
			if corpo["webhookUrl"] != "https://api.exemplo.com.br/webhooks/efipay?token=segredo-webhook" {
				responder(w, 400, map[string]any{"nome": "requisicaoInvalida", "mensagem": "webhookUrl invalida", "codigo": 400})
				return
			}
			responder(w, 200, map[string]any{})
		case r.Method == http.MethodPut && strings.HasPrefix(caminho, "/v2/cob/"):
			txid := strings.TrimPrefix(caminho, "/v2/cob/")
			if txid == "txid-erro" {
				responder(w, 400, map[string]any{"nome": "requisicaoInvalida", "mensagem": "txid invalido", "codigo": 400})
				return
			}
			f.mu.Lock()
			f.pixCobrancas[txid] = corpo
			f.mu.Unlock()
			responder(w, 201, map[string]any{
				"txid":          txid,
				"status":        "ATIVA",
				"pixCopiaECola": "000201-pix-" + txid,
				"calendario":    map[string]any{"criacao": "2026-12-28T10:00:00Z", "expiracao": 3600},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(caminho, "/v2/cob/"):
			txid := strings.TrimPrefix(caminho, "/v2/cob/")
			f.mu.Lock()
			horario, pago := f.pixPagos[txid]
			f.mu.Unlock()
			if pago {
				responder(w, 200, map[string]any{
					"txid": txid, "status": "CONCLUIDA",
					"valor": map[string]any{"original": "199.90"},
					"pix":   []map[string]any{{"endToEndId": "E-" + txid, "txid": txid, "valor": "199.90", "horario": horario}},
				})
				return
			}
			responder(w, 200, map[string]any{"txid": txid, "status": "ATIVA", "valor": map[string]any{"original": "199.90"}})
		case r.Method == http.MethodPost && caminho == "/v1/plan":
			if corpo["name"] == "plano-invalido" {
				erroCobrancas(w, 400, 3500034, "Dados inválidos")
				return
			}
			f.mu.Lock()
			id := 1018 + len(f.planos)
			f.planos = append(f.planos, corpo)
			f.mu.Unlock()
			responder(w, 200, map[string]any{"code": 200, "data": map[string]any{"plan_id": id, "name": corpo["name"], "interval": corpo["interval"], "repeats": corpo["repeats"]}})
		case r.Method == http.MethodPost && strings.HasPrefix(caminho, "/v1/plan/") && strings.HasSuffix(caminho, "/subscription/one-step"):
			f.mu.Lock()
			f.assinaturas = append(f.assinaturas, corpo)
			f.mu.Unlock()
			if corpo["metadata"] != nil {
				if meta, ok := corpo["metadata"].(map[string]any); ok && meta["custom_id"] == "falhar" {
					erroCobrancas(w, 400, 3500034, "Dados do pagador inválidos")
					return
				}
			}
			token := ""
			if pagamentoBloco, ok := corpo["payment"].(map[string]any); ok {
				if cartao, ok := pagamentoBloco["credit_card"].(map[string]any); ok {
					token, _ = cartao["payment_token"].(string)
				}
			}
			if token == "tok-recusado" {
				responder(w, 200, map[string]any{"code": 200, "data": map[string]any{
					"subscription_id": 10020, "status": "new",
					"charge": map[string]any{"id": 1000021, "status": "unpaid", "parcel": 1, "total": 19990},
				}})
				return
			}
			responder(w, 200, map[string]any{"code": 200, "data": map[string]any{
				"subscription_id": 10019, "status": "active",
				"charge": map[string]any{"id": 1000020, "status": "approved", "parcel": 1, "total": 19990},
			}})
		case r.Method == http.MethodPut && strings.HasPrefix(caminho, "/v1/subscription/") && strings.HasSuffix(caminho, "/cancel"):
			id := strings.TrimSuffix(strings.TrimPrefix(caminho, "/v1/subscription/"), "/cancel")
			f.mu.Lock()
			f.canceladas = append(f.canceladas, id)
			f.mu.Unlock()
			responder(w, 200, map[string]any{"code": 200, "data": map[string]any{"subscription_id": id, "status": "canceled"}})
		case r.Method == http.MethodGet && strings.HasPrefix(caminho, "/v1/notification/"):
			token := strings.TrimPrefix(caminho, "/v1/notification/")
			f.mu.Lock()
			eventos, ok := f.notificacoes[token]
			f.mu.Unlock()
			if !ok {
				responder(w, 404, map[string]any{"code": 404, "error": "not_found", "error_description": "notificacao nao encontrada"})
				return
			}
			responder(w, 200, map[string]any{"code": 200, "data": eventos})
		default:
			responder(w, 404, map[string]any{"nome": "naoEncontrado", "mensagem": "rota desconhecida", "codigo": 404})
		}
	}
}

func novoClienteTeste(t *testing.T, fake *efiFake) (*ClienteEfi, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(fake.handler(t))
	t.Cleanup(srv.Close)
	cliente, err := NovoEfi(OpcoesEfi{
		ClientID:     "client-1",
		ClientSecret: "segredo-1",
		Ambiente:     "homologacao",
		CobrancasURL: srv.URL,
		PixURL:       srv.URL,
		PixChave:     "chave-pix",
		WebhookURL:   "https://api.exemplo.com.br/webhooks/efipay?token=segredo-webhook",
		HTTPClient:   srv.Client(),
		Agora:        func() time.Time { return agoraTeste },
	})
	if err != nil {
		t.Fatalf("NovoEfi: %v", err)
	}
	return cliente, srv
}

func TestEfiPix(t *testing.T) {
	fake := novoEfiFake()
	cliente, _ := novoClienteTeste(t, fake)
	ctx := context.Background()

	criada, err := cliente.CriarCobrancaPix(ctx, CobrancaPix{TxID: "txid-1", ValorCentavos: 19990, Descricao: "TheWorldBusiness - plano mensal"})
	if err != nil {
		t.Fatalf("CriarCobrancaPix: %v", err)
	}
	if criada.TxID != "txid-1" || criada.Status != "ATIVA" || criada.CopiaECola != "000201-pix-txid-1" {
		t.Fatalf("cobrança criada inesperada: %+v", criada)
	}
	if criada.ExpiraEm == nil || !criada.ExpiraEm.Equal(agoraTeste.Add(time.Hour)) {
		t.Fatalf("expiração inesperada: %v", criada.ExpiraEm)
	}
	corpo := fake.pixCobrancas["txid-1"]
	valor, _ := corpo["valor"].(map[string]any)
	calendario, _ := corpo["calendario"].(map[string]any)
	if valor["original"] != "199.90" || corpo["chave"] != "chave-pix" || corpo["solicitacaoPagador"] != "TheWorldBusiness - plano mensal" {
		t.Fatalf("corpo da cobrança PIX inesperado: %v", corpo)
	}
	if calendario["expiracao"] != float64(3600) {
		t.Fatalf("expiração da cobrança inesperada: %v", calendario)
	}

	// Segunda cobrança reutiliza o token OAuth e não recadastra o webhook.
	if _, err := cliente.CriarCobrancaPix(ctx, CobrancaPix{TxID: "txid-2", ValorCentavos: 179880, Descricao: strings.Repeat("á", 200)}); err != nil {
		t.Fatalf("segunda cobrança PIX: %v", err)
	}
	if len(fake.webhooks) != 1 {
		t.Fatalf("webhook PIX deveria ser cadastrado uma vez; veio %v", fake.webhooks)
	}
	if fake.oauthChamadas != 1 {
		t.Fatalf("token OAuth deveria ser reutilizado; chamadas = %d", fake.oauthChamadas)
	}
	valor2, _ := fake.pixCobrancas["txid-2"]["valor"].(map[string]any)
	if valor2["original"] != "1798.80" {
		t.Fatalf("valor da segunda cobrança inesperado: %v", valor2)
	}
	if desc, _ := fake.pixCobrancas["txid-2"]["solicitacaoPagador"].(string); len([]rune(desc)) != 140 {
		t.Fatalf("descrição deveria ser truncada em 140 caracteres; veio %d", len([]rune(desc)))
	}

	status, err := cliente.ConsultarCobrancaPix(ctx, "txid-1")
	if err != nil {
		t.Fatalf("ConsultarCobrancaPix (pendente): %v", err)
	}
	if status.Pago || status.Status != "ATIVA" || status.ValorCentavos != 19990 {
		t.Fatalf("status pendente inesperado: %+v", status)
	}
	fake.mu.Lock()
	fake.pixPagos["txid-1"] = "2026-12-28T10:05:00Z"
	fake.mu.Unlock()
	status, err = cliente.ConsultarCobrancaPix(ctx, "txid-1")
	if err != nil {
		t.Fatalf("ConsultarCobrancaPix (pago): %v", err)
	}
	if !status.Pago || status.Status != "CONCLUIDA" || status.PagoEm == nil || !status.PagoEm.Equal(time.Date(2026, 12, 28, 10, 5, 0, 0, time.UTC)) {
		t.Fatalf("status pago inesperado: %+v", status)
	}

	_, err = cliente.CriarCobrancaPix(ctx, CobrancaPix{TxID: "txid-erro", ValorCentavos: 100})
	var erroAPI *ErroAPI
	if !errors.As(err, &erroAPI) || erroAPI.Status != 400 || erroAPI.Codigo != "400" || !strings.Contains(erroAPI.Mensagem, "txid invalido") {
		t.Fatalf("erro da API Pix inesperado: %v", err)
	}
	if _, err := cliente.CriarCobrancaPix(ctx, CobrancaPix{TxID: ""}); err == nil {
		t.Fatal("txid vazio deveria falhar")
	}
}

func TestEfiAssinaturaCartao(t *testing.T) {
	fake := novoEfiFake()
	cliente, _ := novoClienteTeste(t, fake)
	ctx := context.Background()

	entrada := AssinaturaCartao{
		Nome:           "TheWorldBusiness mensal",
		ValorCentavos:  19990,
		IntervaloMeses: 1,
		Repeticoes:     120,
		CustomID:       "assinatura-local-1",
		Cartao: CartaoTokenizado{
			PaymentToken: "tok-aprovado",
			Cliente: Cliente{
				Nome: "Ana Souza", CPF: "123.456.789-09", Email: "ana@exemplo.com",
				Telefone: "(11) 99999-0000", Nascimento: "1990-05-20",
			},
			Endereco: Endereco{Rua: "Av. Paulista", Numero: "1000", Bairro: "Bela Vista", CEP: "01310-100", Cidade: "São Paulo", Estado: "sp"},
		},
	}
	criada, err := cliente.CriarAssinaturaCartao(ctx, entrada)
	if err != nil {
		t.Fatalf("CriarAssinaturaCartao: %v", err)
	}
	if criada.PlanoID != "1018" || criada.AssinaturaID != "10019" || criada.CobrancaID != "1000020" || !criada.Pago || criada.Status != "active" {
		t.Fatalf("assinatura criada inesperada: %+v", criada)
	}
	if len(fake.planos) != 1 {
		t.Fatalf("um plano deveria ter sido criado; veio %d", len(fake.planos))
	}
	plano := fake.planos[0]
	if plano["name"] != "TheWorldBusiness mensal" || plano["interval"] != float64(1) || plano["repeats"] != float64(120) {
		t.Fatalf("corpo do plano inesperado: %v", plano)
	}

	corpo := fake.assinaturas[0]
	itens, _ := corpo["items"].([]any)
	item, _ := itens[0].(map[string]any)
	if item["name"] != "TheWorldBusiness mensal" || item["value"] != float64(19990) || item["amount"] != float64(1) {
		t.Fatalf("itens da assinatura inesperados: %v", corpo["items"])
	}
	meta, _ := corpo["metadata"].(map[string]any)
	if meta["custom_id"] != "assinatura-local-1" || meta["notification_url"] != "https://api.exemplo.com.br/webhooks/efipay?token=segredo-webhook" {
		t.Fatalf("metadata inesperada: %v", meta)
	}
	pagamentoBloco, _ := corpo["payment"].(map[string]any)
	cartao, _ := pagamentoBloco["credit_card"].(map[string]any)
	if cartao["payment_token"] != "tok-aprovado" {
		t.Fatalf("payment_token não enviado: %v", cartao)
	}
	clienteEnviado, _ := cartao["customer"].(map[string]any)
	if clienteEnviado["name"] != "Ana Souza" || clienteEnviado["cpf"] != "12345678909" || clienteEnviado["email"] != "ana@exemplo.com" ||
		clienteEnviado["phone_number"] != "11999990000" || clienteEnviado["birth"] != "1990-05-20" {
		t.Fatalf("customer inesperado: %v", clienteEnviado)
	}
	endereco, _ := cartao["billing_address"].(map[string]any)
	if endereco["street"] != "Av. Paulista" || endereco["zipcode"] != "01310100" || endereco["state"] != "SP" {
		t.Fatalf("billing_address inesperado: %v", endereco)
	}

	// Segundo cartão com os mesmos parâmetros de plano reutiliza o plano criado.
	entrada.Cartao.PaymentToken = "tok-recusado"
	recusada, err := cliente.CriarAssinaturaCartao(ctx, entrada)
	if err != nil {
		t.Fatalf("CriarAssinaturaCartao (recusado): %v", err)
	}
	if recusada.Pago || recusada.Status != "new" || recusada.AssinaturaID != "10020" || recusada.CobrancaID != "1000021" {
		t.Fatalf("assinatura recusada inesperada: %+v", recusada)
	}
	if len(fake.planos) != 1 {
		t.Fatalf("plano deveria ser reutilizado; planos = %d", len(fake.planos))
	}

	// Plano anual tem outro intervalo/repetições: cria um novo plano.
	anual := entrada
	anual.Nome = "TheWorldBusiness anual"
	anual.ValorCentavos = 179880
	anual.IntervaloMeses = 12
	anual.Repeticoes = 10
	anual.Cartao.PaymentToken = "tok-aprovado"
	anual.Cartao.Endereco = Endereco{}
	criadaAnual, err := cliente.CriarAssinaturaCartao(ctx, anual)
	if err != nil {
		t.Fatalf("CriarAssinaturaCartao (anual): %v", err)
	}
	if criadaAnual.PlanoID != "1019" || len(fake.planos) != 2 {
		t.Fatalf("plano anual deveria ser criado à parte: %+v (planos=%d)", criadaAnual, len(fake.planos))
	}
	if _, temEndereco := fake.assinaturas[2]["payment"].(map[string]any)["credit_card"].(map[string]any)["billing_address"]; temEndereco {
		t.Fatal("billing_address não deveria ser enviado quando o endereço está vazio")
	}

	// Erro de negócio da API Cobranças.
	entrada.Cartao.PaymentToken = "tok-aprovado"
	entrada.CustomID = "falhar"
	_, err = cliente.CriarAssinaturaCartao(ctx, entrada)
	var erroAPI *ErroAPI
	if !errors.As(err, &erroAPI) || erroAPI.Status != 400 || erroAPI.Codigo != "3500034" || !strings.Contains(erroAPI.Mensagem, "Dados do pagador inválidos") {
		t.Fatalf("erro da API Cobranças inesperado: %v", err)
	}
	entrada.CustomID = "assinatura-local-1"

	if err := cliente.CancelarAssinaturaCartao(ctx, "10019"); err != nil {
		t.Fatalf("CancelarAssinaturaCartao: %v", err)
	}
	if len(fake.canceladas) != 1 || fake.canceladas[0] != "10019" {
		t.Fatalf("cancelamentos inesperados: %v", fake.canceladas)
	}
	if err := cliente.CancelarAssinaturaCartao(ctx, ""); err != nil {
		t.Fatalf("cancelar com id vazio deveria ser no-op: %v", err)
	}
	if _, err := cliente.CriarAssinaturaCartao(ctx, AssinaturaCartao{}); err == nil {
		t.Fatal("assinatura sem payment_token deveria falhar")
	}
}

func TestEfiNotificacaoErros(t *testing.T) {
	fake := novoEfiFake()
	fake.notificacoes["tok-notif"] = []map[string]any{
		{"type": "subscription_charge", "identifiers": map[string]any{"charge_id": 1000020, "subscription_id": 10019}, "status": map[string]any{"current": "paid", "previous": "unpaid"}},
		{"type": "subscription", "identifiers": map[string]any{"subscription_id": 10019}, "status": map[string]any{"current": "active", "previous": "new"}},
		{"type": "charge", "identifiers": map[string]any{"charge_id": "24342333", "subscription_id": nil}, "status": map[string]any{"current": "canceled"}},
	}
	cliente, _ := novoClienteTeste(t, fake)
	ctx := context.Background()

	notificacao, err := cliente.ConsultarNotificacao(ctx, "tok-notif")
	if err != nil {
		t.Fatalf("ConsultarNotificacao: %v", err)
	}
	if len(notificacao.Eventos) != 3 {
		t.Fatalf("esperava 3 eventos, veio %+v", notificacao.Eventos)
	}
	if notificacao.Eventos[0] != (EventoNotificacao{Tipo: "subscription_charge", CobrancaID: "1000020", AssinaturaID: "10019", Status: "paid"}) {
		t.Errorf("evento 0 inesperado: %+v", notificacao.Eventos[0])
	}
	if notificacao.Eventos[1] != (EventoNotificacao{Tipo: "subscription", CobrancaID: "", AssinaturaID: "10019", Status: "active"}) {
		t.Errorf("evento 1 inesperado: %+v", notificacao.Eventos[1])
	}
	if notificacao.Eventos[2] != (EventoNotificacao{Tipo: "charge", CobrancaID: "24342333", AssinaturaID: "", Status: "canceled"}) {
		t.Errorf("evento 2 inesperado: %+v", notificacao.Eventos[2])
	}

	_, err = cliente.ConsultarNotificacao(ctx, "tok-desconhecido")
	var erroAPI *ErroAPI
	if !errors.As(err, &erroAPI) || erroAPI.Status != 404 || erroAPI.Mensagem != "notificacao nao encontrada" {
		t.Fatalf("erro de notificação inesperado: %v", err)
	}
	if _, err := cliente.ConsultarNotificacao(ctx, ""); err == nil {
		t.Fatal("notificação sem token deveria falhar")
	}
}

func TestNovoEfiConfiguracao(t *testing.T) {
	homolog, err := NovoEfi(OpcoesEfi{ClientID: "a", ClientSecret: "b"})
	if err != nil {
		t.Fatalf("NovoEfi: %v", err)
	}
	if !homolog.Configurado() || homolog.pixURL != efiPixHomolog || homolog.cobrancasURL != efiCobrancasHomolog {
		t.Fatalf("URLs de homologação inesperadas: %q %q", homolog.pixURL, homolog.cobrancasURL)
	}
	producao, err := NovoEfi(OpcoesEfi{ClientID: "a", ClientSecret: "b", Ambiente: "producao"})
	if err != nil {
		t.Fatalf("NovoEfi produção: %v", err)
	}
	if producao.pixURL != efiPixProducao || producao.cobrancasURL != efiCobrancasProducao {
		t.Fatalf("URLs de produção inesperadas: %q %q", producao.pixURL, producao.cobrancasURL)
	}
	if _, err := NovoEfi(OpcoesEfi{CertPEM: "so-cert.pem"}); err == nil {
		t.Fatal("certificado sem chave deveria falhar")
	}
	if _, err := NovoEfi(OpcoesEfi{CertPEM: "nao-existe.pem", KeyPEM: "nao-existe.key"}); err == nil {
		t.Fatal("certificado inexistente deveria falhar")
	}

	vazio, err := NovoEfi(OpcoesEfi{})
	if err != nil {
		t.Fatalf("NovoEfi vazio: %v", err)
	}
	if vazio.Configurado() {
		t.Fatal("cliente sem credenciais não deveria estar configurado")
	}
	if _, err := vazio.CriarCobrancaPix(context.Background(), CobrancaPix{TxID: "x"}); !errors.Is(err, ErrNaoConfigurado) {
		t.Fatalf("esperava ErrNaoConfigurado, veio %v", err)
	}
	if _, err := vazio.ConsultarCobrancaPix(context.Background(), "x"); !errors.Is(err, ErrNaoConfigurado) {
		t.Fatalf("esperava ErrNaoConfigurado, veio %v", err)
	}
	if _, err := vazio.CriarAssinaturaCartao(context.Background(), AssinaturaCartao{}); !errors.Is(err, ErrNaoConfigurado) {
		t.Fatalf("esperava ErrNaoConfigurado, veio %v", err)
	}
	if _, err := vazio.ConsultarNotificacao(context.Background(), "x"); !errors.Is(err, ErrNaoConfigurado) {
		t.Fatalf("esperava ErrNaoConfigurado, veio %v", err)
	}
}

func TestCobrancaComWebhookDesligado(t *testing.T) {
	fake := novoEfiFake()
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()
	cliente, err := NovoEfi(OpcoesEfi{
		ClientID: "client-1", ClientSecret: "segredo-1",
		CobrancasURL: srv.URL, PixURL: srv.URL, HTTPClient: srv.Client(),
		Agora: func() time.Time { return agoraTeste },
	})
	if err != nil {
		t.Fatalf("NovoEfi: %v", err)
	}
	criada, err := cliente.CriarCobrancaPix(context.Background(), CobrancaPix{TxID: "txid-sem-chave", ValorCentavos: 100})
	if err != nil {
		t.Fatalf("CriarCobrancaPix sem chave/webhook: %v", err)
	}
	if criada.CopiaECola == "" || len(fake.webhooks) != 0 {
		t.Fatalf("sem webhook configurado não deveria cadastrar webhook; criada=%+v webhooks=%v", criada, fake.webhooks)
	}
	if _, temChave := fake.pixCobrancas["txid-sem-chave"]["chave"]; temChave {
		t.Fatal("chave PIX vazia não deveria ser enviada")
	}
}

func TestInterpretarWebhook(t *testing.T) {
	casos := []struct {
		nome  string
		corpo string
		form  url.Values
		quer  Webhook
	}{
		{"form notification", "notification=abc-123", url.Values{"notification": {"abc-123"}}, Webhook{Notificacao: "abc-123"}},
		{"json notification", `{"notification":"  tok-1  "}`, nil, Webhook{Notificacao: "tok-1"}},
		{"pix", `{"pix":[{"txid":"t1","valor":"199.90"},{"txid":"t1"},{"txid":"t2"}]}`, nil, Webhook{TxIDs: []string{"t1", "t2"}}},
		{"form vazio usa json", `{"notification":"tok-2"}`, url.Values{}, Webhook{Notificacao: "tok-2"}},
	}
	for _, caso := range casos {
		obtido, err := InterpretarWebhook([]byte(caso.corpo), caso.form)
		if err != nil {
			t.Errorf("%s: erro inesperado: %v", caso.nome, err)
			continue
		}
		if obtido.Notificacao != caso.quer.Notificacao || strings.Join(obtido.TxIDs, ",") != strings.Join(caso.quer.TxIDs, ",") {
			t.Errorf("%s: obtido %+v, quer %+v", caso.nome, obtido, caso.quer)
		}
	}
	invalidos := []struct {
		corpo string
		form  url.Values
	}{
		{"", nil},
		{"nao e json", nil},
		{`{}`, nil},
		{`{"pix":[]}`, nil},
		{`{"pix":[{"txid":""}]}`, nil},
		{`{"notification":""}`, nil},
		{`{"pix":"x"}`, nil},
	}
	for _, invalido := range invalidos {
		if _, err := InterpretarWebhook([]byte(invalido.corpo), invalido.form); !errors.Is(err, ErrPayloadInvalido) {
			t.Errorf("payload %q deveria ser inválido: %v", invalido.corpo, err)
		}
	}
}

func TestValoresMonetarios(t *testing.T) {
	reais := map[int64]string{0: "0.00", 5: "0.05", 19990: "199.90", 179880: "1798.80", 100000: "1000.00"}
	for centavos, esperado := range reais {
		if obtido := formatarReais(centavos); obtido != esperado {
			t.Errorf("formatarReais(%d) = %q, quer %q", centavos, obtido, esperado)
		}
		if obtido := reaisParaCentavos(esperado); obtido != centavos {
			t.Errorf("reaisParaCentavos(%q) = %d, quer %d", esperado, obtido, centavos)
		}
	}
	if reaisParaCentavos("") != 0 || reaisParaCentavos("abc") != 0 || reaisParaCentavos("12.5") != 1250 || reaisParaCentavos("12.345") != 1234 {
		t.Errorf("conversões de borda inesperadas: %d %d %d %d", reaisParaCentavos(""), reaisParaCentavos("abc"), reaisParaCentavos("12.5"), reaisParaCentavos("12.345"))
	}
	if formatarReais(-10) != "0.00" {
		t.Errorf("valor negativo deveria virar 0.00: %q", formatarReais(-10))
	}
	if soDigitos("(11) 99999-0000 / 123.456.789-09") != "1199999000012345678909" {
		t.Errorf("soDigitos inesperado: %q", soDigitos("(11) 99999-0000 / 123.456.789-09"))
	}
}

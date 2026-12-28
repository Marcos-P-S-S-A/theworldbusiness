package canais

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/config"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/meta"
)

const chaveTeste = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func erroApp(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var erro *apperr.Error
	if !errors.As(err, &erro) {
		t.Fatalf("esperava *apperr.Error, veio %T (%v)", err, err)
	}
	return erro
}

type repoFake struct {
	itens    []Canal
	conflito bool
}

func (r *repoFake) ListarPorAgente(_ context.Context, agenteID string) ([]Canal, error) {
	lista := make([]Canal, 0)
	for _, c := range r.itens {
		if c.AgenteID == agenteID {
			lista = append(lista, c)
		}
	}
	return lista, nil
}

func (r *repoFake) BuscarPorID(_ context.Context, id string) (*Canal, error) {
	for i := range r.itens {
		if r.itens[i].ID == id {
			copia := r.itens[i]
			return &copia, nil
		}
	}
	return nil, ErrNaoEncontrado
}

func (r *repoFake) BuscarPorExterno(_ context.Context, tipo, identificador string) (*Canal, error) {
	for i := range r.itens {
		if r.itens[i].Tipo == tipo && r.itens[i].IdentificadorExterno == identificador && identificador != "" {
			copia := r.itens[i]
			return &copia, nil
		}
	}
	return nil, ErrNaoEncontrado
}

func (r *repoFake) Conectar(_ context.Context, agenteID string, lista []Canal) error {
	if r.conflito {
		return ErrCanalEmUso
	}
	for _, novo := range lista {
		achou := false
		for i := range r.itens {
			if r.itens[i].Tipo == novo.Tipo && r.itens[i].IdentificadorExterno == novo.IdentificadorExterno {
				if r.itens[i].AgenteID != agenteID {
					return ErrCanalEmUso
				}
				r.itens[i].Status = novo.Status
				r.itens[i].CredenciaisCifradas = novo.CredenciaisCifradas
				achou = true
				break
			}
		}
		if !achou {
			novo.AgenteID = agenteID
			r.itens = append(r.itens, novo)
		}
	}
	return nil
}

func (r *repoFake) Excluir(_ context.Context, id string) error {
	for i := range r.itens {
		if r.itens[i].ID == id {
			r.itens = append(r.itens[:i], r.itens[i+1:]...)
			return nil
		}
	}
	return ErrNaoEncontrado
}

type eventosFake struct {
	itens       map[string][]byte // chave -> payload
	ids         map[string]string // id -> chave
	processados map[string]bool   // chave
	sequencia   int
}

func novoEventosFake() *eventosFake {
	return &eventosFake{itens: map[string][]byte{}, ids: map[string]string{}, processados: map[string]bool{}}
}

func (e *eventosFake) RegistrarEvento(_ context.Context, origem, chave string, payload []byte) (string, bool, error) {
	composta := origem + "|" + chave
	if _, ok := e.itens[composta]; ok {
		return "", false, nil
	}
	e.sequencia++
	id := "ev-" + string(rune('0'+e.sequencia))
	e.itens[composta] = append([]byte{}, payload...)
	e.ids[id] = composta
	return id, true, nil
}

func (e *eventosFake) MarcarProcessado(_ context.Context, id string) error {
	if chave, ok := e.ids[id]; ok {
		e.processados[chave] = true
	}
	return nil
}

func (e *eventosFake) RemoverEvento(_ context.Context, id string) error {
	if chave, ok := e.ids[id]; ok {
		delete(e.itens, chave)
		delete(e.ids, id)
	}
	return nil
}

type agentesFake struct {
	agentes map[string]*agente.Agente
	donos   map[string]string
}

func (f *agentesFake) Obter(_ context.Context, usuarioID, agenteID string) (*agente.Agente, error) {
	a, ok := f.agentes[agenteID]
	if !ok || f.donos[agenteID] != usuarioID {
		return nil, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
	}
	copia := *a
	return &copia, nil
}

func (f *agentesFake) ObterPorID(_ context.Context, agenteID string) (*agente.Agente, error) {
	a, ok := f.agentes[agenteID]
	if !ok {
		return nil, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
	}
	copia := *a
	return &copia, nil
}

type assinaturasFake struct {
	ativas map[string]bool
}

func (f assinaturasFake) TemAtiva(_ context.Context, agenteID string) (bool, error) {
	return f.ativas[agenteID], nil
}

func TestCifra(t *testing.T) {
	cifra, err := NovaCifra(chaveTeste)
	if err != nil {
		t.Fatalf("NovaCifra: %v", err)
	}
	texto := []byte(`{"token":"token-secreto"}`)
	a, err := cifra.Cifrar(texto)
	if err != nil {
		t.Fatalf("Cifrar: %v", err)
	}
	b, err := cifra.Cifrar(texto)
	if err != nil {
		t.Fatalf("Cifrar 2: %v", err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("duas cifragens do mesmo texto não podem ser iguais (nonce aleatório)")
	}
	if bytes.Contains(a, []byte("token-secreto")) {
		t.Fatal("texto cifrado não pode conter o texto puro")
	}
	aberto, err := cifra.Decifrar(a)
	if err != nil || !bytes.Equal(aberto, texto) {
		t.Fatalf("Decifrar = %q, %v", aberto, err)
	}

	outra, err := NovaCifra(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("NovaCifra outra: %v", err)
	}
	if _, err := outra.Decifrar(a); err == nil {
		t.Fatal("chave diferente deveria falhar ao decifrar")
	}
	adulterado := append([]byte{}, a...)
	adulterado[len(adulterado)-1] ^= 0xff
	if _, err := cifra.Decifrar(adulterado); err == nil {
		t.Fatal("texto adulterado deveria falhar ao decifrar")
	}
	if _, err := cifra.Decifrar([]byte{1, 2}); err == nil {
		t.Fatal("texto curto deveria falhar ao decifrar")
	}

	material := bytes.Repeat([]byte{7}, 32)
	for _, chave := range []string{
		hex.EncodeToString(material),
		base64.StdEncoding.EncodeToString(material),
		base64.RawURLEncoding.EncodeToString(material),
		string(material),
	} {
		if _, err := NovaCifra(chave); err != nil {
			t.Errorf("chave %q deveria ser aceita: %v", chave, err)
		}
	}
	for _, invalida := range []string{"", "curta", strings.Repeat("z", 64), base64.StdEncoding.EncodeToString([]byte("curto"))} {
		if _, err := NovaCifra(invalida); err == nil {
			t.Errorf("chave %q deveria ser recusada", invalida)
		}
	}
}

func TestChaveCifraDesenvolvimentoAceita(t *testing.T) {
	if _, err := NovaCifra(config.ChaveCifraDesenvolvimento); err != nil {
		t.Fatalf("chave fixa de desenvolvimento deveria ser aceita por NovaCifra: %v", err)
	}
}

func TestEstadoOAuth(t *testing.T) {
	material, err := interpretarChave(chaveTeste)
	if err != nil {
		t.Fatalf("interpretarChave: %v", err)
	}
	estado := NovoEstado(material)
	agora := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	state, err := estado.Gerar("usuario-1", "agente-1", agora)
	if err != nil {
		t.Fatalf("Gerar: %v", err)
	}
	primeiro, _ := estado.Gerar("usuario-1", "agente-1", agora)
	if state == primeiro {
		t.Fatal("states gerados não devem se repetir (nonce)")
	}
	usuario, agenteID, err := estado.Validar(state, agora.Add(time.Minute))
	if err != nil || usuario != "usuario-1" || agenteID != "agente-1" {
		t.Fatalf("Validar = %q, %q, %v", usuario, agenteID, err)
	}
	if _, _, err := estado.Validar(state, agora.Add(ValidadeEstado+time.Second)); !errors.Is(err, ErrEstadoInvalido) {
		t.Fatalf("state expirado deveria ser inválido: %v", err)
	}

	partes := strings.Split(state, ".")
	adulterado := partes[0] + "x." + partes[1]
	if _, _, err := estado.Validar(adulterado, agora); !errors.Is(err, ErrEstadoInvalido) {
		t.Fatalf("payload adulterado deveria ser inválido: %v", err)
	}
	outroEstado := NovoEstado([]byte("outra-chave"))
	if _, _, err := outroEstado.Validar(state, agora); !errors.Is(err, ErrEstadoInvalido) {
		t.Fatalf("state de outra chave deveria ser inválido: %v", err)
	}
	for _, invalido := range []string{"", "abc", "a.b.c", ".", "x.y"} {
		if _, _, err := estado.Validar(invalido, agora); !errors.Is(err, ErrEstadoInvalido) {
			t.Errorf("state %q deveria ser inválido: %v", invalido, err)
		}
	}
}

func novoClienteMeta(urlBase, appID, appSecret string) *meta.Client {
	return meta.Novo(meta.Opcoes{
		AppID:     appID,
		AppSecret: appSecret,
		Versao:    "v21.0",
		GraphURL:  urlBase,
		OAuthURL:  urlBase,
	})
}

func TestIniciarMeta(t *testing.T) {
	agora := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	agentes := &agentesFake{
		agentes: map[string]*agente.Agente{"agente-1": {ID: "agente-1", Status: agente.StatusPublicado}},
		donos:   map[string]string{"agente-1": "usuario-1"},
	}
	assinaturas := assinaturasFake{ativas: map[string]bool{"agente-1": true}}
	novo := func(cliente *meta.Client, assin checarAssinatura) *Service {
		t.Helper()
		svc, err := Novo(Dependencias{
			Repo:        &repoFake{},
			Agentes:     agentes,
			Assinaturas: assin,
			Meta:        cliente,
			ChaveCifra:  chaveTeste,
			RedirectURI: "https://api.exemplo.com.br/v1/canais/meta/callback",
			Agora:       func() time.Time { return agora },
		})
		if err != nil {
			t.Fatalf("Novo: %v", err)
		}
		return svc
	}
	svc := novo(novoClienteMeta("https://oauth.exemplo.com.br", "app-1", "segredo"), assinaturas)
	ctx := context.Background()

	bruta, err := svc.IniciarMeta(ctx, "usuario-1", "agente-1")
	if err != nil {
		t.Fatalf("IniciarMeta: %v", err)
	}
	u, err := url.Parse(bruta)
	if err != nil {
		t.Fatalf("url inválida: %v", err)
	}
	if u.Scheme+"://"+u.Host+u.Path != "https://oauth.exemplo.com.br/v21.0/dialog/oauth" {
		t.Fatalf("base da URL inesperada: %s", bruta)
	}
	q := u.Query()
	if q.Get("client_id") != "app-1" || q.Get("redirect_uri") != "https://api.exemplo.com.br/v1/canais/meta/callback" || q.Get("response_type") != "code" {
		t.Fatalf("parâmetros inesperados: %v", q)
	}
	usuario, agenteID, err := svc.estado.Validar(q.Get("state"), agora)
	if err != nil || usuario != "usuario-1" || agenteID != "agente-1" {
		t.Fatalf("state da URL inválido: %q %q %v", usuario, agenteID, err)
	}

	erro := erroApp(t, func() error { _, err := svc.IniciarMeta(ctx, "usuario-2", "agente-1"); return err }())
	if erro.Status != http.StatusNotFound || erro.Codigo != "agente_nao_encontrado" {
		t.Errorf("posse: erro inesperado %+v", erro)
	}

	semAssinatura := novo(novoClienteMeta("https://oauth.exemplo.com.br", "app-1", "segredo"), assinaturasFake{})
	erro = erroApp(t, func() error { _, err := semAssinatura.IniciarMeta(ctx, "usuario-1", "agente-1"); return err }())
	if erro.Status != http.StatusPaymentRequired || erro.Codigo != "assinatura_inativa" {
		t.Errorf("gating: erro inesperado %+v", erro)
	}

	naoConfigurada := novo(meta.Novo(meta.Opcoes{}), assinaturas)
	erro = erroApp(t, func() error { _, err := naoConfigurada.IniciarMeta(ctx, "usuario-1", "agente-1"); return err }())
	if erro.Status != http.StatusServiceUnavailable || erro.Codigo != "meta_nao_configurada" {
		t.Errorf("meta não configurada: erro inesperado %+v", erro)
	}

	if _, err := Novo(Dependencias{Repo: &repoFake{}, Agentes: agentes, ChaveCifra: "invalida"}); err == nil {
		t.Error("chave de cifra inválida deveria falhar em Novo")
	}
	if _, err := Novo(Dependencias{ChaveCifra: chaveTeste}); err == nil {
		t.Error("Novo sem repositório deveria falhar")
	}
}

type checarAssinatura interface {
	TemAtiva(ctx context.Context, agenteID string) (bool, error)
}

func servidorMetaFluxo(t *testing.T, subsInscritos *[]string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		responder := func(status int, corpo any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(corpo)
		}
		switch r.URL.Path {
		case "/v21.0/oauth/access_token":
			q := r.URL.Query()
			if q.Get("client_id") != "app-1" || q.Get("client_secret") != "segredo-app" {
				responder(400, map[string]any{"error": map[string]any{"message": "credenciais invalidas", "code": 101}})
				return
			}
			if q.Get("grant_type") == "fb_exchange_token" {
				if q.Get("fb_exchange_token") != "token-curto" {
					responder(400, map[string]any{"error": map[string]any{"message": "token curto invalido", "code": 102}})
					return
				}
				responder(200, map[string]any{"access_token": "token-longo"})
				return
			}
			if q.Get("code") != "codigo-ok" || q.Get("redirect_uri") != "https://api.exemplo.com.br/v1/canais/meta/callback" {
				responder(400, map[string]any{"error": map[string]any{"message": "codigo invalido", "code": 100}})
				return
			}
			responder(200, map[string]any{"access_token": "token-curto"})
		case "/v21.0/me/accounts":
			responder(200, map[string]any{"data": []map[string]any{{
				"id": "pagina-1", "name": "Barbearia", "access_token": "token-pagina",
				"instagram_business_account": map[string]any{"id": "ig-1", "username": "barbearia"},
			}}})
		case "/v21.0/pagina-1/subscribed_apps":
			mu.Lock()
			*subsInscritos = append(*subsInscritos, "pagina-1")
			mu.Unlock()
			responder(200, map[string]any{"success": true})
		case "/v21.0/me/whatsapp_business_accounts":
			responder(200, map[string]any{"data": []map[string]any{{
				"id": "waba-1", "name": "WABA",
				"phone_numbers": map[string]any{"data": []map[string]any{{"id": "phone-1", "display_phone_number": "5511999990000", "verified_name": "Barbearia"}}},
			}}})
		case "/v21.0/waba-1/subscribed_apps":
			mu.Lock()
			*subsInscritos = append(*subsInscritos, "waba-1")
			mu.Unlock()
			responder(200, map[string]any{"success": true})
		default:
			responder(404, map[string]any{"error": map[string]any{"message": "rota desconhecida"}})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestConcluirMeta(t *testing.T) {
	agora := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	inscritos := []string{}
	srvMeta := servidorMetaFluxo(t, &inscritos)
	agentes := &agentesFake{
		agentes: map[string]*agente.Agente{"agente-1": {ID: "agente-1", Status: agente.StatusPublicado}},
		donos:   map[string]string{"agente-1": "usuario-1"},
	}
	assinaturas := assinaturasFake{ativas: map[string]bool{"agente-1": true}}
	repo := &repoFake{}
	novo := func() *Service {
		t.Helper()
		svc, err := Novo(Dependencias{
			Repo:        repo,
			Agentes:     agentes,
			Assinaturas: assinaturas,
			Meta:        novoClienteMeta(srvMeta.URL, "app-1", "segredo-app"),
			ChaveCifra:  chaveTeste,
			RedirectURI: "https://api.exemplo.com.br/v1/canais/meta/callback",
			Agora:       func() time.Time { return agora },
		})
		if err != nil {
			t.Fatalf("Novo: %v", err)
		}
		return svc
	}
	svc := novo()
	ctx := context.Background()
	gerarState := func(u, a string, quando time.Time) string {
		t.Helper()
		state, err := svc.estado.Gerar(u, a, quando)
		if err != nil {
			t.Fatalf("Gerar state: %v", err)
		}
		return state
	}

	resultado, err := svc.ConcluirMeta(ctx, "codigo-ok", gerarState("usuario-1", "agente-1", agora))
	if err != nil {
		t.Fatalf("ConcluirMeta: %v", err)
	}
	if resultado.AgenteID != "agente-1" || len(resultado.Canais) != 3 {
		t.Fatalf("resultado inesperado: %+v", resultado)
	}
	porExterno := map[string]Canal{}
	for _, c := range resultado.Canais {
		porExterno[c.Tipo+":"+c.IdentificadorExterno] = c
		if c.Status != StatusConectado {
			t.Errorf("canal %s deveria estar conectado: %+v", c.Tipo, c)
		}
		if len(c.CredenciaisCifradas) == 0 || bytes.Contains(c.CredenciaisCifradas, []byte("token-")) {
			t.Errorf("credenciais do canal %s deveriam estar cifradas", c.Tipo)
		}
	}
	if _, ok := porExterno["messenger:pagina-1"]; !ok {
		t.Error("faltou o canal messenger da página")
	}
	if _, ok := porExterno["instagram:ig-1"]; !ok {
		t.Error("faltou o canal instagram")
	}
	if _, ok := porExterno["whatsapp:phone-1"]; !ok {
		t.Error("faltou o canal whatsapp")
	}
	if strings.Join(inscritos, ",") != "pagina-1,waba-1" {
		t.Errorf("inscrições de webhook inesperadas: %v", inscritos)
	}
	for _, c := range resultado.Canais {
		credenciais, err := svc.decifrarCredenciais(&c)
		if err != nil {
			t.Fatalf("decifrar credenciais de %s: %v", c.Tipo, err)
		}
		esperado := "token-longo"
		if c.Tipo != TipoWhatsApp {
			esperado = "token-pagina"
		}
		if credenciais.Token != esperado {
			t.Errorf("token do canal %s = %q, quer %q", c.Tipo, credenciais.Token, esperado)
		}
	}
	serializado, _ := json.Marshal(resultado)
	if strings.Contains(string(serializado), "token-pagina") || strings.Contains(string(serializado), "token-longo") ||
		strings.Contains(string(serializado), "credenciais") {
		t.Errorf("resposta não pode expor credenciais: %s", serializado)
	}

	// Reconexão do mesmo agente atualiza os canais sem duplicar.
	if _, err := svc.ConcluirMeta(ctx, "codigo-ok", gerarState("usuario-1", "agente-1", agora)); err != nil {
		t.Fatalf("reconexão: %v", err)
	}
	if len(repo.itens) != 3 {
		t.Fatalf("reconexão não deveria duplicar canais: %+v", repo.itens)
	}

	casos := []struct {
		nome      string
		codigo    string
		estado    string
		status    int
		codigoErr string
	}{
		{"state inválido", "codigo-ok", "state-adulterado", http.StatusBadRequest, "state_invalido"},
		{"state expirado", "codigo-ok", gerarState("usuario-1", "agente-1", agora.Add(-ValidadeEstado-time.Minute)), http.StatusBadRequest, "state_invalido"},
		{"state de outro usuário", "codigo-ok", gerarState("usuario-2", "agente-1", agora), http.StatusNotFound, "agente_nao_encontrado"},
		{"código ausente", "", gerarState("usuario-1", "agente-1", agora), http.StatusBadRequest, "codigo_ausente"},
		{"código recusado", "codigo-errado", gerarState("usuario-1", "agente-1", agora), http.StatusBadGateway, "meta_oauth_falhou"},
	}
	for _, caso := range casos {
		_, err := svc.ConcluirMeta(ctx, caso.codigo, caso.estado)
		erro := erroApp(t, err)
		if erro.Status != caso.status || erro.Codigo != caso.codigoErr {
			t.Errorf("%s: erro = %+v, quer %d/%s", caso.nome, erro, caso.status, caso.codigoErr)
		}
	}

	repo.conflito = true
	_, err = svc.ConcluirMeta(ctx, "codigo-ok", gerarState("usuario-1", "agente-1", agora))
	repo.conflito = false
	if erro := erroApp(t, err); erro.Status != http.StatusConflict || erro.Codigo != "canal_em_uso" {
		t.Errorf("conflito de canal: erro inesperado %+v", erro)
	}

	assinaturas.ativas["agente-1"] = false
	_, err = svc.ConcluirMeta(ctx, "codigo-ok", gerarState("usuario-1", "agente-1", agora))
	assinaturas.ativas["agente-1"] = true
	if erro := erroApp(t, err); erro.Status != http.StatusPaymentRequired || erro.Codigo != "assinatura_inativa" {
		t.Errorf("gating no callback: erro inesperado %+v", erro)
	}

	naoConfigurada, err := Novo(Dependencias{Repo: repo, Agentes: agentes, ChaveCifra: chaveTeste, Agora: func() time.Time { return agora }})
	if err != nil {
		t.Fatalf("Novo sem meta: %v", err)
	}
	_, err = naoConfigurada.ConcluirMeta(ctx, "codigo-ok", gerarState("usuario-1", "agente-1", agora))
	if erro := erroApp(t, err); erro.Status != http.StatusServiceUnavailable || erro.Codigo != "meta_nao_configurada" {
		t.Errorf("meta não configurada no callback: erro inesperado %+v", erro)
	}
}

func TestExcluirCanal(t *testing.T) {
	repo := &repoFake{itens: []Canal{
		{ID: "widget-1", AgenteID: "agente-1", Tipo: TipoWidget, Status: StatusConectado, IdentificadorExterno: "chave-widget"},
		{ID: "messenger-1", AgenteID: "agente-1", Tipo: TipoMessenger, Status: StatusConectado, IdentificadorExterno: "pagina-1"},
	}}
	agentes := &agentesFake{
		agentes: map[string]*agente.Agente{"agente-1": {ID: "agente-1"}},
		donos:   map[string]string{"agente-1": "usuario-1"},
	}
	svc, err := Novo(Dependencias{Repo: repo, Agentes: agentes, ChaveCifra: chaveTeste})
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	ctx := context.Background()

	if erro := erroApp(t, svc.Excluir(ctx, "usuario-1", "widget-1")); erro.Status != http.StatusConflict || erro.Codigo != "canal_widget_protegido" {
		t.Errorf("widget deveria ser protegido: %+v", erro)
	}
	if erro := erroApp(t, svc.Excluir(ctx, "usuario-1", "nao-existe")); erro.Status != http.StatusNotFound || erro.Codigo != "canal_nao_encontrado" {
		t.Errorf("canal inexistente: %+v", erro)
	}
	if erro := erroApp(t, svc.Excluir(ctx, "usuario-2", "messenger-1")); erro.Status != http.StatusNotFound || erro.Codigo != "canal_nao_encontrado" {
		t.Errorf("canal de outro usuário deveria parecer inexistente: %+v", erro)
	}
	if err := svc.Excluir(ctx, "usuario-1", "messenger-1"); err != nil {
		t.Fatalf("excluir canal próprio: %v", err)
	}
	if _, err := repo.BuscarPorID(ctx, "messenger-1"); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("canal deveria ter sido removido: %v", err)
	}
}

func TestVerificarWebhook(t *testing.T) {
	svc, err := Novo(Dependencias{Repo: &repoFake{}, Agentes: &agentesFake{}, ChaveCifra: chaveTeste, WebhookVerifyToken: "token-verificacao"})
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	desafio, err := svc.VerificarWebhook("subscribe", "token-verificacao", "desafio-123")
	if err != nil || desafio != "desafio-123" {
		t.Fatalf("VerificarWebhook = %q, %v", desafio, err)
	}
	if erro := erroApp(t, func() error { _, err := svc.VerificarWebhook("subscribe", "errado", "x"); return err }()); erro.Status != http.StatusForbidden || erro.Codigo != "verificacao_invalida" {
		t.Errorf("token errado: %+v", erro)
	}
	if erro := erroApp(t, func() error { _, err := svc.VerificarWebhook("unsubscribe", "token-verificacao", "x"); return err }()); erro.Status != http.StatusBadRequest || erro.Codigo != "modo_invalido" {
		t.Errorf("modo errado: %+v", erro)
	}
	semToken, err := Novo(Dependencias{Repo: &repoFake{}, Agentes: &agentesFake{}, ChaveCifra: chaveTeste})
	if err != nil {
		t.Fatalf("Novo sem token: %v", err)
	}
	if erro := erroApp(t, func() error { _, err := semToken.VerificarWebhook("subscribe", "", "x"); return err }()); erro.Status != http.StatusForbidden || erro.Codigo != "verificacao_invalida" {
		t.Errorf("token não configurado: %+v", erro)
	}
}

func assinar(segredo string, corpo []byte) string {
	mac := hmac.New(sha256.New, []byte(segredo))
	mac.Write(corpo)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestProcessarWebhookIdempotencia(t *testing.T) {
	eventos := novoEventosFake()
	svc, err := Novo(Dependencias{
		Repo:       &repoFake{},
		Eventos:    eventos,
		Agentes:    &agentesFake{},
		Meta:       novoClienteMeta("https://graph.exemplo", "app-1", "segredo-app"),
		ChaveCifra: chaveTeste,
	})
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	ctx := context.Background()
	corpo := []byte(`{"object":"page","entry":[{"id":"pagina-1","messaging":[{"sender":{"id":"u-1"},"recipient":{"id":"pagina-1"},"timestamp":1,"delivery":{"watermark":1}}]}]}`)
	assinatura := assinar("segredo-app", corpo)

	resultado, err := svc.ProcessarWebhook(ctx, corpo, assinatura)
	if err != nil {
		t.Fatalf("ProcessarWebhook: %v", err)
	}
	if resultado.Recebidos != 1 || resultado.Ignorados != 1 || resultado.Duplicados != 0 || resultado.Processados != 0 {
		t.Fatalf("resultado inesperado: %+v", resultado)
	}
	if len(eventos.itens) != 1 {
		t.Fatalf("evento deveria ter sido registrado: %+v", eventos.itens)
	}
	for chave := range eventos.processados {
		if !strings.HasPrefix(chave, "meta|") {
			t.Errorf("chave processada inesperada: %q", chave)
		}
	}

	resultado, err = svc.ProcessarWebhook(ctx, corpo, assinatura)
	if err != nil {
		t.Fatalf("reentrega: %v", err)
	}
	if resultado.Duplicados != 1 || resultado.Recebidos != 1 || resultado.Ignorados != 0 {
		t.Fatalf("reentrega deveria ser deduplicada: %+v", resultado)
	}
	if len(eventos.itens) != 1 {
		t.Fatalf("reentrega não pode criar outro evento: %+v", eventos.itens)
	}
	if len(eventos.processados) != 1 {
		t.Fatalf("reentrega não pode reprocessar o evento: %+v", eventos.processados)
	}

	if erro := erroApp(t, func() error {
		_, err := svc.ProcessarWebhook(ctx, corpo, "sha256="+strings.Repeat("0", 64))
		return err
	}()); erro.Status != http.StatusForbidden || erro.Codigo != "assinatura_invalida" {
		t.Errorf("assinatura inválida: %+v", erro)
	}
	invalido := []byte(`{"object":`)
	if erro := erroApp(t, func() error {
		_, err := svc.ProcessarWebhook(ctx, invalido, assinar("segredo-app", invalido))
		return err
	}()); erro.Status != http.StatusBadRequest || erro.Codigo != "payload_invalido" {
		t.Errorf("payload inválido: %+v", erro)
	}
	if len(eventos.itens) != 1 {
		t.Fatalf("entregas inválidas não podem gravar eventos: %+v", eventos.itens)
	}

	naoConfigurada, err := Novo(Dependencias{Repo: &repoFake{}, Eventos: eventos, Agentes: &agentesFake{}, ChaveCifra: chaveTeste})
	if err != nil {
		t.Fatalf("Novo sem meta: %v", err)
	}
	if erro := erroApp(t, func() error { _, err := naoConfigurada.ProcessarWebhook(ctx, corpo, assinatura); return err }()); erro.Status != http.StatusServiceUnavailable || erro.Codigo != "meta_nao_configurada" {
		t.Errorf("meta não configurada: %+v", erro)
	}
}

func TestContatoWidgetValido(t *testing.T) {
	for _, valido := range []string{"visitante", "v123-abc_DEF.9", strings.Repeat("a", 80)} {
		if !contatoWidgetValido(valido) {
			t.Errorf("contato %q deveria ser válido", valido)
		}
	}
	for _, invalido := range []string{"", strings.Repeat("a", 81), "com espaco", "acentuação", "a/b", "a.b c"} {
		if contatoWidgetValido(invalido) {
			t.Errorf("contato %q deveria ser inválido", invalido)
		}
	}
}

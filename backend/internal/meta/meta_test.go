package meta

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

type registroMeta struct {
	mu          sync.Mutex
	requisicoes []string // "METODO caminho?query"
	formularios map[string]url.Values
	corpos      map[string]map[string]any
	tokens      map[string]string // caminho -> Authorization
}

func novoRegistro() *registroMeta {
	return &registroMeta{formularios: map[string]url.Values{}, corpos: map[string]map[string]any{}, tokens: map[string]string{}}
}

func clienteFake(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cliente := Novo(Opcoes{
		AppID:      "app-1",
		AppSecret:  "segredo-app",
		Versao:     "v21.0",
		GraphURL:   srv.URL,
		OAuthURL:   srv.URL,
		HTTPClient: srv.Client(),
	})
	return cliente, srv
}

func responderJSON(w http.ResponseWriter, status int, corpo any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(corpo)
}

func TestURLAutorizacao(t *testing.T) {
	cliente := Novo(Opcoes{AppID: "123", AppSecret: "s", OAuthURL: "https://www.facebook.com/"})
	bruta := cliente.URLAutorizacao("estado-assinado", "https://api.exemplo.com.br/v1/canais/meta/callback")
	u, err := url.Parse(bruta)
	if err != nil {
		t.Fatalf("url invalida: %v", err)
	}
	if u.Scheme+"://"+u.Host+u.Path != "https://www.facebook.com/v21.0/dialog/oauth" {
		t.Fatalf("base da url inesperada: %s", bruta)
	}
	q := u.Query()
	if q.Get("client_id") != "123" || q.Get("state") != "estado-assinado" || q.Get("response_type") != "code" {
		t.Fatalf("parametros inesperados: %v", q)
	}
	if q.Get("redirect_uri") != "https://api.exemplo.com.br/v1/canais/meta/callback" {
		t.Fatalf("redirect_uri inesperado: %q", q.Get("redirect_uri"))
	}
	for _, escopo := range []string{"pages_messaging", "instagram_manage_messages", "whatsapp_business_messaging"} {
		if !strings.Contains(q.Get("scope"), escopo) {
			t.Errorf("scope deveria conter %q: %q", escopo, q.Get("scope"))
		}
	}
	vazio := Novo(Opcoes{})
	if vazio.Configurado() {
		t.Fatal("cliente sem app id/secret não deveria estar configurado")
	}
}

func TestFluxoOAuthEDescobrirContas(t *testing.T) {
	reg := novoRegistro()
	cliente, _ := clienteFake(t, func(w http.ResponseWriter, r *http.Request) {
		reg.mu.Lock()
		defer reg.mu.Unlock()
		reg.requisicoes = append(reg.requisicoes, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/v21.0/oauth/access_token":
			q := r.URL.Query()
			if q.Get("client_id") != "app-1" || q.Get("client_secret") != "segredo-app" {
				responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "credenciais invalidas", "code": 101}})
				return
			}
			if q.Get("grant_type") == "" {
				if q.Get("code") != "codigo-1" || q.Get("redirect_uri") != "https://api.exemplo.com.br/callback" {
					responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "codigo invalido", "code": 100}})
					return
				}
				responderJSON(w, 200, map[string]any{"access_token": "token-curto", "token_type": "bearer", "expires_in": 3600})
				return
			}
			if q.Get("grant_type") == "fb_exchange_token" && q.Get("fb_exchange_token") == "token-curto" {
				responderJSON(w, 200, map[string]any{"access_token": "token-longo", "expires_in": 5184000})
				return
			}
			responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "grant invalido", "code": 102}})
		case "/v21.0/me/accounts":
			q := r.URL.Query()
			if q.Get("access_token") != "token-longo" || !strings.Contains(q.Get("fields"), "instagram_business_account") {
				responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "token ou fields invalidos", "code": 190}})
				return
			}
			responderJSON(w, 200, map[string]any{"data": []map[string]any{
				{"id": "pagina-1", "name": "Barbearia", "access_token": "token-pagina-1",
					"instagram_business_account": map[string]any{"id": "ig-1", "username": "barbearia"}},
				{"id": "pagina-2", "name": "Segunda Pagina"},
			}})
		case "/v21.0/pagina-1/subscribed_apps", "/v21.0/pagina-2/subscribed_apps":
			if err := r.ParseForm(); err != nil {
				responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "form invalido"}})
				return
			}
			reg.formularios[r.URL.Path] = r.PostForm
			if r.URL.Path == "/v21.0/pagina-1/subscribed_apps" && r.PostForm.Get("access_token") == "token-pagina-1" &&
				r.PostForm.Get("subscribed_fields") == "messages,messaging_postbacks" {
				responderJSON(w, 200, map[string]any{"success": true})
				return
			}
			responderJSON(w, 200, map[string]any{"success": false})
		case "/v21.0/me/whatsapp_business_accounts":
			if r.URL.Query().Get("access_token") != "token-longo" {
				responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "token invalido", "code": 190}})
				return
			}
			responderJSON(w, 200, map[string]any{"data": []map[string]any{{
				"id": "waba-1", "name": "Barbearia WABA",
				"phone_numbers": map[string]any{"data": []map[string]any{
					{"id": "phone-1", "display_phone_number": "5511999990000", "verified_name": "Barbearia"},
				}},
			}}})
		case "/v21.0/waba-1/subscribed_apps":
			if err := r.ParseForm(); err != nil {
				responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "form invalido"}})
				return
			}
			reg.formularios[r.URL.Path] = r.PostForm
			responderJSON(w, 200, map[string]any{"success": true})
		default:
			responderJSON(w, 404, map[string]any{"error": map[string]any{"message": "rota desconhecida"}})
		}
	})
	ctx := context.Background()

	curto, err := cliente.TrocarCodigo(ctx, "codigo-1", "https://api.exemplo.com.br/callback")
	if err != nil || curto != "token-curto" {
		t.Fatalf("TrocarCodigo = %q, %v", curto, err)
	}
	if _, err := cliente.TrocarCodigo(ctx, "codigo-errado", "https://api.exemplo.com.br/callback"); err == nil {
		t.Fatal("TrocarCodigo com code inválido deveria falhar")
	}
	longo, err := cliente.TokenLongaDuracao(ctx, curto)
	if err != nil || longo != "token-longo" {
		t.Fatalf("TokenLongaDuracao = %q, %v", longo, err)
	}

	contas, err := cliente.DescobrirContas(ctx, longo)
	if err != nil {
		t.Fatalf("DescobrirContas: %v", err)
	}
	if len(contas) != 4 {
		t.Fatalf("esperava 4 contas descobertas, veio %+v", contas)
	}
	porChave := map[string]ContaDescoberta{}
	for _, conta := range contas {
		porChave[conta.Tipo+":"+conta.Identificador] = conta
	}
	messenger1 := porChave["messenger:pagina-1"]
	if messenger1.Token != "token-pagina-1" || !messenger1.InscricaoOK || messenger1.Nome != "Barbearia" {
		t.Errorf("messenger pagina-1 inesperado: %+v", messenger1)
	}
	instagram := porChave["instagram:ig-1"]
	if instagram.Token != "token-pagina-1" || !instagram.InscricaoOK || instagram.Nome != "barbearia" {
		t.Errorf("instagram inesperado: %+v", instagram)
	}
	messenger2 := porChave["messenger:pagina-2"]
	if messenger2.Token != "token-longo" || messenger2.InscricaoOK {
		t.Errorf("pagina-2 deveria usar o token do usuário e ficar com inscrição falha: %+v", messenger2)
	}
	whats := porChave["whatsapp:phone-1"]
	if whats.Token != "token-longo" || !whats.InscricaoOK || whats.Nome != "Barbearia" {
		t.Errorf("whatsapp inesperado: %+v", whats)
	}
	if !strings.Contains(strings.Join(reg.requisicoes, "\n"), "POST /v21.0/pagina-1/subscribed_apps") {
		t.Errorf("faltou inscrição da página: %v", reg.requisicoes)
	}
	if reg.formularios["/v21.0/waba-1/subscribed_apps"].Get("access_token") != "token-longo" {
		t.Errorf("inscrição do WABA deveria usar o token do usuário: %v", reg.formularios["/v21.0/waba-1/subscribed_apps"])
	}
}

func TestDescobrirContasSemWhatsApp(t *testing.T) {
	cliente, _ := clienteFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v21.0/me/accounts":
			responderJSON(w, 200, map[string]any{"data": []map[string]any{
				{"id": "pagina-1", "name": "Barbearia", "access_token": "token-pagina"},
			}})
		case "/v21.0/pagina-1/subscribed_apps":
			responderJSON(w, 200, map[string]any{"success": true})
		case "/v21.0/me/whatsapp_business_accounts":
			responderJSON(w, 500, map[string]any{"error": map[string]any{"message": "sem permissao", "code": 10}})
		default:
			responderJSON(w, 404, map[string]any{})
		}
	})
	contas, err := cliente.DescobrirContas(context.Background(), "token")
	if err != nil {
		t.Fatalf("falha no WhatsApp não deveria derrubar a descoberta: %v", err)
	}
	if len(contas) != 1 || contas[0].Tipo != TipoMessenger || !contas[0].InscricaoOK {
		t.Fatalf("contas inesperadas: %+v", contas)
	}
}

func TestDescobrirContasSemContas(t *testing.T) {
	cliente, _ := clienteFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v21.0/me/accounts":
			responderJSON(w, 200, map[string]any{"data": []any{}})
		case "/v21.0/me/whatsapp_business_accounts":
			responderJSON(w, 200, map[string]any{"data": []any{}})
		default:
			responderJSON(w, 404, map[string]any{})
		}
	})
	if _, err := cliente.DescobrirContas(context.Background(), "token"); !errors.Is(err, ErrSemContas) {
		t.Fatalf("esperava ErrSemContas, veio %v", err)
	}
}

func TestEnviarMensagem(t *testing.T) {
	reg := novoRegistro()
	cliente, _ := clienteFake(t, func(w http.ResponseWriter, r *http.Request) {
		reg.mu.Lock()
		defer reg.mu.Unlock()
		dados, _ := io.ReadAll(r.Body)
		var corpo map[string]any
		_ = json.Unmarshal(dados, &corpo)
		reg.corpos[r.URL.Path] = corpo
		reg.tokens[r.URL.Path] = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/v21.0/pagina-1/messages":
			responderJSON(w, 200, map[string]any{"recipient_id": "u-1", "message_id": "m-pagina"})
		case "/v21.0/ig-1/messages":
			responderJSON(w, 200, map[string]any{"recipient_id": "u-2", "message_id": "m-ig"})
		case "/v21.0/phone-1/messages":
			responderJSON(w, 200, map[string]any{"messages": []map[string]any{{"id": "wamid.1"}}})
		case "/v21.0/erro/messages":
			responderJSON(w, 400, map[string]any{"error": map[string]any{"message": "Token invalido", "code": 190}})
		default:
			responderJSON(w, 404, map[string]any{"error": map[string]any{"message": "rota desconhecida"}})
		}
	})
	ctx := context.Background()

	id, err := cliente.EnviarMensagem(ctx, Envio{Tipo: TipoMessenger, DestinatarioID: "pagina-1", Token: "token-pagina", Para: "u-1", Texto: "Olá!"})
	if err != nil || id != "m-pagina" {
		t.Fatalf("envio messenger = %q, %v", id, err)
	}
	if reg.tokens["/v21.0/pagina-1/messages"] != "Bearer token-pagina" {
		t.Errorf("Authorization inesperado: %q", reg.tokens["/v21.0/pagina-1/messages"])
	}
	corpo := reg.corpos["/v21.0/pagina-1/messages"]
	msg, _ := corpo["message"].(map[string]any)
	dest, _ := corpo["recipient"].(map[string]any)
	if corpo["messaging_type"] != "RESPONSE" || msg["text"] != "Olá!" || dest["id"] != "u-1" {
		t.Errorf("corpo messenger inesperado: %v", corpo)
	}

	id, err = cliente.EnviarMensagem(ctx, Envio{Tipo: TipoInstagram, DestinatarioID: "ig-1", Token: "token-pagina", Para: "u-2", Texto: "Oi"})
	if err != nil || id != "m-ig" {
		t.Fatalf("envio instagram = %q, %v", id, err)
	}

	id, err = cliente.EnviarMensagem(ctx, Envio{Tipo: TipoWhatsApp, DestinatarioID: "phone-1", Token: "token-whats", Para: "5511999990000", Texto: "Olá"})
	if err != nil || id != "wamid.1" {
		t.Fatalf("envio whatsapp = %q, %v", id, err)
	}
	corpoWhats, _ := reg.corpos["/v21.0/phone-1/messages"]
	textoWhats, _ := corpoWhats["text"].(map[string]any)
	if corpoWhats["messaging_product"] != "whatsapp" || corpoWhats["to"] != "5511999990000" || corpoWhats["type"] != "text" || textoWhats["body"] != "Olá" {
		t.Errorf("corpo whatsapp inesperado: %v", corpoWhats)
	}
	if reg.tokens["/v21.0/phone-1/messages"] != "Bearer token-whats" {
		t.Errorf("Authorization whatsapp inesperado: %q", reg.tokens["/v21.0/phone-1/messages"])
	}

	_, err = cliente.EnviarMensagem(ctx, Envio{Tipo: TipoMessenger, DestinatarioID: "erro", Token: "x", Para: "u", Texto: "oi"})
	var erroAPI *ErroAPI
	if !errors.As(err, &erroAPI) || erroAPI.Status != 400 || erroAPI.Codigo != 190 || !strings.Contains(erroAPI.Error(), "Token invalido") {
		t.Fatalf("erro da API inesperado: %v", err)
	}
	if _, err := cliente.EnviarMensagem(ctx, Envio{Tipo: "desconhecido"}); err == nil {
		t.Fatal("tipo desconhecido deveria falhar")
	}
}

func assinaturaDe(segredo string, corpo []byte) string {
	mac := hmac.New(sha256.New, []byte(segredo))
	mac.Write(corpo)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerificarAssinatura(t *testing.T) {
	corpo := []byte(`{"object":"page","entry":[]}`)
	valida := assinaturaDe("segredo-app", corpo)
	if !VerificarAssinatura("segredo-app", corpo, valida) {
		t.Fatal("assinatura válida deveria ser aceita")
	}
	if !VerificarAssinatura("segredo-app", corpo, strings.ToUpper(valida[:7])+valida[7:]) {
		t.Fatal("prefixo em maiúsculas deveria ser aceito")
	}
	casos := []struct {
		nome      string
		segredo   string
		corpo     []byte
		cabecalho string
	}{
		{"segredo errado", "outro", corpo, valida},
		{"corpo alterado", "segredo-app", append(append([]byte{}, corpo...), ' '), valida},
		{"sem prefixo", "segredo-app", corpo, strings.TrimPrefix(valida, "sha256=")},
		{"formato errado", "segredo-app", corpo, "sha256=abc"},
		{"hex invalido", "segredo-app", corpo, "sha256=" + strings.Repeat("z", 64)},
		{"vazio", "segredo-app", corpo, ""},
		{"segredo vazio", "", corpo, valida},
		{"prefixo errado", "segredo-app", corpo, "sha1=" + valida[len("sha256="):]},
	}
	for _, caso := range casos {
		if VerificarAssinatura(caso.segredo, caso.corpo, caso.cabecalho) {
			t.Errorf("%s: assinatura deveria ser recusada", caso.nome)
		}
	}
}

func TestInterpretarPayload(t *testing.T) {
	if _, err := InterpretarPayload([]byte("nao e json")); !errors.Is(err, ErrPayloadInvalido) {
		t.Fatalf("json inválido deveria ser ErrPayloadInvalido: %v", err)
	}
	if _, err := InterpretarPayload([]byte(`{}`)); !errors.Is(err, ErrPayloadInvalido) {
		t.Fatalf("payload vazio deveria ser ErrPayloadInvalido: %v", err)
	}

	messenger := []byte(`{
		"object":"page",
		"entry":[{
			"id":"pagina-1",
			"messaging":[
				{"sender":{"id":"usuario-1"},"recipient":{"id":"pagina-1"},"timestamp":1000,"message":{"mid":"m_1","text":"  Quanto custa o corte?  "}},
				{"sender":{"id":"usuario-1"},"recipient":{"id":"pagina-1"},"timestamp":1001,"delivery":{"watermark":1000}},
				{"sender":{"id":"pagina-1"},"recipient":{"id":"usuario-1"},"timestamp":1002,"message":{"mid":"m_echo","text":"resposta","is_echo":true}},
				{"sender":{"id":"usuario-2"},"recipient":{"id":"pagina-1"},"timestamp":1003,"message":{"mid":"m_anexo","attachments":[{"type":"image"}]}}
			]
		}]
	}`)
	eventos, err := InterpretarPayload(messenger)
	if err != nil {
		t.Fatalf("payload messenger: %v", err)
	}
	if len(eventos) != 4 {
		t.Fatalf("esperava 4 eventos, veio %d: %+v", len(eventos), eventos)
	}
	primeiro := eventos[0]
	if primeiro.Tipo != EventoTipoMensagem || primeiro.CanalTipo != TipoMessenger || primeiro.CanalExterno != "pagina-1" ||
		primeiro.ContatoExterno != "usuario-1" || primeiro.Texto != "Quanto custa o corte?" || primeiro.MensagemID != "m_1" || primeiro.Chave != "msg:m_1" {
		t.Errorf("mensagem messenger inesperada: %+v", primeiro)
	}
	for _, ev := range eventos[1:] {
		if ev.Tipo != EventoTipoIgnorado || ev.Chave == "" || ev.Chave == primeiro.Chave {
			t.Errorf("evento deveria ser ignorado com chave própria: %+v", ev)
		}
	}
	if eventos[2].Chave != "msg:m_echo" || eventos[3].Chave != "msg:m_anexo" {
		t.Errorf("chaves de ignorados inesperadas: %+v", eventos[1:])
	}

	instagram := []byte(`{"object":"instagram","entry":[{"id":"ig-1","messaging":[
		{"sender":{"id":"igsid-1"},"recipient":{"id":"ig-1"},"timestamp":1,"message":{"mid":"m_ig","text":"Oi"}}
	]}]}`)
	eventos, err = InterpretarPayload(instagram)
	if err != nil || len(eventos) != 1 {
		t.Fatalf("payload instagram: %v %+v", err, eventos)
	}
	if eventos[0].CanalTipo != TipoInstagram || eventos[0].CanalExterno != "ig-1" || eventos[0].ContatoExterno != "igsid-1" || eventos[0].Texto != "Oi" {
		t.Errorf("evento instagram inesperado: %+v", eventos[0])
	}

	whatsapp := []byte(`{
		"object":"whatsapp_business_account",
		"entry":[{
			"id":"waba-1",
			"changes":[
				{"field":"messages","value":{
					"messaging_product":"whatsapp",
					"metadata":{"display_phone_number":"5511999990000","phone_number_id":"phone-1"},
					"messages":[
						{"from":"5511888887777","id":"wamid.A","timestamp":"1700000000","type":"text","text":{"body":"Olá"}},
						{"from":"5511888887777","id":"wamid.B","timestamp":"1700000001","type":"image","image":{"id":"img"}}
					],
					"statuses":[{"id":"wamid.A","status":"delivered","timestamp":"1700000002"}]
				}},
				{"field":"message_template_status_update","value":{"event":"APPROVED"}}
			]
		}]
	}`)
	eventos, err = InterpretarPayload(whatsapp)
	if err != nil {
		t.Fatalf("payload whatsapp: %v", err)
	}
	if len(eventos) != 4 {
		t.Fatalf("esperava 4 eventos whatsapp, veio %d: %+v", len(eventos), eventos)
	}
	if eventos[0].Tipo != EventoTipoMensagem || eventos[0].CanalTipo != TipoWhatsApp || eventos[0].CanalExterno != "phone-1" ||
		eventos[0].ContatoExterno != "5511888887777" || eventos[0].Texto != "Olá" || eventos[0].Chave != "msg:wamid.A" {
		t.Errorf("mensagem whatsapp inesperada: %+v", eventos[0])
	}
	if eventos[1].Tipo != EventoTipoIgnorado || eventos[1].Chave != "msg:wamid.B" {
		t.Errorf("mídia whatsapp deveria ser ignorada com chave própria: %+v", eventos[1])
	}
	if eventos[2].Tipo != EventoTipoIgnorado || eventos[2].Chave != "status:wamid.A:delivered" {
		t.Errorf("status whatsapp inesperado: %+v", eventos[2])
	}
	if eventos[3].Tipo != EventoTipoIgnorado || !strings.HasPrefix(eventos[3].Chave, "event:") {
		t.Errorf("mudança desconhecida deveria gerar evento ignorado: %+v", eventos[3])
	}

	desconhecido := []byte(`{"object":"outro","entry":[{"id":"x","changes":[{"field":"feed","value":{"a":1}}]}]}`)
	eventos, err = InterpretarPayload(desconhecido)
	if err != nil || len(eventos) != 1 || eventos[0].Tipo != EventoTipoIgnorado {
		t.Fatalf("objeto desconhecido deveria virar evento ignorado: %v %+v", err, eventos)
	}

	longo := []byte(fmt.Sprintf(`{"object":"page","entry":[{"id":"p","messaging":[{"sender":{"id":"u"},"recipient":{"id":"p"},"message":{"mid":"m_longo","text":%q}}]}]}`, strings.Repeat("á", LimiteTextoMensagem+50)))
	eventos, err = InterpretarPayload(longo)
	if err != nil || len(eventos) != 1 || len([]rune(eventos[0].Texto)) != LimiteTextoMensagem {
		t.Fatalf("texto deveria ser truncado em %d runas: err=%v len=%d", LimiteTextoMensagem, err, len([]rune(eventos[0].Texto)))
	}
}

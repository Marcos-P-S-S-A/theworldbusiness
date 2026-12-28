package push

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

type repoTeste struct {
	mu    sync.Mutex
	itens map[string]*Dispositivo // token -> dispositivo
	erro  error
}

func novoRepoTeste() *repoTeste { return &repoTeste{itens: map[string]*Dispositivo{}} }

func (r *repoTeste) Registrar(_ context.Context, d *Dispositivo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.erro != nil {
		return r.erro
	}
	copia := *d
	if existente, ok := r.itens[d.Token]; ok {
		copia.ID = existente.ID
		copia.CriadoEm = existente.CriadoEm
	}
	r.itens[d.Token] = &copia
	d.ID = copia.ID
	return nil
}

func (r *repoTeste) Remover(_ context.Context, usuarioID, token string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d, ok := r.itens[token]; ok && d.UsuarioID == usuarioID {
		delete(r.itens, token)
	}
	return nil
}

func (r *repoTeste) ListarPorUsuario(_ context.Context, usuarioID string) ([]Dispositivo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	lista := make([]Dispositivo, 0)
	for _, d := range r.itens {
		if d.UsuarioID == usuarioID {
			lista = append(lista, *d)
		}
	}
	return lista, nil
}

func (r *repoTeste) RemoverPorToken(_ context.Context, token string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.itens, token)
	return nil
}

type envioTeste struct {
	Token, Titulo, Corpo string
	Dados                map[string]string
}

type enviadorTeste struct {
	configurado bool
	envios      []envioTeste
	invalidos   map[string]bool
	erro        error
}

func (e *enviadorTeste) Configurado() bool { return e.configurado }

func (e *enviadorTeste) Enviar(_ context.Context, token, titulo, corpo string, dados map[string]string) error {
	if e.erro != nil {
		return e.erro
	}
	e.envios = append(e.envios, envioTeste{Token: token, Titulo: titulo, Corpo: corpo, Dados: dados})
	if e.invalidos[token] {
		return ErrTokenInvalido
	}
	return nil
}

func exigirAppErr(t *testing.T, err error, status int, codigo string) *apperr.Error {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) {
		t.Fatalf("esperava *apperr.Error, veio %T (%v)", err, err)
	}
	if e.Status != status || e.Codigo != codigo {
		t.Fatalf("erro = %d/%s (%s), quer %d/%s", e.Status, e.Codigo, e.Mensagem, status, codigo)
	}
	return e
}

func TestRegistrarERemover(t *testing.T) {
	ctx := context.Background()
	repo := novoRepoTeste()
	svc := Novo(Dependencias{Dispositivos: repo, Enviador: &enviadorTeste{configurado: true}})

	err := svc.Registrar(ctx, "usuario-1", "  ", "android")
	if e := exigirAppErr(t, err, 422, "validacao"); e.Campos["token"] == "" {
		t.Fatalf("token vazio deveria falhar no campo token: %+v", e.Campos)
	}
	err = svc.Registrar(ctx, "usuario-1", "curto", "android")
	if e := exigirAppErr(t, err, 422, "validacao"); e.Campos["token"] == "" {
		t.Fatalf("token curto deveria falhar no campo token: %+v", e.Campos)
	}
	err = svc.Registrar(ctx, "usuario-1", "token-aparelho-1", "windows")
	if e := exigirAppErr(t, err, 422, "validacao"); e.Campos["plataforma"] == "" {
		t.Fatalf("plataforma inválida deveria falhar no campo plataforma: %+v", e.Campos)
	}

	if err := svc.Registrar(ctx, "usuario-1", "token-aparelho-1", "ANDROID"); err != nil {
		t.Fatalf("Registrar: %v", err)
	}
	if len(repo.itens) != 1 || repo.itens["token-aparelho-1"].Plataforma != PlataformaAndroid || repo.itens["token-aparelho-1"].UsuarioID != "usuario-1" {
		t.Fatalf("dispositivo registrado inesperado: %+v", repo.itens)
	}
	idOriginal := repo.itens["token-aparelho-1"].ID

	// Upsert pelo token: atualiza plataforma e transfere para outro usuário mantendo o id.
	if err := svc.Registrar(ctx, "usuario-2", "token-aparelho-1", "web"); err != nil {
		t.Fatalf("Registrar upsert: %v", err)
	}
	if len(repo.itens) != 1 || repo.itens["token-aparelho-1"].Plataforma != PlataformaWeb || repo.itens["token-aparelho-1"].UsuarioID != "usuario-2" {
		t.Fatalf("upsert inesperado: %+v", repo.itens["token-aparelho-1"])
	}
	if repo.itens["token-aparelho-1"].ID != idOriginal {
		t.Fatalf("upsert deveria manter o id original: %s vs %s", repo.itens["token-aparelho-1"].ID, idOriginal)
	}

	// Remover só afeta o dono informado.
	if err := svc.Remover(ctx, "usuario-1", "token-aparelho-1"); err != nil {
		t.Fatalf("Remover de outro usuário: %v", err)
	}
	if len(repo.itens) != 1 {
		t.Fatal("token de outro usuário não pode ser removido")
	}
	if err := svc.Remover(ctx, "usuario-2", "token-aparelho-1"); err != nil {
		t.Fatalf("Remover: %v", err)
	}
	if len(repo.itens) != 0 {
		t.Fatal("token deveria ter sido removido")
	}
	err = svc.Remover(ctx, "usuario-2", "")
	if e := exigirAppErr(t, err, 422, "validacao"); e.Campos["token"] == "" {
		t.Fatalf("remover sem token deveria falhar no campo token: %+v", e.Campos)
	}

	// Serviço sem repositório responde 503.
	semRepo := Novo(Dependencias{})
	exigirAppErr(t, semRepo.Registrar(ctx, "u", "token-aparelho-1", "android"), http.StatusServiceUnavailable, "servico_indisponivel")
	exigirAppErr(t, semRepo.Remover(ctx, "u", "token-aparelho-1"), http.StatusServiceUnavailable, "servico_indisponivel")
}

func TestNotificarUsuario(t *testing.T) {
	ctx := context.Background()
	repo := novoRepoTeste()
	enviador := &enviadorTeste{configurado: true, invalidos: map[string]bool{"token-invalido": true}}
	svc := Novo(Dependencias{Dispositivos: repo, Enviador: enviador})
	_ = repo.Registrar(ctx, &Dispositivo{ID: "d1", UsuarioID: "usuario-1", Token: "token-android", Plataforma: PlataformaAndroid})
	_ = repo.Registrar(ctx, &Dispositivo{ID: "d2", UsuarioID: "usuario-1", Token: "token-invalido", Plataforma: PlataformaIOS})
	_ = repo.Registrar(ctx, &Dispositivo{ID: "d3", UsuarioID: "usuario-1", Token: "token-web", Plataforma: PlataformaWeb})
	_ = repo.Registrar(ctx, &Dispositivo{ID: "d4", UsuarioID: "usuario-2", Token: "token-outro", Plataforma: PlataformaAndroid})

	if !svc.Configurado() {
		t.Fatal("serviço deveria estar configurado com enviador configurado")
	}
	titulo := strings.Repeat("t", LimiteTitulo+20)
	corpo := strings.Repeat("c", LimiteCorpo+20)
	if err := svc.NotificarUsuario(ctx, "usuario-1", titulo, corpo, map[string]string{"rota": "/painel", "vazio": ""}); err != nil {
		t.Fatalf("NotificarUsuario: %v", err)
	}
	if len(enviador.envios) != 3 {
		t.Fatalf("deveria enviar aos 3 dispositivos do usuário-1: %+v", enviador.envios)
	}
	for _, envio := range enviador.envios {
		if envio.Token == "token-outro" {
			t.Fatal("não pode enviar para dispositivo de outro usuário")
		}
		if len([]rune(envio.Titulo)) != LimiteTitulo || len([]rune(envio.Corpo)) != LimiteCorpo {
			t.Errorf("título/corpo deveriam ser truncados: %d/%d", len([]rune(envio.Titulo)), len([]rune(envio.Corpo)))
		}
		if envio.Dados["rota"] != "/painel" {
			t.Errorf("dados inesperados: %+v", envio.Dados)
		}
		if _, temVazio := envio.Dados["vazio"]; temVazio {
			t.Errorf("dados vazios não deveriam ser enviados: %+v", envio.Dados)
		}
	}
	// Token inválido foi removido do repositório.
	repo.mu.Lock()
	_, aindaExiste := repo.itens["token-invalido"]
	total := len(repo.itens)
	repo.mu.Unlock()
	if aindaExiste || total != 3 {
		t.Fatalf("token inválido deveria ter sido removido; restam %d", total)
	}

	// Usuário sem dispositivos: nada enviado.
	antes := len(enviador.envios)
	if err := svc.NotificarUsuario(ctx, "usuario-sem-token", "Oi", "Corpo", nil); err != nil {
		t.Fatalf("NotificarUsuario sem tokens: %v", err)
	}
	if len(enviador.envios) != antes {
		t.Fatal("usuário sem dispositivos não pode gerar envios")
	}

	// Enviador desligado: nada enviado e sem erro.
	desligado := Novo(Dependencias{Dispositivos: repo, Enviador: &enviadorTeste{configurado: false}})
	if desligado.Configurado() {
		t.Fatal("serviço com enviador desligado não deveria estar configurado")
	}
	if err := desligado.NotificarUsuario(ctx, "usuario-1", "Oi", "Corpo", nil); err != nil {
		t.Fatalf("NotificarUsuario desligado: %v", err)
	}
	if len(desligado.enviador.(*enviadorTeste).envios) != 0 {
		t.Fatal("enviador desligado não pode receber envios")
	}

	// Erro genérico do enviador não interrompe os demais dispositivos.
	falho := Novo(Dependencias{Dispositivos: repo, Enviador: &enviadorTeste{configurado: true, erro: errors.New("fcm fora do ar")}})
	if err := falho.NotificarUsuario(ctx, "usuario-1", "Oi", "Corpo", nil); err != nil {
		t.Fatalf("erro do enviador é best-effort e não deve retornar erro: %v", err)
	}
}

type servidorFCMFake struct {
	mu            sync.Mutex
	pedidosToken  int
	envios        []map[string]any
	autenticacoes []string
	chavePublica  *rsa.PublicKey
	clientEmail   string
	projectID     string
}

func (f *servidorFCMFake) handler(t *testing.T) http.HandlerFunc {
	t.Helper()
	responder := func(w http.ResponseWriter, status int, corpo any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(corpo)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/token":
			if err := r.ParseForm(); err != nil {
				responder(w, 400, map[string]any{"error": "invalid_request"})
				return
			}
			f.mu.Lock()
			f.pedidosToken++
			f.mu.Unlock()
			if r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
				responder(w, 400, map[string]any{"error": "invalid_grant_type"})
				return
			}
			partes := strings.Split(r.PostForm.Get("assertion"), ".")
			if len(partes) != 3 {
				responder(w, 400, map[string]any{"error": "assertion invalida"})
				return
			}
			assinatura, err := base64.RawURLEncoding.DecodeString(partes[2])
			if err != nil {
				responder(w, 400, map[string]any{"error": "assinatura invalida"})
				return
			}
			resumo := sha256.Sum256([]byte(partes[0] + "." + partes[1]))
			if err := rsa.VerifyPKCS1v15(f.chavePublica, crypto.SHA256, resumo[:], assinatura); err != nil {
				responder(w, 400, map[string]any{"error": "assinatura invalida"})
				return
			}
			claimsJSON, err := base64.RawURLEncoding.DecodeString(partes[1])
			if err != nil {
				responder(w, 400, map[string]any{"error": "claims invalidas"})
				return
			}
			var claims map[string]any
			if err := json.Unmarshal(claimsJSON, &claims); err != nil {
				responder(w, 400, map[string]any{"error": "claims invalidas"})
				return
			}
			if claims["iss"] != f.clientEmail || claims["scope"] != fcmEscopo || claims["aud"] != "http://"+r.Host+"/token" {
				responder(w, 400, map[string]any{"error": "claims inesperadas", "claims": claims})
				return
			}
			responder(w, 200, map[string]any{"access_token": "acesso-fcm", "expires_in": 3600, "token_type": "Bearer"})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/projects/"):
			esperado := "/v1/projects/" + f.projectID + "/messages:send"
			if r.URL.Path != esperado {
				responder(w, 404, map[string]any{"error": map[string]any{"code": 404, "message": "projeto errado"}})
				return
			}
			dados, _ := io.ReadAll(r.Body)
			var corpo map[string]any
			_ = json.Unmarshal(dados, &corpo)
			mensagem, _ := corpo["message"].(map[string]any)
			token, _ := mensagem["token"].(string)
			f.mu.Lock()
			f.autenticacoes = append(f.autenticacoes, r.Header.Get("Authorization"))
			f.envios = append(f.envios, mensagem)
			f.mu.Unlock()
			switch token {
			case "token-nao-encontrado":
				responder(w, 404, map[string]any{"error": map[string]any{"code": 404, "status": "NOT_FOUND", "details": []map[string]any{{"errorCode": "UNREGISTERED"}}}})
			case "token-invalido-400":
				responder(w, 400, map[string]any{"error": map[string]any{"code": 400, "status": "INVALID_ARGUMENT", "message": "The registration token is not a valid FCM registration token"}})
			case "token-erro":
				responder(w, 500, map[string]any{"error": map[string]any{"code": 500, "status": "INTERNAL"}})
			default:
				responder(w, 200, map[string]any{"name": "projects/" + f.projectID + "/messages/1"})
			}
		default:
			responder(w, 404, map[string]any{"error": "rota desconhecida"})
		}
	}
}

func novoFCMTeste(t *testing.T, agora func() time.Time) (*ClienteFCM, *servidorFCMFake) {
	t.Helper()
	chave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gerar chave rsa: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(chave)
	if err != nil {
		t.Fatalf("marshal chave: %v", err)
	}
	pemChave := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	fake := &servidorFCMFake{chavePublica: &chave.PublicKey, clientEmail: "push@proj-teste.iam.gserviceaccount.com", projectID: "proj-teste"}
	srv := httptest.NewServer(fake.handler(t))
	t.Cleanup(srv.Close)
	conta := map[string]any{
		"type":         "service_account",
		"project_id":   "proj-teste",
		"client_email": fake.clientEmail,
		"private_key":  string(pemChave),
		"token_uri":    srv.URL + "/token",
	}
	dados, _ := json.Marshal(conta)
	caminho := filepath.Join(t.TempDir(), "firebase-sa.json")
	if err := os.WriteFile(caminho, dados, 0o600); err != nil {
		t.Fatalf("gravar conta de serviço: %v", err)
	}
	cliente, err := NovoClienteFCM(OpcoesFCM{ProjectID: "proj-teste", CaminhoConta: caminho, APIURL: srv.URL, HTTPClient: srv.Client(), Agora: agora})
	if err != nil {
		t.Fatalf("NovoClienteFCM: %v", err)
	}
	return cliente, fake
}

func TestClienteFCM(t *testing.T) {
	ctx := context.Background()
	agora := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	cliente, fake := novoFCMTeste(t, func() time.Time { return agora })
	if !cliente.Configurado() {
		t.Fatal("cliente FCM deveria estar configurado")
	}

	if err := cliente.Enviar(ctx, "token-1", "Novo agendamento", "Corte masculino — 04/01/2027 às 09:00", map[string]string{"rota": "/painel", "vazio": ""}); err != nil {
		t.Fatalf("Enviar: %v", err)
	}
	if len(fake.envios) != 1 {
		t.Fatalf("deveria ter 1 envio: %+v", fake.envios)
	}
	mensagem := fake.envios[0]
	if mensagem["token"] != "token-1" {
		t.Errorf("token inesperado: %v", mensagem["token"])
	}
	notificacao, _ := mensagem["notification"].(map[string]any)
	if notificacao["title"] != "Novo agendamento" || notificacao["body"] != "Corte masculino — 04/01/2027 às 09:00" {
		t.Errorf("notificação inesperada: %+v", notificacao)
	}
	dados, _ := mensagem["data"].(map[string]any)
	if dados["rota"] != "/painel" || len(dados) != 1 {
		t.Errorf("data inesperado: %+v", dados)
	}
	if fake.autenticacoes[0] != "Bearer acesso-fcm" {
		t.Errorf("Authorization inesperado: %q", fake.autenticacoes[0])
	}

	// Token OAuth é reutilizado dentro da validade.
	if err := cliente.Enviar(ctx, "token-2", "Oi", "Corpo", nil); err != nil {
		t.Fatalf("segundo Enviar: %v", err)
	}
	if fake.pedidosToken != 1 {
		t.Fatalf("token OAuth deveria ser reutilizado; pedidos = %d", fake.pedidosToken)
	}

	// Tokens recusados pelo FCM viram ErrTokenInvalido.
	if err := cliente.Enviar(ctx, "token-nao-encontrado", "Oi", "Corpo", nil); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("404 do FCM deveria ser ErrTokenInvalido: %v", err)
	}
	if err := cliente.Enviar(ctx, "token-invalido-400", "Oi", "Corpo", nil); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("400 INVALID_ARGUMENT deveria ser ErrTokenInvalido: %v", err)
	}
	var erroGenerico error = cliente.Enviar(ctx, "token-erro", "Oi", "Corpo", nil)
	if erroGenerico == nil || errors.Is(erroGenerico, ErrTokenInvalido) {
		t.Fatalf("500 do FCM deveria ser erro genérico: %v", erroGenerico)
	}

	// Depois de expirado o token OAuth, uma nova requisição é feita.
	agora = agora.Add(2 * time.Hour)
	if err := cliente.Enviar(ctx, "token-3", "Oi", "Corpo", nil); err != nil {
		t.Fatalf("Enviar após expirar token: %v", err)
	}
	if fake.pedidosToken != 2 {
		t.Fatalf("token OAuth expirado deveria ser renovado; pedidos = %d", fake.pedidosToken)
	}

	// NotificarUsuario com o cliente real + repositório fake: envia válidos e remove o inválido.
	repo := novoRepoTeste()
	_ = repo.Registrar(ctx, &Dispositivo{ID: "d1", UsuarioID: "u-1", Token: "token-ok", Plataforma: PlataformaAndroid})
	_ = repo.Registrar(ctx, &Dispositivo{ID: "d2", UsuarioID: "u-1", Token: "token-nao-encontrado", Plataforma: PlataformaIOS})
	svc := Novo(Dependencias{Dispositivos: repo, Enviador: cliente})
	if err := svc.NotificarUsuario(ctx, "u-1", "Título", "Corpo", map[string]string{"rota": "/painel"}); err != nil {
		t.Fatalf("NotificarUsuario real: %v", err)
	}
	repo.mu.Lock()
	_, ficouInvalido := repo.itens["token-nao-encontrado"]
	_, ficouValido := repo.itens["token-ok"]
	repo.mu.Unlock()
	if ficouInvalido || !ficouValido {
		t.Fatalf("repositório após notificação inesperado: inválido=%v válido=%v", ficouInvalido, ficouValido)
	}
}

func TestNovoClienteFCMValidacoes(t *testing.T) {
	if _, err := NovoClienteFCM(OpcoesFCM{}); err == nil {
		t.Fatal("sem caminho da conta deveria falhar")
	}
	if _, err := NovoClienteFCM(OpcoesFCM{CaminhoConta: filepath.Join(t.TempDir(), "nao-existe.json")}); err == nil {
		t.Fatal("arquivo inexistente deveria falhar")
	}
	dir := t.TempDir()
	invalido := filepath.Join(dir, "invalido.json")
	_ = os.WriteFile(invalido, []byte("nao e json"), 0o600)
	if _, err := NovoClienteFCM(OpcoesFCM{CaminhoConta: invalido}); err == nil {
		t.Fatal("json inválido deveria falhar")
	}
	semCampos := filepath.Join(dir, "sem.json")
	_ = os.WriteFile(semCampos, []byte(`{"project_id":"p"}`), 0o600)
	if _, err := NovoClienteFCM(OpcoesFCM{CaminhoConta: semCampos}); err == nil {
		t.Fatal("conta sem client_email/private_key deveria falhar")
	}
	chaveInvalida := filepath.Join(dir, "chave.json")
	_ = os.WriteFile(chaveInvalida, []byte(`{"project_id":"p","client_email":"a@b","private_key":"nao pem"}`), 0o600)
	if _, err := NovoClienteFCM(OpcoesFCM{CaminhoConta: chaveInvalida}); err == nil {
		t.Fatal("private_key inválida deveria falhar")
	}

	var vazio *ClienteFCM
	if vazio.Configurado() {
		t.Fatal("cliente nil não deveria estar configurado")
	}
	if err := vazio.Enviar(context.Background(), "t", "a", "b", nil); err == nil {
		t.Fatal("cliente nil deveria falhar no envio")
	}
}

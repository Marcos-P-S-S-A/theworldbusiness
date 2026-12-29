package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
)

func routerDeTeste(d Deps) http.Handler {
	return NewRouter(d)
}

func TestHealthz(t *testing.T) {
	h := routerDeTeste(Deps{})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, quer %d", rec.Code, http.StatusOK)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json inválido: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %q, quer %q", body["status"], "ok")
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("deveria devolver X-Request-ID")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("deveria devolver cabeçalhos de segurança")
	}
}

func TestReadyz(t *testing.T) {
	ok := routerDeTeste(Deps{Ready: func(context.Context) error { return nil }})
	rec := httptest.NewRecorder()
	ok.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz ok: status = %d", rec.Code)
	}

	falha := routerDeTeste(Deps{Ready: func(context.Context) error { return errors.New("db fora") }})
	rec = httptest.NewRecorder()
	falha.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz com falha: status = %d", rec.Code)
	}

	nilReady := routerDeTeste(Deps{})
	rec = httptest.NewRecorder()
	nilReady.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz sem dependência: status = %d", rec.Code)
	}
}

func TestRotaDesconhecidaEMetodoInvalido(t *testing.T) {
	h := routerDeTeste(Deps{})

	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/healthz", nil),
		httptest.NewRequest(http.MethodGet, "/v1/nao-existe", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s: status = %d, quer 404", req.Method, req.URL.Path, rec.Code)
		}
		errResp := estruturaErro(t, rec.Body.Bytes())
		if errResp.Erro.Codigo != "rota_nao_encontrada" {
			t.Fatalf("código = %q", errResp.Erro.Codigo)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("content-type = %q", ct)
		}
	}
}

func TestRotaProtegidaSemToken(t *testing.T) {
	h := routerDeTeste(Deps{Auth: &auth.Service{}})

	for _, cabecalho := range []string{"", "Token abc", "Bearer ", "Basic dXNlcjpwYXNz"} {
		req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		if cabecalho != "" {
			req.Header.Set("Authorization", cabecalho)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("Authorization %q: status = %d, quer 401; corpo %s", cabecalho, rec.Code, rec.Body.String())
		}
		errResp := estruturaErro(t, rec.Body.Bytes())
		if errResp.Erro.Codigo != "token_ausente" {
			t.Fatalf("Authorization %q: código = %q", cabecalho, errResp.Erro.Codigo)
		}
	}
}

func TestRotaProtegidaSemServicoDeAuth(t *testing.T) {
	h := routerDeTeste(Deps{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/empresa", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, quer 503", rec.Code)
	}
}

func TestPreflightCORS(t *testing.T) {
	h := routerDeTeste(Deps{FrontendURL: "https://app.theworldbusiness.com.br/"})

	permitida := httptest.NewRequest(http.MethodOptions, "/v1/agentes", nil)
	permitida.Header.Set("Origin", "https://app.theworldbusiness.com.br")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, permitida)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight: status = %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.theworldbusiness.com.br" {
		t.Fatalf("allow-origin = %q", got)
	}

	outraOrigem := httptest.NewRequest(http.MethodOptions, "/v1/agentes", nil)
	outraOrigem.Header.Set("Origin", "https://site-malicioso.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, outraOrigem)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("origem não configurada não pode receber Allow-Origin")
	}

	// Widget público (área do cliente): o app web manda o Bearer da sessão mesmo
	// sem precisar, então o preflight precisa liberar Authorization.
	for _, caminho := range []string{"/v1/widget/abc/horarios", "/v1/widget/abc/mensagens", "/v1/widget/abc/agendamentos"} {
		preflight := httptest.NewRequest(http.MethodOptions, caminho, nil)
		preflight.Header.Set("Origin", "https://app.theworldbusiness.com.br")
		preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
		preflight.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, preflight)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("preflight widget %s: status = %d", caminho, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
			t.Fatalf("preflight widget %s: allow-origin = %q", caminho, got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") {
			t.Fatalf("preflight widget %s: allow-headers = %q (falta Authorization)", caminho, got)
		}
	}
}

func TestJSONInvalido(t *testing.T) {
	h := routerDeTeste(Deps{Auth: &auth.Service{}})

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"a@b.com","campo_desconhecido":1}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("campo desconhecido: status = %d, quer 400", rec.Code)
	}
	if errResp := estruturaErro(t, rec.Body.Bytes()); errResp.Erro.Codigo != "json_invalido" {
		t.Fatalf("código = %q", errResp.Erro.Codigo)
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"a@b.com"}{"email":"x"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("dois objetos: status = %d, quer 400", rec.Code)
	}
}

type erroResp struct {
	Erro struct {
		Codigo   string            `json:"codigo"`
		Mensagem string            `json:"mensagem"`
		Campos   map[string]string `json:"campos"`
	} `json:"erro"`
}

func estruturaErro(t *testing.T, corpo []byte) erroResp {
	t.Helper()
	var resp erroResp
	if err := json.Unmarshal(corpo, &resp); err != nil {
		t.Fatalf("envelope de erro inválido (%v): %s", err, corpo)
	}
	if resp.Erro.Codigo == "" || resp.Erro.Mensagem == "" {
		t.Fatalf("envelope de erro incompleto: %s", corpo)
	}
	return resp
}

package httpapi_test

import (
	"bytes"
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

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/database"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/httpapi"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/llm"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/motor"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
)

type mensagemRecebida struct {
	Papel    string `json:"role"`
	Conteudo string `json:"content"`
}

type chatRecebido struct {
	Modelo    string             `json:"model"`
	Mensagens []mensagemRecebida `json:"messages"`
	Stream    bool               `json:"stream"`
}

type ollamaFake struct {
	mu       sync.Mutex
	ultimo   chatRecebido
	chamadas int
	resposta string
	falhar   bool
}

func (o *ollamaFake) definir(resposta string, falhar bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.resposta = resposta
	o.falhar = falhar
}

func (o *ollamaFake) estado() (chatRecebido, int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.ultimo, o.chamadas
}

func (o *ollamaFake) handler(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/tags":
		_, _ = w.Write([]byte(`{"models":[{"name":"modelo-teste"}]}`))
	case "/api/chat":
		var req chatRecebido
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "json invalido", http.StatusBadRequest)
			return
		}
		o.mu.Lock()
		o.ultimo = req
		o.chamadas++
		falhar, resposta := o.falhar, o.resposta
		o.mu.Unlock()
		if falhar {
			http.Error(w, "ollama indisponivel", http.StatusServiceUnavailable)
			return
		}
		corpo, _ := json.Marshal(map[string]any{
			"model":   req.Modelo,
			"message": map[string]string{"role": "assistant", "content": resposta},
			"done":    true,
		})
		_, _ = w.Write(corpo)
	default:
		http.NotFound(w, r)
	}
}

// gerarPDFSimples monta um PDF 1.4 de uma página com um texto em Helvetica.
func gerarPDFSimples(texto string) []byte {
	stream := "BT /F1 12 Tf 20 100 Td (" + texto + ") Tj ET"
	objetos := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, len(objetos))
	for i, obj := range objetos {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(objetos)+1)
	b.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objetos)+1, xref)
	return b.Bytes()
}

// TestAPIComPostgresMotorLLM valida o motor com o cliente real do Ollama
// (apontado para um servidor falso) de ponta a ponta: prompt com regras, catálogo
// e manual PDF extraído; fallback determinístico em falha e em resposta inventada.
func TestAPIComPostgresMotorLLM(t *testing.T) {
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

	fake := &ollamaFake{}
	servidorOllama := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer servidorOllama.Close()
	fake.definir("Temos o Corte Degradê por R$ 45,00.", false)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	st := store.Novo(pool)
	authSvc, err := auth.Novo(st.Auth(), auth.Opcoes{Secret: "segredo-de-integracao-llm"})
	if err != nil {
		t.Fatalf("auth.Novo: %v", err)
	}
	empresaSvc := empresa.Novo(st.Empresas())
	assinaturaSvc := assinatura.Novo(assinatura.Dependencias{
		Repo:       st.Assinaturas(),
		Pagamentos: st.Assinaturas(),
		Eventos:    st.Webhooks(),
	})
	agenteSvc := agente.Novo(st.Agentes(), empresaSvc, assinaturaSvc)
	catalogoSvc := catalogo.Novo(st.Catalogo(), agenteSvc)
	respondedor := motor.NovoLLM(llm.Novo(servidorOllama.URL, "modelo-teste", llm.ComTentativas(1, 0)), logger)
	motorSvc := motor.Novo(agenteSvc, catalogoSvc, respondedor)

	handler := httpapi.NewRouter(httpapi.Deps{
		Logger:      logger,
		Ready:       st.Ping,
		Auth:        authSvc,
		Empresa:     empresaSvc,
		Agente:      agenteSvc,
		Catalogo:    catalogoSvc,
		Assinatura:  assinaturaSvc,
		Motor:       motorSvc,
		FrontendURL: "https://app.theworldbusiness.com.br",
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	c := &cliente{t: t, srv: srv}

	// Conta, empresa, agente e catálogo
	sessao := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
		"nome": "Ana Souza", "email": "ana.llm@exemplo.com", "senha": "senha-forte-1",
	}, "", http.StatusCreated))
	token := sessao.AccessToken
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome: "Barbearia do Zé", SegmentoCNAE: "9602-5/01", Estado: "SP", Municipios: []string{"São Paulo"},
	}, token, http.StatusOK)
	ag := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), token, http.StatusCreated))
	duracao30 := 30
	c.exigir(http.MethodPost, "/v1/agentes/"+ag.ID+"/catalogo", catalogo.Entrada{
		Nome: "Corte Degradê", Tipo: catalogo.TipoServico, PrecoCentavos: 4500, Duracao: &duracao30,
	}, token, http.StatusCreated)

	// Manual PDF com instrução que precisa chegar ao prompt do modelo
	pdf := gerarPDFSimples("Manual da Barbearia: sabado somente ate 12h.")
	status, dados := c.multipart("PUT", "/v1/agentes/"+ag.ID+"/manual", "arquivo", "manual.pdf", pdf, token)
	if status != http.StatusNoContent {
		t.Fatalf("upload do manual: status = %d; corpo: %s", status, dados)
	}

	teste := func(mensagem string) string {
		t.Helper()
		corpo := c.exigir(http.MethodPost, "/v1/agentes/"+ag.ID+"/teste", map[string]string{"mensagem": mensagem}, token, http.StatusOK)
		return decodificar[motor.Resposta](t, corpo).Resposta
	}

	// 1. Resposta vinda do LLM (cliente Ollama real contra o servidor falso)
	resposta := teste("Quanto custa o corte degradê?")
	if resposta != "Temos o Corte Degradê por R$ 45,00." {
		t.Fatalf("resposta do LLM = %q", resposta)
	}
	recebido, chamadas := fake.estado()
	if chamadas != 1 {
		t.Fatalf("chamadas ao Ollama = %d, quer 1", chamadas)
	}
	if recebido.Modelo != "modelo-teste" || recebido.Stream || len(recebido.Mensagens) != 2 {
		t.Fatalf("requisição ao Ollama inesperada: %+v", recebido)
	}
	sistema := recebido.Mensagens[0]
	if sistema.Papel != "system" {
		t.Fatalf("primeira mensagem deveria ser system: %q", sistema.Papel)
	}
	for _, trecho := range []string{
		"Você é Bia, assistente virtual de Barbearia do Zé.",
		"- Corte Degradê — serviço — R$ 45,00 — duração: 30 min",
		"Nunca prometa desconto.",
		"Manual da Barbearia: sabado somente ate 12h.",
		"https://wa.me/5511988887777",
		"Segunda-feira: 09:00 às 18:00",
	} {
		if !strings.Contains(sistema.Conteudo, trecho) {
			t.Errorf("prompt do sistema deveria conter %q:\n%s", trecho, sistema.Conteudo)
		}
	}
	if ultima := recebido.Mensagens[1]; ultima.Papel != "user" || ultima.Conteudo != "Quanto custa o corte degradê?" {
		t.Fatalf("mensagem do usuário inesperada: %+v", ultima)
	}

	// 2. Saudação inicial continua determinística e não chama o LLM
	saudacao := teste("")
	if !strings.Contains(saudacao, "Olá! Sou Bia") || !strings.Contains(saudacao, "Corte Degradê: R$ 45,00") {
		t.Fatalf("saudação inesperada: %q", saudacao)
	}
	if _, chamadas = fake.estado(); chamadas != 1 {
		t.Fatalf("saudação não deveria chamar o LLM: chamadas = %d", chamadas)
	}

	// 3. Ollama fora do ar → fallback determinístico
	fake.definir("", true)
	fallback := teste("Quanto custa o corte degradê?")
	for _, trecho := range []string{"Corte Degradê: R$ 45,00", "duração: 30 min"} {
		if !strings.Contains(fallback, trecho) {
			t.Errorf("fallback deveria conter %q: %q", trecho, fallback)
		}
	}

	// 4. Resposta do modelo com preço inventado → descartada e fallback determinístico
	fake.definir("O corte agora custa R$ 10,00!", false)
	descartada := teste("Quanto custa o corte degradê?")
	if strings.Contains(descartada, "R$ 10,00") || !strings.Contains(descartada, "Corte Degradê: R$ 45,00") {
		t.Fatalf("resposta com preço inventado deveria cair no determinístico: %q", descartada)
	}
}

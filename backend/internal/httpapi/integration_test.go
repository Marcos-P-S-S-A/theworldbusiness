package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/database"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/httpapi"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/motor"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

type cliente struct {
	t   *testing.T
	srv *httptest.Server
}

func (c *cliente) requisitar(metodo, caminho, contentType string, corpo []byte, token string) (int, []byte) {
	c.t.Helper()
	var leitor io.Reader
	if corpo != nil {
		leitor = bytes.NewReader(corpo)
	}
	req, err := http.NewRequest(metodo, c.srv.URL+caminho, leitor)
	if err != nil {
		c.t.Fatalf("montar requisição %s %s: %v", metodo, caminho, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.srv.Client().Do(req)
	if err != nil {
		c.t.Fatalf("executar %s %s: %v", metodo, caminho, err)
	}
	defer resp.Body.Close()
	dados, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("ler resposta de %s %s: %v", metodo, caminho, err)
	}
	return resp.StatusCode, dados
}

func (c *cliente) json(metodo, caminho string, corpo any, token string) (int, []byte) {
	c.t.Helper()
	if corpo == nil {
		return c.requisitar(metodo, caminho, "", nil, token)
	}
	dados, err := json.Marshal(corpo)
	if err != nil {
		c.t.Fatalf("serializar corpo de %s %s: %v", metodo, caminho, err)
	}
	return c.requisitar(metodo, caminho, "application/json", dados, token)
}

func (c *cliente) exigir(metodo, caminho string, corpo any, token string, status int) []byte {
	c.t.Helper()
	obtido, dados := c.json(metodo, caminho, corpo, token)
	if obtido != status {
		c.t.Fatalf("%s %s: status = %d, quer %d; corpo: %s", metodo, caminho, obtido, status, dados)
	}
	return dados
}

func (c *cliente) multipart(metodo, caminho, campo, nomeArquivo string, conteudo []byte, token string) (int, []byte) {
	c.t.Helper()
	var corpo bytes.Buffer
	escritor := multipart.NewWriter(&corpo)
	parte, err := escritor.CreateFormFile(campo, nomeArquivo)
	if err != nil {
		c.t.Fatalf("multipart: %v", err)
	}
	if _, err := parte.Write(conteudo); err != nil {
		c.t.Fatalf("multipart: %v", err)
	}
	if err := escritor.Close(); err != nil {
		c.t.Fatalf("multipart: %v", err)
	}
	return c.requisitar(metodo, caminho, escritor.FormDataContentType(), corpo.Bytes(), token)
}

func decodificar[T any](t *testing.T, corpo []byte) T {
	t.Helper()
	var valor T
	if err := json.Unmarshal(corpo, &valor); err != nil {
		t.Fatalf("json inválido (%v): %s", err, corpo)
	}
	return valor
}

type envelopeErro struct {
	Erro struct {
		Codigo   string            `json:"codigo"`
		Mensagem string            `json:"mensagem"`
		Campos   map[string]string `json:"campos"`
	} `json:"erro"`
}

func exigirErro(t *testing.T, status int, corpo []byte, statusEsperado int, codigo string, campos ...string) {
	t.Helper()
	if status != statusEsperado {
		t.Fatalf("status = %d, quer %d; corpo: %s", status, statusEsperado, corpo)
	}
	var env envelopeErro
	if err := json.Unmarshal(corpo, &env); err != nil {
		t.Fatalf("envelope de erro inválido: %s", corpo)
	}
	if env.Erro.Codigo != codigo {
		t.Fatalf("código = %q, quer %q; corpo: %s", env.Erro.Codigo, codigo, corpo)
	}
	if env.Erro.Mensagem == "" {
		t.Fatalf("mensagem vazia no erro: %s", corpo)
	}
	for _, campo := range campos {
		if env.Erro.Campos[campo] == "" {
			t.Fatalf("faltou erro do campo %q; campos: %+v", campo, env.Erro.Campos)
		}
	}
}

func exigirErroEm(t *testing.T, metodo, caminho string, corpo any, token string, c *cliente, statusEsperado int, codigo string, campos ...string) {
	t.Helper()
	status, dados := c.json(metodo, caminho, corpo, token)
	exigirErro(t, status, dados, statusEsperado, codigo, campos...)
}

type listaAgentes struct {
	Agentes []agente.Agente `json:"agentes"`
}

type listaItens struct {
	Itens []catalogo.Item `json:"itens"`
}

type listaPlanos struct {
	Planos []assinatura.Plano `json:"planos"`
}

func entradaAgenteValida() agente.Entrada {
	return agente.Entrada{
		Nome:                  "Bia",
		Apresentacao:          "Atendimento da Barbearia do Zé",
		NomeResponsavel:       "Ana Souza",
		WhatsAppResponsavel:   "(11) 99999-0000",
		WhatsAppTransferencia: "+55 (11) 98888-7777",
		Regras: agente.Regras{
			RealizaAgendamentos: true,
			Modalidades:         []string{agente.ModalidadeLocalAtendimento, agente.ModalidadeVaiAteCliente},
			GerenciaAgenda:      true,
			DiasFuncionamento:   []int{0, 1, 2, 3, 4},
			HorariosPorDia: map[string]agente.HorarioDia{
				"0": {Abertura: "09:00", Fechamento: "18:00", IntervaloInicio: "12:00", IntervaloFim: "13:00"},
				"1": {Abertura: "09:00", Fechamento: "18:00"},
				"2": {Abertura: "09:00", Fechamento: "18:00"},
				"3": {Abertura: "09:00", Fechamento: "18:00"},
				"4": {Abertura: "09:00", Fechamento: "18:00"},
			},
			VendeProdutos: true,
			TiposProduto:  []string{agente.TipoProdutoFisico, agente.TipoProdutoVirtual},
			RegrasLimite:  "Nunca prometa desconto. Encaminhe dúvidas de pagamento ao responsável.",
		},
	}
}

func TestAPIComPostgres(t *testing.T) {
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

	st := store.Novo(pool)
	authSvc, err := auth.Novo(st.Auth(), auth.Opcoes{Secret: "segredo-de-integracao"})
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
	motorSvc := motor.Novo(agenteSvc, catalogoSvc, nil)

	handler := httpapi.NewRouter(httpapi.Deps{
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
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

	// Infraestrutura
	c.exigir(http.MethodGet, "/healthz", nil, "", http.StatusOK)
	c.exigir(http.MethodGet, "/readyz", nil, "", http.StatusOK)

	// Planos públicos (mensal R$ 199,90 / anual R$ 149,90 por mês, pago pelo ano)
	planos := decodificar[listaPlanos](t, c.exigir(http.MethodGet, "/v1/planos", nil, "", http.StatusOK)).Planos
	if len(planos) != 2 {
		t.Fatalf("esperava 2 planos, veio %+v", planos)
	}
	if planos[0].Codigo != "mensal" || planos[0].PrecoCentavos != 19990 || planos[0].PeriodicidadeMeses != 1 {
		t.Fatalf("plano mensal inesperado: %+v", planos[0])
	}
	if planos[1].Codigo != "anual" || planos[1].PrecoCentavos != 179880 || planos[1].PeriodicidadeMeses != 12 {
		t.Fatalf("plano anual inesperado: %+v", planos[1])
	}

	// Cadastro e validações de entrada
	exigirErroEm(t, http.MethodPost, "/v1/auth/registro", map[string]string{"nome": "", "email": "sem-arroba", "senha": "123"}, "", c,
		http.StatusUnprocessableEntity, "validacao", "nome", "email", "senha")
	s1 := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
		"nome": " Ana Souza ", "email": "Ana@Exemplo.COM", "senha": "senha-forte-1",
	}, "", http.StatusCreated))
	if s1.Usuario.Email != "ana@exemplo.com" || s1.Usuario.Nome != "Ana Souza" || s1.Usuario.Papel != auth.PapelEmpresario {
		t.Fatalf("usuário registrado inesperado: %+v", s1.Usuario)
	}
	if s1.AccessToken == "" || s1.RefreshToken == "" || !s1.ExpiraEm.After(time.Now()) {
		t.Fatalf("sessão incompleta: %+v", s1)
	}
	exigirErroEm(t, http.MethodPost, "/v1/auth/registro", map[string]string{
		"nome": "Outra", "email": "ANA@exemplo.com", "senha": "senha-forte-2",
	}, "", c, http.StatusConflict, "email_em_uso")

	// Login e /v1/me
	exigirErroEm(t, http.MethodPost, "/v1/auth/login", map[string]string{"email": "ana@exemplo.com", "senha": "errada"}, "", c,
		http.StatusUnauthorized, "credenciais_invalidas")
	exigirErroEm(t, http.MethodPost, "/v1/auth/login", map[string]string{"email": "ninguem@exemplo.com", "senha": "senha-forte-1"}, "", c,
		http.StatusUnauthorized, "credenciais_invalidas")
	login := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/login", map[string]string{
		"email": "ANA@exemplo.com", "senha": "senha-forte-1",
	}, "", http.StatusOK))

	exigirErroEm(t, http.MethodGet, "/v1/me", nil, "", c, http.StatusUnauthorized, "token_ausente")
	exigirErroEm(t, http.MethodGet, "/v1/me", nil, "token-qualquer", c, http.StatusUnauthorized, "token_invalido")
	perfil := decodificar[auth.Usuario](t, c.exigir(http.MethodGet, "/v1/me", nil, login.AccessToken, http.StatusOK))
	if perfil.ID != s1.Usuario.ID || perfil.Email != "ana@exemplo.com" || perfil.SenhaHash != "" {
		t.Fatalf("perfil inesperado: %+v", perfil)
	}
	// O hash de senha nunca deve ser serializado.
	if strings.Contains(string(c.exigir(http.MethodGet, "/v1/me", nil, login.AccessToken, http.StatusOK)), "senha") {
		t.Fatal("resposta de /v1/me não deveria expor a senha")
	}

	token1 := login.AccessToken
	agenteID := ""

	// Empresa (passo 1): ainda não cadastrada
	exigirErroEm(t, http.MethodGet, "/v1/empresa", nil, token1, c, http.StatusNotFound, "empresa_nao_encontrada")
	exigirErroEm(t, http.MethodPost, "/v1/agentes", entradaAgenteValida(), token1, c, http.StatusConflict, "empresa_nao_cadastrada")
	exigirErroEm(t, http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome: "Barbearia do Zé", Estado: "XX", SegmentoCNAE: "abc",
	}, token1, c, http.StatusUnprocessableEntity, "validacao", "estado", "segmento_cnae")

	empresaCriada := decodificar[empresa.Empresa](t, c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome:         "  Barbearia do Zé ",
		SegmentoCNAE: "9602-5/01",
		Estado:       "sp",
		Municipios:   []string{" São Paulo ", "São Paulo", ""},
	}, token1, http.StatusOK))
	if empresaCriada.ID == "" || empresaCriada.Nome != "Barbearia do Zé" || empresaCriada.Estado != "SP" ||
		empresaCriada.SegmentoCNAE != "9602-5/01" || len(empresaCriada.Municipios) != 1 || empresaCriada.Municipios[0] != "São Paulo" {
		t.Fatalf("empresa criada inesperada: %+v", empresaCriada)
	}
	empresaObtida := decodificar[empresa.Empresa](t, c.exigir(http.MethodGet, "/v1/empresa", nil, token1, http.StatusOK))
	if empresaObtida.ID != empresaCriada.ID {
		t.Fatalf("empresa obtida difere: %+v", empresaObtida)
	}

	// Agentes: criação com regras do wizard + canal widget padrão
	invalida := entradaAgenteValida()
	invalida.Nome = ""
	invalida.Regras.Modalidades = nil
	exigirErroEm(t, http.MethodPost, "/v1/agentes", invalida, token1, c,
		http.StatusUnprocessableEntity, "validacao", "nome", "regras.modalidades")
	criado := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), token1, http.StatusCreated))
	agenteID = criado.ID
	if agenteID == "" || criado.Status != agente.StatusRascunho || criado.EmpresaID != empresaCriada.ID {
		t.Fatalf("agente criado inesperado: %+v", criado)
	}
	if len(criado.Regras.Modalidades) != 2 || len(criado.Regras.DiasFuncionamento) != 5 ||
		criado.Regras.HorariosPorDia["0"].IntervaloInicio != "12:00" || criado.Regras.RegrasLimite == "" {
		t.Fatalf("regras não persistidas: %+v", criado.Regras)
	}
	var totalCanais int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM canais WHERE agente_id = $1 AND tipo = 'widget' AND status = 'conectado'`, agenteID).Scan(&totalCanais); err != nil {
		t.Fatalf("consultar canais: %v", err)
	}
	if totalCanais != 1 {
		t.Fatalf("agente deveria nascer com 1 canal widget conectado; veio %d", totalCanais)
	}
	var aberturaBanco string
	if err := pool.QueryRow(ctx, `SELECT horarios_por_dia->'0'->>'abertura' FROM agente_regras WHERE agente_id = $1`, agenteID).Scan(&aberturaBanco); err != nil {
		t.Fatalf("consultar horários: %v", err)
	}
	if aberturaBanco != "09:00" {
		t.Fatalf("horário da segunda no banco = %q", aberturaBanco)
	}

	lista := decodificar[listaAgentes](t, c.exigir(http.MethodGet, "/v1/agentes", nil, token1, http.StatusOK)).Agentes
	if len(lista) != 1 || lista[0].ID != agenteID {
		t.Fatalf("listagem de agentes inesperada: %+v", lista)
	}
	exigirErroEm(t, http.MethodGet, "/v1/agentes/"+uid.Novo(), nil, token1, c, http.StatusNotFound, "agente_nao_encontrado")

	// Atualização parcial das regras (desliga agendamentos e limpa níveis inferiores)
	entradaAtualizada := entradaAgenteValida()
	entradaAtualizada.Nome = "Bia Atualizada"
	entradaAtualizada.Regras.RealizaAgendamentos = false
	atualizado := decodificar[agente.Agente](t, c.exigir(http.MethodPut, "/v1/agentes/"+agenteID, entradaAtualizada, token1, http.StatusOK))
	if atualizado.Nome != "Bia Atualizada" || atualizado.Regras.RealizaAgendamentos ||
		len(atualizado.Regras.Modalidades) != 0 || len(atualizado.Regras.DiasFuncionamento) != 0 {
		t.Fatalf("atualização de regras inesperada: %+v", atualizado)
	}
	// Reabilita agendamentos para o restante do fluxo (serviço exige agendamentos).
	c.exigir(http.MethodPut, "/v1/agentes/"+agenteID, entradaAgenteValida(), token1, http.StatusOK)

	// Catálogo
	duracao30 := 30
	corte := decodificar[catalogo.Item](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Corte Degradê", Tipo: catalogo.TipoServico, PrecoCentavos: 4500, Duracao: &duracao30,
	}, token1, http.StatusCreated))
	if corte.ID == "" || corte.NomeNormalizado != "corte degrade" || corte.DuracaoUnidade != catalogo.UnidadeMinuto || !corte.Ativo {
		t.Fatalf("item de serviço inesperado: %+v", corte)
	}

	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "CORTE DEGRADE!", Tipo: catalogo.TipoServico, PrecoCentavos: 5000, Duracao: &duracao30,
	}, token1, c, http.StatusConflict, "nome_duplicado")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Corte sem duração", Tipo: catalogo.TipoServico, PrecoCentavos: 5000,
	}, token1, c, http.StatusUnprocessableEntity, "validacao", "duracao")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Imóvel", Tipo: catalogo.TipoImovel, PrecoCentavos: 35000000,
	}, token1, c, http.StatusUnprocessableEntity, "validacao", "tipo")

	duracao7 := 7
	curso := decodificar[catalogo.Item](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Curso de Barba", Tipo: catalogo.TipoProdutoVirtual, PrecoCentavos: 9970, Duracao: &duracao7,
		DuracaoUnidade: catalogo.UnidadeDia, Link: "https://exemplo.com/curso",
	}, token1, http.StatusCreated))
	if curso.ID == "" || curso.DuracaoUnidade != catalogo.UnidadeDia || curso.Link != "https://exemplo.com/curso" {
		t.Fatalf("item virtual inesperado: %+v", curso)
	}

	itens := decodificar[listaItens](t, c.exigir(http.MethodGet, "/v1/agentes/"+agenteID+"/catalogo", nil, token1, http.StatusOK)).Itens
	if len(itens) != 2 {
		t.Fatalf("catálogo deveria ter 2 itens: %+v", itens)
	}

	// Chat de teste (motor determinístico)
	teste := func(mensagem string) string {
		t.Helper()
		dados := c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/teste", map[string]string{"mensagem": mensagem}, token1, http.StatusOK)
		return decodificar[motor.Resposta](t, dados).Resposta
	}
	saudacao := teste("")
	for _, trecho := range []string{"Olá! Sou Bia", "Barbearia do Zé", "Corte Degradê: R$ 45,00", "Curso de Barba: R$ 99,70", "https://wa.me/5511988887777"} {
		if !strings.Contains(saudacao, trecho) {
			t.Errorf("saudação deveria conter %q:\n%s", trecho, saudacao)
		}
	}
	orcamento := teste("Quanto custa o corte degradê?")
	for _, trecho := range []string{"Corte Degradê: R$ 45,00", "duração: 30 min"} {
		if !strings.Contains(orcamento, trecho) {
			t.Errorf("orçamento deveria conter %q:\n%s", trecho, orcamento)
		}
	}
	tabela := teste("Quais os valores?")
	if !strings.Contains(tabela, "Curso de Barba: R$ 99,70") {
		t.Errorf("tabela de preços inesperada:\n%s", tabela)
	}
	humano := teste("Quero falar com um atendente")
	if !strings.Contains(humano, "https://wa.me/5511988887777") {
		t.Errorf("transferência humana inesperada:\n%s", humano)
	}

	// Atualizar item do catálogo (preço/ativo) reflete no chat
	desativar := false
	cursoAtualizado := decodificar[catalogo.Item](t, c.exigir(http.MethodPut, "/v1/catalogo/"+curso.ID, catalogo.Entrada{
		Nome: "Curso de Barba Premium", Tipo: catalogo.TipoProdutoVirtual, PrecoCentavos: 12970, Duracao: &duracao7,
		DuracaoUnidade: catalogo.UnidadeDia, Ativo: &desativar,
	}, token1, http.StatusOK))
	if cursoAtualizado.Nome != "Curso de Barba Premium" || cursoAtualizado.Ativo || cursoAtualizado.PrecoCentavos != 12970 {
		t.Fatalf("item atualizado inesperado: %+v", cursoAtualizado)
	}
	if strings.Contains(teste(""), "Curso de Barba Premium") {
		t.Error("item inativo não deveria aparecer na saudação")
	}

	// Manual PDF (10 MB, magic bytes %PDF-)
	metodoPut := http.MethodPut
	status, dados := c.multipart("PUT", "/v1/agentes/"+agenteID+"/manual", "arquivo", "nao-e-pdf.pdf", []byte("texto comum"), token1)
	exigirErro(t, status, dados, http.StatusUnprocessableEntity, "validacao", "arquivo")

	pdf := []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")
	status, dados = c.multipart(metodoPut, "/v1/agentes/"+agenteID+"/manual", "arquivo", "Manual da Barbearia.pdf", pdf, token1)
	if status != http.StatusNoContent {
		t.Fatalf("upload do manual: status = %d; corpo: %s", status, dados)
	}
	var nomeManual string
	var tamanhoManual int
	if err := pool.QueryRow(ctx, `SELECT manual_pdf_nome, octet_length(manual_pdf) FROM agentes WHERE id = $1`, agenteID).Scan(&nomeManual, &tamanhoManual); err != nil {
		t.Fatalf("consultar manual: %v", err)
	}
	if nomeManual != "Manual da Barbearia.pdf" || tamanhoManual != len(pdf) {
		t.Fatalf("manual salvo inesperado: nome=%q tamanho=%d", nomeManual, tamanhoManual)
	}
	manualObtido := decodificar[agente.Agente](t, c.exigir(http.MethodGet, "/v1/agentes/"+agenteID, nil, token1, http.StatusOK))
	if manualObtido.ManualPDFNome != "Manual da Barbearia.pdf" {
		t.Fatalf("nome do manual não voltou no agente: %+v", manualObtido)
	}
	c.exigir(http.MethodDelete, "/v1/agentes/"+agenteID+"/manual", nil, token1, http.StatusNoContent)
	var manualNulo *string
	if err := pool.QueryRow(ctx, `SELECT manual_pdf_nome FROM agentes WHERE id = $1 AND manual_pdf IS NULL`, agenteID).Scan(&manualNulo); err != nil {
		t.Fatalf("manual deveria ter sido removido: %v", err)
	}

	// Assinatura e gating da publicação
	exigirErroEm(t, http.MethodGet, "/v1/agentes/"+agenteID+"/assinatura", nil, token1, c, http.StatusNotFound, "assinatura_nao_encontrada")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/publicar", nil, token1, c, http.StatusPaymentRequired, "assinatura_inativa")

	// Simula cobrança aprovada (a ativação via Efí Pay fica na demanda 4.1.1-6).
	if _, err := pool.Exec(ctx, `
		INSERT INTO assinaturas (id, agente_id, plano, status, inicio_em, fim_em)
		VALUES ($1, $2, 'mensal', 'ativa', now(), now() + interval '30 days')`, uid.Novo(), agenteID); err != nil {
		t.Fatalf("inserir assinatura ativa: %v", err)
	}
	assinaturaAtual := decodificar[assinatura.Assinatura](t, c.exigir(http.MethodGet, "/v1/agentes/"+agenteID+"/assinatura", nil, token1, http.StatusOK))
	if assinaturaAtual.Status != assinatura.StatusAtiva || assinaturaAtual.Plano != "mensal" {
		t.Fatalf("assinatura inesperada: %+v", assinaturaAtual)
	}
	publicado := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/publicar", nil, token1, http.StatusOK))
	if publicado.Status != agente.StatusPublicado {
		t.Fatalf("agente deveria estar publicado: %+v", publicado)
	}
	var statusBanco string
	if err := pool.QueryRow(ctx, `SELECT status FROM agentes WHERE id = $1`, agenteID).Scan(&statusBanco); err != nil || statusBanco != agente.StatusPublicado {
		t.Fatalf("status no banco = %q, err = %v", statusBanco, err)
	}
	despublicado := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/despublicar", nil, token1, http.StatusOK))
	if despublicado.Status != agente.StatusRascunho {
		t.Fatalf("agente deveria voltar a rascunho: %+v", despublicado)
	}

	// Isolamento entre usuários (multi-tenant)
	s2 := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
		"nome": "Bruno Lima", "email": "bruno@exemplo.com", "senha": "senha-forte-2",
	}, "", http.StatusCreated))
	token2 := s2.AccessToken
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{Nome: "Oficina do Bruno", Estado: "RJ"}, token2, http.StatusOK)
	if agentesDo2 := decodificar[listaAgentes](t, c.exigir(http.MethodGet, "/v1/agentes", nil, token2, http.StatusOK)).Agentes; len(agentesDo2) != 0 {
		t.Fatalf("usuário 2 não pode ver agentes do usuário 1: %+v", agentesDo2)
	}
	exigirErroEm(t, http.MethodGet, "/v1/agentes/"+agenteID, nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodPut, "/v1/agentes/"+agenteID, entradaAgenteValida(), token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodDelete, "/v1/agentes/"+agenteID, nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/teste", map[string]string{"mensagem": "oi"}, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/publicar", nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/despublicar", nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodGet, "/v1/agentes/"+agenteID+"/catalogo", nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Intruso", Tipo: catalogo.TipoServico, PrecoCentavos: 100, Duracao: &duracao30,
	}, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodPut, "/v1/catalogo/"+corte.ID, catalogo.Entrada{
		Nome: "Intruso", Tipo: catalogo.TipoServico, PrecoCentavos: 100, Duracao: &duracao30,
	}, token2, c, http.StatusNotFound, "item_nao_encontrado")
	exigirErroEm(t, http.MethodDelete, "/v1/catalogo/"+corte.ID, nil, token2, c, http.StatusNotFound, "item_nao_encontrado")
	exigirErroEm(t, http.MethodGet, "/v1/agentes/"+agenteID+"/assinatura", nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")
	status, dados = c.multipart(http.MethodPut, "/v1/agentes/"+agenteID+"/manual", "arquivo", "manual.pdf", pdf, token2)
	exigirErro(t, status, dados, http.StatusNotFound, "agente_nao_encontrado")
	exigirErroEm(t, http.MethodDelete, "/v1/agentes/"+agenteID+"/manual", nil, token2, c, http.StatusNotFound, "agente_nao_encontrado")

	// Refresh rotativo e logout
	sessaoRenovada := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/refresh", map[string]string{
		"refresh_token": login.RefreshToken,
	}, "", http.StatusOK))
	if sessaoRenovada.RefreshToken == login.RefreshToken || sessaoRenovada.AccessToken == "" {
		t.Fatalf("refresh deveria rotacionar os tokens: %+v", sessaoRenovada)
	}
	exigirErroEm(t, http.MethodPost, "/v1/auth/refresh", map[string]string{"refresh_token": login.RefreshToken}, "", c,
		http.StatusUnauthorized, "refresh_invalido")
	exigirErroEm(t, http.MethodPost, "/v1/auth/refresh", map[string]string{"refresh_token": "desconhecido"}, "", c,
		http.StatusUnauthorized, "refresh_invalido")
	c.exigir(http.MethodGet, "/v1/me", nil, sessaoRenovada.AccessToken, http.StatusOK)

	c.exigir(http.MethodPost, "/v1/auth/logout", map[string]string{"refresh_token": sessaoRenovada.RefreshToken}, "", http.StatusNoContent)
	c.exigir(http.MethodPost, "/v1/auth/logout", map[string]string{"refresh_token": sessaoRenovada.RefreshToken}, "", http.StatusNoContent)
	exigirErroEm(t, http.MethodPost, "/v1/auth/refresh", map[string]string{"refresh_token": sessaoRenovada.RefreshToken}, "", c,
		http.StatusUnauthorized, "refresh_invalido")
	c.exigir(http.MethodPost, "/v1/auth/login", map[string]string{"email": "ana@exemplo.com", "senha": "senha-forte-1"}, "", http.StatusOK)

	// Exclusão do agente (cascata em regras, canais, catálogo, assinaturas)
	c.exigir(http.MethodDelete, "/v1/agentes/"+agenteID, nil, token1, http.StatusNoContent)
	exigirErroEm(t, http.MethodGet, "/v1/agentes/"+agenteID, nil, token1, c, http.StatusNotFound, "agente_nao_encontrado")
	for _, tabela := range []string{"agente_regras", "canais", "catalogo_itens", "assinaturas"} {
		var restantes int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+tabela+" WHERE agente_id = $1", agenteID).Scan(&restantes); err != nil {
			t.Fatalf("contar %s: %v", tabela, err)
		}
		if restantes != 0 {
			t.Errorf("%s deveria ter sido limpa em cascata; restam %d", tabela, restantes)
		}
	}
}

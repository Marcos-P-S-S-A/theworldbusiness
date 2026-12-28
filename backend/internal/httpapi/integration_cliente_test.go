package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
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
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

func TestExperienciaClienteComPostgres(t *testing.T) {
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
		         auth_refresh_tokens, agendamentos CASCADE`); err != nil {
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
	agendamentoSvc := agendamento.Novo(agendamento.Dependencias{
		Widgets:  canaisSvc,
		Empresas: empresaSvc,
		Catalogo: catalogoSvc,
		Repo:     st.Agendamentos(),
		Logger:   logger,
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
		FrontendURL: "https://app.theworldbusiness.com.br",
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	c := &cliente{t: t, srv: srv}

	// Conta com empresa, agente, assinatura ativa e agente publicado.
	sessao := decodificar[auth.Sessao](t, c.exigir(http.MethodPost, "/v1/auth/registro", map[string]string{
		"nome": "Ana Souza", "email": "ana@exemplo.com", "senha": "senha-forte-1",
	}, "", http.StatusCreated))
	token := sessao.AccessToken
	c.exigir(http.MethodPut, "/v1/empresa", empresa.Entrada{
		Nome: "Barbearia da Ana", SegmentoCNAE: "9602-5/01", Estado: "SP", Municipios: []string{"São Paulo"},
	}, token, http.StatusOK)
	agenteID := decodificar[agente.Agente](t, c.exigir(http.MethodPost, "/v1/agentes", entradaAgenteValida(), token, http.StatusCreated)).ID
	assinaturaID := uid.Novo()
	if _, err := pool.Exec(ctx, `
		INSERT INTO assinaturas (id, agente_id, plano, status, inicio_em, fim_em)
		VALUES ($1, $2, 'mensal', 'ativa', now(), now() + interval '30 days')`, assinaturaID, agenteID); err != nil {
		t.Fatalf("inserir assinatura ativa: %v", err)
	}
	c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/publicar", nil, token, http.StatusOK)

	canaisDoAgente := decodificar[struct {
		Canais []canais.Canal `json:"canais"`
	}](t, c.exigir(http.MethodGet, "/v1/agentes/"+agenteID+"/canais", nil, token, http.StatusOK)).Canais
	chave := ""
	for _, canal := range canaisDoAgente {
		if canal.Tipo == canais.TipoWidget {
			chave = canal.IdentificadorExterno
		}
	}
	if len(chave) != 64 {
		t.Fatalf("chave do widget inesperada: %q", chave)
	}

	// Catálogo: serviço de 40 min, produto físico sem duração, produto virtual de 30 dias e um item inativo.
	dur40 := 40
	dur30 := 30
	dur60 := 60
	desativar := false
	itemCorte := decodificar[catalogo.Item](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Corte masculino", Tipo: catalogo.TipoServico, PrecoCentavos: 4500, Duracao: &dur40, DuracaoUnidade: catalogo.UnidadeMinuto,
	}, token, http.StatusCreated))
	decodificar[catalogo.Item](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Camiseta", Tipo: catalogo.TipoProdutoFisico, PrecoCentavos: 5990,
	}, token, http.StatusCreated))
	decodificar[catalogo.Item](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Curso online", Tipo: catalogo.TipoProdutoVirtual, PrecoCentavos: 9900, Duracao: &dur30, DuracaoUnidade: catalogo.UnidadeDia,
	}, token, http.StatusCreated))
	itemAntigo := decodificar[catalogo.Item](t, c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/catalogo", catalogo.Entrada{
		Nome: "Serviço antigo", Tipo: catalogo.TipoServico, PrecoCentavos: 1000, Duracao: &dur60, DuracaoUnidade: catalogo.UnidadeMinuto, Ativo: &desativar,
	}, token, http.StatusCreated))
	if itemAntigo.Ativo {
		t.Fatalf("item antigo deveria nascer inativo: %+v", itemAntigo)
	}

	// ---------------------------------------------------------------------
	// Vitrine pública do widget: dados do agente, catálogo ativo e agenda.
	// ---------------------------------------------------------------------
	vitrine := decodificar[agendamento.Vitrine](t, c.exigir(http.MethodGet, "/v1/widget/"+chave, nil, "", http.StatusOK))
	if vitrine.Agente.Nome != "Bia" || vitrine.Empresa.Nome != "Barbearia da Ana" {
		t.Fatalf("vitrine inesperada: %+v", vitrine)
	}
	if len(vitrine.Catalogo) != 3 {
		t.Fatalf("vitrine deveria listar os 3 itens ativos: %+v", vitrine.Catalogo)
	}
	for _, item := range vitrine.Catalogo {
		if item.ID == itemAntigo.ID {
			t.Fatal("item inativo não pode aparecer na vitrine")
		}
	}
	if !vitrine.Agendamento.Habilitado || len(vitrine.Agendamento.DiasFuncionamento) != 5 || len(vitrine.Agendamento.HorariosPorDia) != 5 {
		t.Fatalf("configuração pública da agenda inesperada: %+v", vitrine.Agendamento)
	}

	// Próxima segunda-feira (dia 0 tem intervalo 12:00-13:00): grade de 40 min esperada.
	proximaSegunda := time.Now().AddDate(0, 0, 7)
	for proximaSegunda.Weekday() != time.Monday {
		proximaSegunda = proximaSegunda.AddDate(0, 0, 1)
	}
	data := proximaSegunda.Format("2006-01-02")
	proximoSabado := proximaSegunda.AddDate(0, 0, 5).Format("2006-01-02")
	esperados := []string{"09:00", "09:40", "10:20", "11:00", "13:00", "13:40", "14:20", "15:00", "15:40", "16:20", "17:00"}

	disp := decodificar[agendamento.Disponibilidade](t, c.exigir(http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itemCorte.ID+"&data="+data, nil, "", http.StatusOK))
	if disp.ItemID != itemCorte.ID || disp.DuracaoMinutos != 40 || !reflect.DeepEqual(disp.Horarios, esperados) {
		t.Fatalf("horários = %+v, quer duração 40 e %v", disp, esperados)
	}
	vazio := decodificar[agendamento.Disponibilidade](t, c.exigir(http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itemCorte.ID+"&data="+proximoSabado, nil, "", http.StatusOK))
	if len(vazio.Horarios) != 0 {
		t.Fatalf("sábado não deveria ter horários: %+v", vazio)
	}

	// Validações dos horários: item sem duração (produto físico), duração em dias, item inexistente e data inválida.
	var itensVitrine = map[string]string{}
	for _, item := range vitrine.Catalogo {
		itensVitrine[item.Nome] = item.ID
	}
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itensVitrine["Camiseta"]+"&data="+data, nil, "", c, http.StatusUnprocessableEntity, "validacao", "item_id")
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itensVitrine["Curso online"]+"&data="+data, nil, "", c, http.StatusUnprocessableEntity, "validacao", "item_id")
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+uid.Novo()+"&data="+data, nil, "", c, http.StatusNotFound, "item_nao_encontrado")
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itemCorte.ID+"&data=31/12/2026", nil, "", c, http.StatusUnprocessableEntity, "validacao", "data")
	passado := decodificar[agendamento.Disponibilidade](t, c.exigir(http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itemCorte.ID+"&data=2020-01-06", nil, "", http.StatusOK))
	if len(passado.Horarios) != 0 {
		t.Fatalf("data no passado não deveria ter horários: %+v", passado)
	}

	// ---------------------------------------------------------------------
	// Agendamento: criação, validações, conflito e persistência.
	// ---------------------------------------------------------------------
	agendar := func(entrada map[string]any) (int, []byte) {
		t.Helper()
		return c.json(http.MethodPost, "/v1/widget/"+chave+"/agendamentos", entrada, "")
	}
	entradaValida := map[string]any{
		"item_id": itemCorte.ID, "data": data, "hora_inicio": "09:40",
		"cliente_nome": "Carlos Silva", "cliente_contato": "(11) 98888-7777", "observacao": "Primeira visita",
	}

	// Campos obrigatórios e horário fora da grade / fim de semana.
	status, corpo := agendar(map[string]any{"item_id": itemCorte.ID})
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "data", "hora_inicio", "cliente_nome", "cliente_contato")
	foraDaGrade := map[string]any{"item_id": itemCorte.ID, "data": data, "hora_inicio": "09:10", "cliente_nome": "Carlos", "cliente_contato": "11988887777"}
	status, corpo = agendar(foraDaGrade)
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "hora_inicio")
	noIntervalo := map[string]any{"item_id": itemCorte.ID, "data": data, "hora_inicio": "12:20", "cliente_nome": "Carlos", "cliente_contato": "11988887777"}
	status, corpo = agendar(noIntervalo)
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "hora_inicio")
	noSabado := map[string]any{"item_id": itemCorte.ID, "data": proximoSabado, "hora_inicio": "09:00", "cliente_nome": "Carlos", "cliente_contato": "11988887777"}
	status, corpo = agendar(noSabado)
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "hora_inicio")
	itemSemDuracao := map[string]any{"item_id": itensVitrine["Camiseta"], "data": data, "hora_inicio": "09:00", "cliente_nome": "Carlos", "cliente_contato": "11988887777"}
	status, corpo = agendar(itemSemDuracao)
	exigirErro(t, status, corpo, http.StatusUnprocessableEntity, "validacao", "item_id")
	itemInativo := map[string]any{"item_id": itemAntigo.ID, "data": data, "hora_inicio": "09:00", "cliente_nome": "Carlos", "cliente_contato": "11988887777"}
	status, corpo = agendar(itemInativo)
	exigirErro(t, status, corpo, http.StatusNotFound, "item_nao_encontrado")

	// Agendamento válido.
	status, corpo = agendar(entradaValida)
	if status != http.StatusCreated {
		t.Fatalf("agendar: status %d; corpo: %s", status, corpo)
	}
	criado := decodificar[agendamento.Agendamento](t, corpo)
	if criado.ID == "" || criado.ItemID != itemCorte.ID || criado.ItemNome != "Corte masculino" || criado.Data != data ||
		criado.HoraInicio != "09:40" || criado.HoraFim != "10:20" || criado.Status != "confirmado" ||
		criado.ClienteNome != "Carlos Silva" || criado.ClienteContato != "(11) 98888-7777" || criado.Observacao != "Primeira visita" || criado.CriadoEm.IsZero() {
		t.Fatalf("agendamento criado inesperado: %+v", criado)
	}
	var itemNomeBanco, horaFimBanco, statusBanco string
	if err := pool.QueryRow(ctx, `
		SELECT item_nome, hora_fim, status FROM agendamentos
		WHERE id = $1 AND agente_id = $2 AND data = $3::date AND hora_inicio = '09:40'`, criado.ID, agenteID, data).Scan(&itemNomeBanco, &horaFimBanco, &statusBanco); err != nil {
		t.Fatalf("agendamento não persistido: %v", err)
	}
	if itemNomeBanco != "Corte masculino" || horaFimBanco != "10:20" || statusBanco != "confirmado" {
		t.Fatalf("agendamento no banco inesperado: %s %s %s", itemNomeBanco, horaFimBanco, statusBanco)
	}

	// O horário ocupado some da lista e não pode ser marcado de novo (409).
	disp = decodificar[agendamento.Disponibilidade](t, c.exigir(http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itemCorte.ID+"&data="+data, nil, "", http.StatusOK))
	for _, hora := range disp.Horarios {
		if hora == "09:40" {
			t.Fatalf("horário ocupado não deveria aparecer: %v", disp.Horarios)
		}
	}
	if len(disp.Horarios) != len(esperados)-1 {
		t.Fatalf("deveria restar %d horários; veio %v", len(esperados)-1, disp.Horarios)
	}
	status, corpo = agendar(entradaValida)
	exigirErro(t, status, corpo, http.StatusConflict, "horario_indisponivel")

	// Horário vizinho (10:20) continua livre; outro cliente pode marcar; o mesmo horário depois conflita.
	entradaVizinha := map[string]any{"item_id": itemCorte.ID, "data": data, "hora_inicio": "10:20", "cliente_nome": "Dora", "cliente_contato": "dora@exemplo.com"}
	if status, corpo = agendar(entradaVizinha); status != http.StatusCreated {
		t.Fatalf("horário vizinho deveria estar livre: %d / %s", status, corpo)
	}
	// O mesmo horário com outro serviço de duração diferente: a grade é a do item (Barba 30 min não está no catálogo de teste; usamos Corte).
	status, corpo = agendar(entradaVizinha)
	exigirErro(t, status, corpo, http.StatusConflict, "horario_indisponivel")

	// O chat do widget continua funcionando com o mesmo contato do cliente.
	chat := decodificar[canais.RespostaWidget](t, c.exigir(http.MethodPost, "/v1/widget/"+chave+"/mensagens", map[string]string{
		"mensagem": "Olá", "contato": "app-cliente-1",
	}, "", http.StatusOK))
	if chat.Resposta == "" || chat.ConversaID == "" {
		t.Fatalf("chat do widget deveria responder: %+v", chat)
	}

	// ---------------------------------------------------------------------
	// Gating: assinatura inativa (402), agente despublicado (403) e chave desconhecida (404).
	// ---------------------------------------------------------------------
	if _, err := pool.Exec(ctx, `UPDATE assinaturas SET status = 'expirada' WHERE id = $1`, assinaturaID); err != nil {
		t.Fatalf("expirar assinatura: %v", err)
	}
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave, nil, "", c, http.StatusPaymentRequired, "assinatura_inativa")
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itemCorte.ID+"&data="+data, nil, "", c, http.StatusPaymentRequired, "assinatura_inativa")
	status, corpo = agendar(map[string]any{"item_id": itemCorte.ID, "data": data, "hora_inicio": "13:00", "cliente_nome": "Eva", "cliente_contato": "eva@exemplo.com"})
	exigirErro(t, status, corpo, http.StatusPaymentRequired, "assinatura_inativa")
	if _, err := pool.Exec(ctx, `UPDATE assinaturas SET status = 'ativa' WHERE id = $1`, assinaturaID); err != nil {
		t.Fatalf("reativar assinatura: %v", err)
	}

	c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/despublicar", nil, token, http.StatusOK)
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave, nil, "", c, http.StatusForbidden, "agente_nao_publicado")
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chave+"/horarios?item_id="+itemCorte.ID+"&data="+data, nil, "", c, http.StatusForbidden, "agente_nao_publicado")
	status, corpo = agendar(entradaValida)
	exigirErro(t, status, corpo, http.StatusForbidden, "agente_nao_publicado")
	exigirErroEm(t, http.MethodPost, "/v1/widget/"+chave+"/mensagens", map[string]string{"mensagem": "Oi"}, "", c, http.StatusForbidden, "agente_nao_publicado")
	c.exigir(http.MethodPost, "/v1/agentes/"+agenteID+"/publicar", nil, token, http.StatusOK)

	chaveDesconhecida := strings.Repeat("f", 64)
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chaveDesconhecida, nil, "", c, http.StatusNotFound, "widget_nao_encontrado")
	exigirErroEm(t, http.MethodGet, "/v1/widget/"+chaveDesconhecida+"/horarios?item_id="+itemCorte.ID+"&data="+data, nil, "", c, http.StatusNotFound, "widget_nao_encontrado")
	status, corpo = c.json(http.MethodPost, "/v1/widget/"+chaveDesconhecida+"/agendamentos", map[string]any{"item_id": itemCorte.ID}, "")
	exigirErro(t, status, corpo, http.StatusNotFound, "widget_nao_encontrado")

	// Payload inválido (JSON quebrado) no agendamento.
	status, corpo = c.requisitar(http.MethodPost, "/v1/widget/"+chave+"/agendamentos", "application/json", []byte("{"), "")
	if status != http.StatusBadRequest {
		t.Fatalf("json inválido deveria ser 400; veio %d / %s", status, corpo)
	}
}

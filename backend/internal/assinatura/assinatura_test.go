package assinatura

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/pagamento"
)

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

type repoTeste struct {
	planos      []Plano
	assinaturas map[string]*Assinatura
	ordem       []string
	pagamentos  map[string]*Pagamento
	ordemPag    []string
	agora       func() time.Time
}

func (r *repoTeste) ListarPlanos(context.Context) ([]Plano, error) {
	return append([]Plano{}, r.planos...), nil
}

func (r *repoTeste) BuscarPlano(_ context.Context, codigo string) (*Plano, error) {
	for i := range r.planos {
		if r.planos[i].Codigo == codigo {
			p := r.planos[i]
			return &p, nil
		}
	}
	return nil, ErrPlanoNaoEncontrado
}

func (r *repoTeste) assinaturaPorFiltro(aceita func(*Assinatura) bool) (*Assinatura, error) {
	for i := len(r.ordem) - 1; i >= 0; i-- {
		a := r.assinaturas[r.ordem[i]]
		if a != nil && aceita(a) {
			copia := *a
			return &copia, nil
		}
	}
	return nil, ErrNaoEncontrada
}

func (r *repoTeste) BuscarRecentePorAgente(_ context.Context, agenteID string) (*Assinatura, error) {
	return r.assinaturaPorFiltro(func(a *Assinatura) bool { return a.AgenteID == agenteID })
}

func (r *repoTeste) BuscarAtivaPorAgente(_ context.Context, agenteID string, agora time.Time) (*Assinatura, error) {
	return r.assinaturaPorFiltro(func(a *Assinatura) bool {
		return a.AgenteID == agenteID && a.Status == StatusAtiva && (a.FimEm == nil || a.FimEm.After(agora))
	})
}

func (r *repoTeste) BuscarPorID(_ context.Context, id string) (*Assinatura, error) {
	a, ok := r.assinaturas[id]
	if !ok {
		return nil, ErrNaoEncontrada
	}
	copia := *a
	return &copia, nil
}

func (r *repoTeste) BuscarPorGatewayID(_ context.Context, gatewayID string) (*Assinatura, error) {
	if gatewayID == "" {
		return nil, ErrNaoEncontrada
	}
	return r.assinaturaPorFiltro(func(a *Assinatura) bool { return a.GatewayID == gatewayID })
}

func (r *repoTeste) filtraAssinaturas(aceita func(*Assinatura) bool) ([]Assinatura, error) {
	lista := make([]Assinatura, 0)
	for _, id := range r.ordem {
		a := r.assinaturas[id]
		if a != nil && aceita(a) {
			lista = append(lista, *a)
		}
	}
	return lista, nil
}

func (r *repoTeste) ListarVencidas(_ context.Context, agora time.Time) ([]Assinatura, error) {
	return r.filtraAssinaturas(func(a *Assinatura) bool {
		return a.Status == StatusAtiva && a.FimEm != nil && !a.FimEm.After(agora)
	})
}

func (r *repoTeste) ListarVencendo(_ context.Context, agora, limite time.Time) ([]Assinatura, error) {
	return r.filtraAssinaturas(func(a *Assinatura) bool {
		return a.Status == StatusAtiva && a.FimEm != nil && a.FimEm.After(agora) && !a.FimEm.After(limite)
	})
}

func (r *repoTeste) Criar(_ context.Context, a *Assinatura) error {
	agora := r.agora()
	copia := *a
	copia.CriadoEm = agora
	copia.AtualizadoEm = agora
	r.assinaturas[copia.ID] = &copia
	r.ordem = append(r.ordem, copia.ID)
	a.CriadoEm = agora
	a.AtualizadoEm = agora
	return nil
}

func (r *repoTeste) Atualizar(_ context.Context, a *Assinatura) error {
	if _, ok := r.assinaturas[a.ID]; !ok {
		return ErrNaoEncontrada
	}
	copia := *a
	copia.AtualizadoEm = r.agora()
	r.assinaturas[a.ID] = &copia
	a.AtualizadoEm = copia.AtualizadoEm
	return nil
}

func (r *repoTeste) CriarPagamento(_ context.Context, p *Pagamento) error {
	agora := r.agora()
	copia := *p
	copia.CriadoEm = agora
	copia.AtualizadoEm = agora
	r.pagamentos[copia.ID] = &copia
	r.ordemPag = append(r.ordemPag, copia.ID)
	p.CriadoEm = agora
	p.AtualizadoEm = agora
	return nil
}

func (r *repoTeste) AtualizarPagamento(_ context.Context, p *Pagamento) error {
	if _, ok := r.pagamentos[p.ID]; !ok {
		return ErrPagamentoNaoEncontrado
	}
	copia := *p
	copia.AtualizadoEm = r.agora()
	r.pagamentos[p.ID] = &copia
	p.AtualizadoEm = copia.AtualizadoEm
	return nil
}

func (r *repoTeste) BuscarPagamentoPorGatewayID(_ context.Context, gateway, gatewayID string) (*Pagamento, error) {
	for i := len(r.ordemPag) - 1; i >= 0; i-- {
		p := r.pagamentos[r.ordemPag[i]]
		if p != nil && p.Gateway == gateway && p.GatewayID == gatewayID {
			copia := *p
			return &copia, nil
		}
	}
	return nil, ErrPagamentoNaoEncontrado
}

func (r *repoTeste) ListarPendentesPorAssinatura(_ context.Context, assinaturaID string) ([]Pagamento, error) {
	lista := make([]Pagamento, 0)
	for i := len(r.ordemPag) - 1; i >= 0; i-- {
		p := r.pagamentos[r.ordemPag[i]]
		if p != nil && p.AssinaturaID == assinaturaID && p.Status == pagamento.StatusPendente {
			lista = append(lista, *p)
		}
	}
	return lista, nil
}

type eventosTeste struct {
	itens       map[string][]byte
	ids         map[string]string
	processados map[string]bool
	seq         int
}

func novoEventosTeste() *eventosTeste {
	return &eventosTeste{itens: map[string][]byte{}, ids: map[string]string{}, processados: map[string]bool{}}
}

func (e *eventosTeste) RegistrarEvento(_ context.Context, origem, chave string, payload []byte) (string, bool, error) {
	composta := origem + "|" + chave
	if _, ok := e.itens[composta]; ok {
		return "", false, nil
	}
	e.seq++
	id := fmt.Sprintf("ev-%d", e.seq)
	e.itens[composta] = append([]byte{}, payload...)
	e.ids[id] = composta
	return id, true, nil
}

func (e *eventosTeste) MarcarProcessado(_ context.Context, id string) error {
	if chave, ok := e.ids[id]; ok {
		e.processados[chave] = true
	}
	return nil
}

func (e *eventosTeste) RemoverEvento(_ context.Context, id string) error {
	if chave, ok := e.ids[id]; ok {
		delete(e.itens, chave)
		delete(e.ids, id)
	}
	return nil
}

type gatewayTeste struct {
	configurado    bool
	erroPix        error
	erroCartao     error
	erroConsulta   error
	erroNotif      error
	pagoCartao     bool
	pixChamadas    []pagamento.CobrancaPix
	cartaoChamadas []pagamento.AssinaturaCartao
	canceladas     []string
	expiraEm       time.Time
	statusPix      map[string]pagamento.StatusCobrancaPix
	notificacoes   map[string]*pagamento.Notificacao
	seqPix         int
}

func (g *gatewayTeste) Configurado() bool { return g.configurado }

func (g *gatewayTeste) CriarCobrancaPix(_ context.Context, c pagamento.CobrancaPix) (*pagamento.CobrancaPixCriada, error) {
	if g.erroPix != nil {
		return nil, g.erroPix
	}
	g.pixChamadas = append(g.pixChamadas, c)
	g.seqPix++
	txid := c.TxID
	if txid == "" {
		txid = fmt.Sprintf("tx-%d", g.seqPix)
	}
	expira := g.expiraEm
	return &pagamento.CobrancaPixCriada{TxID: txid, Status: "ATIVA", CopiaECola: "copia-" + txid, ExpiraEm: &expira}, nil
}

func (g *gatewayTeste) ConsultarCobrancaPix(_ context.Context, txid string) (*pagamento.StatusCobrancaPix, error) {
	if g.erroConsulta != nil {
		return nil, g.erroConsulta
	}
	if status, ok := g.statusPix[txid]; ok {
		copia := status
		return &copia, nil
	}
	return &pagamento.StatusCobrancaPix{TxID: txid, Status: "ATIVA"}, nil
}

func (g *gatewayTeste) CriarAssinaturaCartao(_ context.Context, s pagamento.AssinaturaCartao) (*pagamento.AssinaturaCartaoCriada, error) {
	if g.erroCartao != nil {
		return nil, g.erroCartao
	}
	g.cartaoChamadas = append(g.cartaoChamadas, s)
	status := "new"
	if g.pagoCartao {
		status = "active"
	}
	return &pagamento.AssinaturaCartaoCriada{
		PlanoID:      "1018",
		AssinaturaID: "sub-" + s.CustomID,
		CobrancaID:   "charge-" + s.CustomID,
		Status:       status,
		Pago:         g.pagoCartao,
	}, nil
}

func (g *gatewayTeste) CancelarAssinaturaCartao(_ context.Context, id string) error {
	g.canceladas = append(g.canceladas, id)
	return nil
}

func (g *gatewayTeste) ConsultarNotificacao(_ context.Context, token string) (*pagamento.Notificacao, error) {
	if g.erroNotif != nil {
		return nil, g.erroNotif
	}
	n, ok := g.notificacoes[token]
	if !ok {
		return nil, errors.New("notificacao inexistente no fake")
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Ambiente
// ---------------------------------------------------------------------------

type ambienteTeste struct {
	t       *testing.T
	agora   time.Time
	repo    *repoTeste
	gw      *gatewayTeste
	eventos *eventosTeste
	agentes map[string]*AgenteResumo
	donos   map[string]string
	svc     *Service
	avisos  []string
}

func novoAmbiente(t *testing.T, gatewayConfigurado bool) *ambienteTeste {
	t.Helper()
	a := &ambienteTeste{
		t:       t,
		agora:   time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC),
		eventos: novoEventosTeste(),
		agentes: map[string]*AgenteResumo{
			"agente-1": {ID: "agente-1", Status: "publicado"},
			"agente-2": {ID: "agente-2", Status: "rascunho"},
		},
		donos: map[string]string{"agente-1": "usuario-1", "agente-2": "usuario-2"},
	}
	a.repo = &repoTeste{
		planos:      []Plano{{Codigo: PlanoMensal, PrecoCentavos: 19990, PeriodicidadeMeses: 1}, {Codigo: PlanoAnual, PrecoCentavos: 179880, PeriodicidadeMeses: 12}},
		assinaturas: map[string]*Assinatura{},
		pagamentos:  map[string]*Pagamento{},
		agora:       func() time.Time { return a.agora },
	}
	a.gw = &gatewayTeste{
		configurado:  gatewayConfigurado,
		expiraEm:     a.agora.Add(time.Hour),
		statusPix:    map[string]pagamento.StatusCobrancaPix{},
		notificacoes: map[string]*pagamento.Notificacao{},
	}
	a.svc = Novo(Dependencias{
		Repo:       a.repo,
		Pagamentos: a.repo,
		Eventos:    a.eventos,
		Gateway:    a.gw,
		ObterAgente: func(_ context.Context, usuarioID, agenteID string) (*AgenteResumo, error) {
			resumo, ok := a.agentes[agenteID]
			if !ok || a.donos[agenteID] != usuarioID {
				return nil, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
			}
			copia := *resumo
			return &copia, nil
		},
		ObterAgentePorID: func(_ context.Context, agenteID string) (*AgenteResumo, error) {
			resumo, ok := a.agentes[agenteID]
			if !ok {
				return nil, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
			}
			copia := *resumo
			return &copia, nil
		},
		DefinirStatusAgente: func(_ context.Context, agenteID, status string) error {
			if resumo, ok := a.agentes[agenteID]; ok {
				resumo.Status = status
			}
			return nil
		},
		AvisarAssinatura: func(_ context.Context, agenteID string, assinatura *Assinatura) {
			a.avisos = append(a.avisos, agenteID+":"+assinatura.Plano+":"+assinatura.Status)
		},
		WebhookToken: "seg-token",
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Agora:        func() time.Time { return a.agora },
	})
	return a
}

func (a *ambienteTeste) iniciarPix(agenteID, plano string) (*ResultadoIniciar, error) {
	a.t.Helper()
	return a.svc.Iniciar(context.Background(), a.donos[agenteID], agenteID, EntradaIniciar{Plano: plano, FormaPagamento: pagamento.FormaPix})
}

func (a *ambienteTeste) iniciarCartao(agenteID, plano string) (*ResultadoIniciar, error) {
	a.t.Helper()
	return a.svc.Iniciar(context.Background(), a.donos[agenteID], agenteID, EntradaIniciar{
		Plano:          plano,
		FormaPagamento: pagamento.FormaCartao,
		PaymentToken:   "tok-aprovado",
		Cliente: pagamento.Cliente{
			Nome: "Ana Souza", CPF: "123.456.789-09", Email: "Ana@Exemplo.com",
			Telefone: "(11) 99999-0000", Nascimento: "1990-05-20",
		},
		Endereco: pagamento.Endereco{Rua: "Av. Paulista", Numero: "1000", Bairro: "Bela Vista", CEP: "01310-100", Cidade: "São Paulo", Estado: "sp"},
	})
}

func (a *ambienteTeste) pagarPix(txid string, pagoEm time.Time) {
	a.t.Helper()
	a.gw.statusPix[txid] = pagamento.StatusCobrancaPix{TxID: txid, Status: "CONCLUIDA", Pago: true, PagoEm: &pagoEm}
}

func (a *ambienteTeste) webhook(corpo string, form url.Values, token string) (*ResultadoWebhook, error) {
	return a.svc.ProcessarWebhook(context.Background(), []byte(corpo), form, token)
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

// ---------------------------------------------------------------------------
// Iniciar
// ---------------------------------------------------------------------------

func TestIniciarValidacoesEPosse(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()

	semGateway := novoAmbiente(t, false)
	_, err := semGateway.iniciarPix("agente-1", PlanoMensal)
	exigirAppErr(t, err, http.StatusServiceUnavailable, "pagamento_nao_configurado")

	_, err = a.svc.Iniciar(ctx, "usuario-2", "agente-1", EntradaIniciar{Plano: PlanoMensal, FormaPagamento: pagamento.FormaPix})
	exigirAppErr(t, err, http.StatusNotFound, "agente_nao_encontrado")

	_, err = a.iniciarPix("agente-1", "vitalicio")
	e := exigirAppErr(t, err, http.StatusUnprocessableEntity, "validacao")
	if e.Campos["plano"] == "" {
		t.Fatalf("faltou erro do campo plano: %+v", e.Campos)
	}
	_, err = a.svc.Iniciar(ctx, "usuario-1", "agente-1", EntradaIniciar{Plano: PlanoMensal, FormaPagamento: "boleto"})
	e = exigirAppErr(t, err, http.StatusUnprocessableEntity, "validacao")
	if e.Campos["forma_pagamento"] == "" {
		t.Fatalf("faltou erro do campo forma_pagamento: %+v", e.Campos)
	}

	// Cartão sem payment_token nem dados do pagador / endereço parcial.
	_, err = a.svc.Iniciar(ctx, "usuario-1", "agente-1", EntradaIniciar{
		Plano: PlanoMensal, FormaPagamento: pagamento.FormaCartao,
		Endereco: pagamento.Endereco{Rua: "Av. Paulista"},
	})
	e = exigirAppErr(t, err, http.StatusUnprocessableEntity, "validacao")
	for _, campo := range []string{"payment_token", "cliente.nome", "cliente.cpf", "cliente.email", "cliente.telefone", "cliente.nascimento", "endereco.numero", "endereco.bairro", "endereco.cep", "endereco.cidade", "endereco.estado"} {
		if e.Campos[campo] == "" {
			t.Errorf("faltou erro do campo %q: %+v", campo, e.Campos)
		}
	}
	if e.Campos["endereco.rua"] != "" {
		t.Errorf("rua foi informada e não deveria ter erro: %+v", e.Campos)
	}
	if len(a.repo.assinaturas) != 0 || len(a.gw.cartaoChamadas) != 0 {
		t.Fatal("validação inválida não pode criar assinatura nem chamar o gateway")
	}

	// Falha do gateway não deixa assinatura pendente órfã.
	a.gw.erroPix = errors.New("gateway fora do ar")
	_, err = a.iniciarPix("agente-1", PlanoMensal)
	exigirAppErr(t, err, http.StatusBadGateway, "pagamento_gateway_falhou")
	if len(a.repo.assinaturas) != 0 || len(a.repo.pagamentos) != 0 {
		t.Fatal("falha do gateway não pode gravar assinatura/pagamento")
	}
	a.gw.erroPix = nil
	a.gw.erroCartao = errors.New("cartão recusado")
	_, err = a.iniciarCartao("agente-1", PlanoMensal)
	exigirAppErr(t, err, http.StatusBadGateway, "pagamento_gateway_falhou")
	if len(a.repo.assinaturas) != 0 || len(a.repo.pagamentos) != 0 {
		t.Fatal("falha no cartão não pode gravar assinatura/pagamento")
	}
}

func TestIniciarPixEIdempotencia(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()

	primeira, err := a.iniciarPix("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar PIX: %v", err)
	}
	if primeira.Assinatura == nil || primeira.Assinatura.Status != StatusPendente || primeira.Assinatura.Plano != PlanoMensal || primeira.Assinatura.AgenteID != "agente-1" {
		t.Fatalf("assinatura pendente inesperada: %+v", primeira.Assinatura)
	}
	if primeira.Pagamento == nil || primeira.Pagamento.Status != pagamento.StatusPendente || primeira.Pagamento.Tipo != TipoPagamentoAssinatura ||
		primeira.Pagamento.ValorCentavos != 19990 || primeira.Pagamento.Gateway != pagamento.GatewayEfi {
		t.Fatalf("pagamento pendente inesperado: %+v", primeira.Pagamento)
	}
	if primeira.Pix == nil || primeira.Pix.CopiaECola != "copia-"+primeira.Pix.TxID || primeira.Pix.TxID == "" || primeira.Pagamento.GatewayID != primeira.Pix.TxID {
		t.Fatalf("PIX inesperado: %+v (pagamento %+v)", primeira.Pix, primeira.Pagamento)
	}
	if primeira.Pix.ExpiraEm == nil || !primeira.Pix.ExpiraEm.Equal(a.gw.expiraEm) {
		t.Fatalf("expiração do PIX inesperada: %v", primeira.Pix.ExpiraEm)
	}
	if len(a.gw.pixChamadas) != 1 || a.gw.pixChamadas[0].ValorCentavos != 19990 || !strings.Contains(a.gw.pixChamadas[0].Descricao, "mensal") {
		t.Fatalf("chamada ao gateway inesperada: %+v", a.gw.pixChamadas)
	}
	payload := primeira.Pagamento.payload()
	if payload.FormaPagamento != pagamento.FormaPix || payload.Plano != PlanoMensal || payload.TxID != primeira.Pix.TxID || payload.CopiaECola == "" {
		t.Fatalf("payload do pagamento inesperado: %+v", payload)
	}
	if len(a.repo.assinaturas) != 1 || len(a.repo.pagamentos) != 1 {
		t.Fatalf("deveria haver 1 assinatura e 1 pagamento: %d/%d", len(a.repo.assinaturas), len(a.repo.pagamentos))
	}

	// Repetir a contratação com a cobrança ainda válida devolve a mesma cobrança.
	segunda, err := a.iniciarPix("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar PIX repetido: %v", err)
	}
	if segunda.Pagamento.ID != primeira.Pagamento.ID || segunda.Pix == nil || segunda.Pix.TxID != primeira.Pix.TxID {
		t.Fatalf("cobrança pendente deveria ser reaproveitada: %+v vs %+v", segunda.Pagamento, primeira.Pagamento)
	}
	if len(a.gw.pixChamadas) != 1 || len(a.repo.assinaturas) != 1 || len(a.repo.pagamentos) != 1 {
		t.Fatalf("repetição não pode criar nova cobrança: chamadas=%d assinaturas=%d pagamentos=%d", len(a.gw.pixChamadas), len(a.repo.assinaturas), len(a.repo.pagamentos))
	}

	// ConsultarDoAgente expõe o pagamento pendente com o PIX.
	consultada, err := a.svc.ConsultarDoAgente(ctx, "agente-1")
	if err != nil {
		t.Fatalf("ConsultarDoAgente: %v", err)
	}
	if consultada.PagamentoPendente == nil || consultada.PagamentoPendente.ID != primeira.Pagamento.ID {
		t.Fatalf("pagamento pendente não exposto na consulta: %+v", consultada)
	}

	// PIX expirado: a próxima contratação substitui a cobrança (a antiga vira falhou).
	expiradoEm := a.agora.Add(2 * time.Hour)
	a.agora = expiradoEm
	terceira, err := a.iniciarPix("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar PIX após expirar: %v", err)
	}
	if terceira.Pagamento.ID == primeira.Pagamento.ID || len(a.gw.pixChamadas) != 2 || len(a.repo.pagamentos) != 2 {
		t.Fatalf("PIX expirado deveria ser substituído: %+v (chamadas=%d pagamentos=%d)", terceira.Pagamento, len(a.gw.pixChamadas), len(a.repo.pagamentos))
	}
	antigo := a.repo.pagamentos[primeira.Pagamento.ID]
	if antigo.Status != pagamento.StatusFalhou || antigo.payload().Motivo != "substituido_por_nova_cobranca" {
		t.Fatalf("pagamento antigo deveria ter sido descartado: %+v (%+v)", antigo, antigo.payload())
	}

	// Trocar de plano antes de pagar reaproveita a mesma assinatura pendente.
	trocada, err := a.iniciarPix("agente-1", PlanoAnual)
	if err != nil {
		t.Fatalf("Iniciar PIX anual pendente: %v", err)
	}
	if trocada.Assinatura.ID != primeira.Assinatura.ID || trocada.Assinatura.Plano != PlanoAnual || trocada.Pagamento.ValorCentavos != 179880 {
		t.Fatalf("troca de plano pendente inesperada: %+v / %+v", trocada.Assinatura, trocada.Pagamento)
	}
	if len(a.repo.assinaturas) != 1 {
		t.Fatalf("não deveria criar outra assinatura pendente: %d", len(a.repo.assinaturas))
	}
	if terceiraAssinatura := a.repo.pagamentos[terceira.Pagamento.ID]; terceiraAssinatura.Status != pagamento.StatusFalhou {
		t.Fatalf("cobrança anterior deveria ser descartada ao trocar de plano: %+v", terceiraAssinatura)
	}
}

func TestIniciarCartao(t *testing.T) {
	// Cartão aprovado na hora: assinatura já nasce ativa.
	a := novoAmbiente(t, true)
	a.gw.pagoCartao = true
	resultado, err := a.iniciarCartao("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar cartão: %v", err)
	}
	if resultado.Pix != nil {
		t.Fatal("cartão não deveria devolver PIX")
	}
	ass := resultado.Assinatura
	if ass.Status != StatusAtiva || ass.Plano != PlanoMensal || ass.InicioEm == nil || ass.FimEm == nil {
		t.Fatalf("assinatura no cartão deveria nascer ativa: %+v", ass)
	}
	if !ass.InicioEm.Equal(a.agora) || !ass.FimEm.Equal(a.agora.AddDate(0, 1, 0)) {
		t.Fatalf("vigência inesperada: %v -> %v", ass.InicioEm, ass.FimEm)
	}
	if ass.GatewayID != "sub-"+ass.ID {
		t.Fatalf("gateway_id da assinatura = %q, quer sub-%s", ass.GatewayID, ass.ID)
	}
	if resultado.Pagamento.Status != pagamento.StatusPago || resultado.Pagamento.PagoEm == nil || !resultado.Pagamento.PagoEm.Equal(a.agora) ||
		resultado.Pagamento.ValorCentavos != 19990 || resultado.Pagamento.GatewayID != "charge-"+ass.ID || resultado.Pagamento.Tipo != TipoPagamentoAssinatura {
		t.Fatalf("pagamento no cartão inesperado: %+v", resultado.Pagamento)
	}
	payload := resultado.Pagamento.payload()
	if payload.FormaPagamento != pagamento.FormaCartao || payload.AssinaturaGatewayID != "sub-"+ass.ID || payload.Plano != PlanoMensal {
		t.Fatalf("payload do cartão inesperado: %+v", payload)
	}
	if len(a.gw.cartaoChamadas) != 1 {
		t.Fatalf("gateway deveria ser chamado 1 vez: %d", len(a.gw.cartaoChamadas))
	}
	chamada := a.gw.cartaoChamadas[0]
	if chamada.Nome != "TheWorldBusiness mensal" || chamada.ValorCentavos != 19990 || chamada.IntervaloMeses != 1 || chamada.Repeticoes != 120 || chamada.CustomID != ass.ID {
		t.Fatalf("dados enviados ao gateway inesperados: %+v", chamada)
	}
	if chamada.Cartao.PaymentToken != "tok-aprovado" || chamada.Cartao.Cliente.CPF != "12345678909" || chamada.Cartao.Cliente.Telefone != "11999990000" ||
		chamada.Cartao.Cliente.Email != "ana@exemplo.com" || chamada.Cartao.Cliente.Nascimento != "1990-05-20" {
		t.Fatalf("dados do pagador não normalizados: %+v", chamada.Cartao)
	}
	if chamada.Cartao.Endereco.Estado != "SP" || chamada.Cartao.Endereco.CEP != "01310100" {
		t.Fatalf("endereço não normalizado: %+v", chamada.Cartao.Endereco)
	}
	if ativa, err := a.svc.TemAtiva(context.Background(), "agente-1"); err != nil || !ativa {
		t.Fatalf("TemAtiva deveria ser true após pagamento aprovado: %v / %v", ativa, err)
	}
	_, err = a.iniciarCartao("agente-1", PlanoMensal)
	exigirAppErr(t, err, http.StatusConflict, "assinatura_ja_ativa")

	// Cartão não aprovado na hora: fica pendente até a notificação de pagamento.
	b := novoAmbiente(t, true)
	b.gw.pagoCartao = false
	pendente, err := b.iniciarCartao("agente-1", PlanoAnual)
	if err != nil {
		t.Fatalf("Iniciar cartão pendente: %v", err)
	}
	if pendente.Pagamento.Status != pagamento.StatusPendente || pendente.Assinatura.Status != StatusPendente || pendente.Assinatura.InicioEm != nil {
		t.Fatalf("cartão não aprovado deveria ficar pendente: %+v / %+v", pendente.Assinatura, pendente.Pagamento)
	}
	if pendente.Pagamento.GatewayID != "charge-"+pendente.Assinatura.ID || pendente.Assinatura.GatewayID != "sub-"+pendente.Assinatura.ID {
		t.Fatalf("ids do gateway inesperados: %+v", pendente)
	}
	chamadaAnual := b.gw.cartaoChamadas[0]
	if chamadaAnual.IntervaloMeses != 12 || chamadaAnual.Repeticoes != 10 || chamadaAnual.ValorCentavos != 179880 {
		t.Fatalf("plano anual no gateway inesperado: %+v", chamadaAnual)
	}
	if ativa, _ := b.svc.TemAtiva(context.Background(), "agente-1"); ativa {
		t.Fatal("assinatura pendente não pode contar como ativa")
	}
}

func TestUpgradeMensalParaAnual(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()

	// Assinatura mensal ativa há 15 dias (início 13/12, fim 13/01 -> 16 dias restantes de 31).
	inicio := a.agora.AddDate(0, 0, -15)
	fim := inicio.AddDate(0, 1, 0)
	ativa := &Assinatura{
		ID: "ass-mensal", AgenteID: "agente-1", Plano: PlanoMensal, Status: StatusAtiva,
		InicioEm: &inicio, FimEm: &fim,
	}
	if err := a.repo.Criar(ctx, ativa); err != nil {
		t.Fatalf("preparar assinatura: %v", err)
	}
	restante := fim.Sub(a.agora)
	total := fim.Sub(inicio)
	creditoEsperado := (int64(19990)*restante.Milliseconds() + total.Milliseconds()/2) / total.Milliseconds()
	valorEsperado := int64(179880) - creditoEsperado
	if valorEsperado <= 0 || valorEsperado >= 179880 {
		t.Fatalf("crédito de teste inesperado: %d (valor %d)", creditoEsperado, valorEsperado)
	}

	upgrade, err := a.iniciarPix("agente-1", PlanoAnual)
	if err != nil {
		t.Fatalf("Iniciar upgrade: %v", err)
	}
	if upgrade.Assinatura.ID != ativa.ID || upgrade.Assinatura.Plano != PlanoMensal || upgrade.Assinatura.Status != StatusAtiva {
		t.Fatalf("upgrade não pode alterar a assinatura antes do pagamento: %+v", upgrade.Assinatura)
	}
	if upgrade.Pagamento.Tipo != TipoPagamentoUpgrade || upgrade.Pagamento.ValorCentavos != valorEsperado || upgrade.Pagamento.Status != pagamento.StatusPendente {
		t.Fatalf("pagamento de upgrade inesperado: %+v (esperado %d)", upgrade.Pagamento, valorEsperado)
	}
	if len(a.gw.pixChamadas) != 1 || a.gw.pixChamadas[0].ValorCentavos != valorEsperado || !strings.Contains(a.gw.pixChamadas[0].Descricao, "upgrade") {
		t.Fatalf("cobrança PIX do upgrade inesperada: %+v", a.gw.pixChamadas)
	}
	payload := upgrade.Pagamento.payload()
	if payload.Plano != PlanoAnual || payload.CreditoCentavos != creditoEsperado || payload.FormaPagamento != pagamento.FormaPix {
		t.Fatalf("payload do upgrade inesperado: %+v", payload)
	}

	// Repetir devolve a mesma cobrança pendente.
	repetida, err := a.iniciarPix("agente-1", PlanoAnual)
	if err != nil {
		t.Fatalf("Iniciar upgrade repetido: %v", err)
	}
	if repetida.Pagamento.ID != upgrade.Pagamento.ID || len(a.gw.pixChamadas) != 1 {
		t.Fatalf("cobrança de upgrade pendente deveria ser reaproveitada: %+v", repetida.Pagamento)
	}

	// Pagamento confirmado aplica o upgrade: plano anual, novo ciclo de 12 meses a partir do pagamento.
	pagoEm := a.agora.Add(5 * time.Minute)
	a.agora = pagoEm
	a.pagarPix(upgrade.Pagamento.GatewayID, pagoEm)
	resultado, err := a.webhook(`{"pix":[{"txid":"`+upgrade.Pagamento.GatewayID+`"}]}`, nil, "seg-token")
	if err != nil {
		t.Fatalf("webhook PIX do upgrade: %v", err)
	}
	if resultado.Processados != 1 || resultado.Ignorados != 0 || resultado.Duplicados != 0 {
		t.Fatalf("resultado do webhook inesperado: %+v", resultado)
	}
	aplicada := a.repo.assinaturas[ativa.ID]
	if aplicada.Plano != PlanoAnual || aplicada.Status != StatusAtiva || !aplicada.InicioEm.Equal(pagoEm) || !aplicada.FimEm.Equal(pagoEm.AddDate(0, 12, 0)) {
		t.Fatalf("upgrade não aplicado corretamente: %+v", aplicada)
	}
	if pag := a.repo.pagamentos[upgrade.Pagamento.ID]; pag.Status != pagamento.StatusPago || pag.PagoEm == nil || !pag.PagoEm.Equal(pagoEm) {
		t.Fatalf("pagamento do upgrade não confirmado: %+v", pag)
	}

	// Plano anual já ativo: contratar anual de novo é conflito; mensal é troca não suportada.
	_, err = a.iniciarPix("agente-1", PlanoAnual)
	exigirAppErr(t, err, http.StatusConflict, "assinatura_ja_ativa")
	_, err = a.iniciarPix("agente-1", PlanoMensal)
	exigirAppErr(t, err, http.StatusConflict, "plano_nao_suportado")
}

func TestUpgradeCartaoCancelaAssinaturaAntiga(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()
	a.gw.pagoCartao = true

	inicio := a.agora.AddDate(0, 0, -10)
	fim := inicio.AddDate(0, 1, 0)
	ativa := &Assinatura{
		ID: "ass-cartao", AgenteID: "agente-1", Plano: PlanoMensal, Status: StatusAtiva,
		InicioEm: &inicio, FimEm: &fim, GatewayID: "sub-antiga",
	}
	if err := a.repo.Criar(ctx, ativa); err != nil {
		t.Fatalf("preparar assinatura: %v", err)
	}

	upgrade, err := a.iniciarCartao("agente-1", PlanoAnual)
	if err != nil {
		t.Fatalf("upgrade no cartão: %v", err)
	}
	if upgrade.Pagamento.Tipo != TipoPagamentoUpgrade || upgrade.Pagamento.Status != pagamento.StatusPago {
		t.Fatalf("upgrade no cartão deveria ser pago na hora: %+v", upgrade.Pagamento)
	}
	if upgrade.Pagamento.ValorCentavos >= 179880 || upgrade.Pagamento.ValorCentavos <= 0 {
		t.Fatalf("valor do upgrade no cartão deveria ter crédito: %d", upgrade.Pagamento.ValorCentavos)
	}
	aplicada := a.repo.assinaturas[ativa.ID]
	if aplicada.Plano != PlanoAnual || aplicada.GatewayID != "sub-"+ativa.ID || !aplicada.FimEm.Equal(a.agora.AddDate(0, 12, 0)) {
		t.Fatalf("upgrade no cartão não aplicado: %+v", aplicada)
	}
	if len(a.gw.canceladas) != 1 || a.gw.canceladas[0] != "sub-antiga" {
		t.Fatalf("assinatura antiga no gateway deveria ser cancelada: %v", a.gw.canceladas)
	}
}

// ---------------------------------------------------------------------------
// Cancelar
// ---------------------------------------------------------------------------

func TestCancelar(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()
	a.gw.pagoCartao = true
	resultado, err := a.iniciarCartao("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar cartão: %v", err)
	}
	assID := resultado.Assinatura.ID
	// Simula uma cobrança pendente (ex.: renovação PIX aguardando pagamento).
	pendente := &Pagamento{ID: "pag-pendente", AssinaturaID: assID, Gateway: pagamento.GatewayEfi, GatewayID: "tx-pendente", Tipo: TipoPagamentoRenovacao, ValorCentavos: 19990, Status: pagamento.StatusPendente}
	if err := a.repo.CriarPagamento(ctx, pendente); err != nil {
		t.Fatalf("criar pagamento pendente: %v", err)
	}

	// Outro usuário não pode cancelar (parece inexistente).
	_, err = a.svc.Cancelar(ctx, "usuario-2", assID)
	exigirAppErr(t, err, http.StatusNotFound, "assinatura_nao_encontrada")
	_, err = a.svc.Cancelar(ctx, "usuario-1", "nao-existe")
	exigirAppErr(t, err, http.StatusNotFound, "assinatura_nao_encontrada")

	cancelada, err := a.svc.Cancelar(ctx, "usuario-1", assID)
	if err != nil {
		t.Fatalf("Cancelar: %v", err)
	}
	if cancelada.Status != StatusCancelada {
		t.Fatalf("assinatura deveria ficar cancelada: %+v", cancelada)
	}
	if len(a.gw.canceladas) != 1 || a.gw.canceladas[0] != "sub-"+assID {
		t.Fatalf("cancelamento no gateway inesperado: %v", a.gw.canceladas)
	}
	if pend := a.repo.pagamentos["pag-pendente"]; pend.Status != pagamento.StatusFalhou || pend.payload().Motivo != "assinatura_cancelada" {
		t.Fatalf("cobrança pendente deveria ser invalidada: %+v", pend)
	}
	if a.agentes["agente-1"].Status != "suspenso" {
		t.Fatalf("agente publicado deveria ser suspenso: %+v", a.agentes["agente-1"])
	}
	if ativa, _ := a.svc.TemAtiva(ctx, "agente-1"); ativa {
		t.Fatal("assinatura cancelada não pode continuar ativa")
	}
	_, err = a.svc.Cancelar(ctx, "usuario-1", assID)
	exigirAppErr(t, err, http.StatusConflict, "assinatura_nao_cancelavel")

	// Cancelar assinatura pendente (PIX) não chama o gateway e invalida a cobrança.
	b := novoAmbiente(t, true)
	pendentePix, err := b.iniciarPix("agente-2", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar PIX: %v", err)
	}
	canceladaPix, err := b.svc.Cancelar(ctx, "usuario-2", pendentePix.Assinatura.ID)
	if err != nil {
		t.Fatalf("Cancelar PIX pendente: %v", err)
	}
	if canceladaPix.Status != StatusCancelada || len(b.gw.canceladas) != 0 {
		t.Fatalf("cancelamento de PIX inesperado: %+v / %v", canceladaPix, b.gw.canceladas)
	}
	if pag := b.repo.pagamentos[pendentePix.Pagamento.ID]; pag.Status != pagamento.StatusFalhou {
		t.Fatalf("PIX pendente deveria ser invalidado: %+v", pag)
	}
	if b.agentes["agente-2"].Status != "rascunho" {
		t.Fatalf("agente em rascunho não deve mudar de status: %+v", b.agentes["agente-2"])
	}
}

// ---------------------------------------------------------------------------
// Webhook
// ---------------------------------------------------------------------------

func TestProcessarWebhookPix(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()
	inicio, err := a.iniciarPix("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar PIX: %v", err)
	}
	txid := inicio.Pagamento.GatewayID
	corpo := `{"pix":[{"txid":"` + txid + `","valor":"199.90"}]}`

	_, err = a.webhook(corpo, nil, "token-errado")
	exigirAppErr(t, err, http.StatusForbidden, "webhook_invalido")
	_, err = a.webhook(corpo, nil, "")
	exigirAppErr(t, err, http.StatusForbidden, "webhook_invalido")
	_, err = a.webhook(`{"outra":"coisa"}`, nil, "seg-token")
	exigirAppErr(t, err, http.StatusBadRequest, "payload_invalido")
	if len(a.eventos.itens) != 0 {
		t.Fatal("requisições inválidas não podem registrar eventos")
	}

	// Ainda não pago: contabilizado como ignorado e a chave não fica presa (o aviso
	// posterior de pagamento do mesmo txid precisa ser processado).
	resultado, err := a.webhook(corpo, nil, "seg-token")
	if err != nil {
		t.Fatalf("webhook PIX pendente: %v", err)
	}
	if resultado.Recebidos != 1 || resultado.Ignorados != 1 || resultado.Processados != 0 || resultado.Duplicados != 0 {
		t.Fatalf("resultado pendente inesperado: %+v", resultado)
	}
	if len(a.eventos.itens) != 0 {
		t.Fatalf("evento de PIX ainda não pago não pode ficar retido: %+v", a.eventos.itens)
	}
	if a.repo.assinaturas[inicio.Assinatura.ID].Status != StatusPendente {
		t.Fatal("PIX não pago não pode ativar a assinatura")
	}
	resultado, err = a.webhook(corpo, nil, "seg-token")
	if err != nil || resultado.Ignorados != 1 || resultado.Duplicados != 0 {
		t.Fatalf("reentrega de PIX pendente deveria ser reavaliada (ignorada): %+v / %v", resultado, err)
	}

	// Erro ao consultar o gateway devolve erro e libera o evento para reentrega.
	a.gw.erroConsulta = errors.New("gateway indisponivel")
	_, err = a.webhook(corpo, nil, "seg-token")
	if err == nil {
		t.Fatal("erro do gateway deveria retornar erro")
	}
	if len(a.eventos.itens) != 0 {
		t.Fatalf("evento com erro deveria ser removido: %+v", a.eventos.itens)
	}
	a.gw.erroConsulta = nil

	// Pagamento confirmado: o mesmo txid (avisado antes como pendente) agora ativa a assinatura.
	pagoEm := a.agora.Add(2 * time.Minute)
	a.agora = pagoEm
	a.pagarPix(txid, pagoEm)
	resultado, err = a.webhook(corpo, nil, "seg-token")
	if err != nil {
		t.Fatalf("webhook PIX pago: %v", err)
	}
	if resultado.Recebidos != 1 || resultado.Processados != 1 || resultado.Ignorados != 0 || resultado.Duplicados != 0 {
		t.Fatalf("resultado pago inesperado: %+v", resultado)
	}
	ass := a.repo.assinaturas[inicio.Assinatura.ID]
	if ass.Status != StatusAtiva || ass.InicioEm == nil || ass.FimEm == nil || !ass.InicioEm.Equal(pagoEm) || !ass.FimEm.Equal(pagoEm.AddDate(0, 1, 0)) {
		t.Fatalf("assinatura não ativada corretamente: %+v", ass)
	}
	pag := a.repo.pagamentos[inicio.Pagamento.ID]
	if pag.Status != pagamento.StatusPago || pag.PagoEm == nil || !pag.PagoEm.Equal(pagoEm) {
		t.Fatalf("pagamento não confirmado: %+v", pag)
	}
	if len(a.eventos.processados) != 1 {
		t.Fatalf("evento pago deveria estar marcado como processado: %+v", a.eventos.processados)
	}

	// Reentrega após o processamento é duplicada e não altera nada.
	resultado, err = a.webhook(corpo, nil, "seg-token")
	if err != nil || resultado.Duplicados != 1 || resultado.Processados != 0 || resultado.Recebidos != 1 {
		t.Fatalf("reentrega após processado deveria ser duplicada: %+v / %v", resultado, err)
	}

	// PIX pago sem pagamento local é ignorado e não fixa a chave.
	a.gw.statusPix["tx-desconhecido"] = pagamento.StatusCobrancaPix{TxID: "tx-desconhecido", Pago: true}
	resultado, err = a.webhook(`{"pix":[{"txid":"tx-desconhecido"}]}`, nil, "seg-token")
	if err != nil {
		t.Fatalf("webhook PIX desconhecido: %v", err)
	}
	if resultado.Ignorados != 1 || resultado.Processados != 0 {
		t.Fatalf("PIX pago sem pagamento local deveria ser ignorado: %+v", resultado)
	}
	if _, existe := a.eventos.itens["efipay|pix:tx-desconhecido"]; existe {
		t.Fatalf("PIX desconhecido não pode fixar a chave do evento: %+v", a.eventos.itens)
	}

	// Sem token configurado no serviço, o webhook recusa tudo.
	semToken := Novo(Dependencias{Repo: a.repo, Pagamentos: a.repo, Eventos: a.eventos, Gateway: a.gw})
	_, err = semToken.ProcessarWebhook(ctx, []byte(corpo), nil, "qualquer")
	exigirAppErr(t, err, http.StatusForbidden, "webhook_invalido")
}

func TestProcessarWebhookNotificacoesEfi(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()
	a.gw.pagoCartao = false
	pendente, err := a.iniciarCartao("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar cartão pendente: %v", err)
	}
	assID := pendente.Assinatura.ID
	subID := "sub-" + assID
	chargeID := pendente.Pagamento.GatewayID

	a.gw.notificacoes["top-1"] = &pagamento.Notificacao{Eventos: []pagamento.EventoNotificacao{
		{Tipo: "subscription_charge", CobrancaID: chargeID, AssinaturaID: subID, Status: "paid"},
		{Tipo: "subscription", AssinaturaID: subID, Status: "active"},
		{Tipo: "charge", CobrancaID: "cobranca-alheia", Status: "paid"},
	}}
	// A Efí envia o token em formulário (notification=...).
	resultado, err := a.webhook("notification=top-1", url.Values{"notification": {"top-1"}}, "seg-token")
	if err != nil {
		t.Fatalf("webhook notificação: %v", err)
	}
	if resultado.Recebidos != 1 || resultado.Processados != 1 || resultado.Ignorados != 2 || resultado.Duplicados != 0 {
		t.Fatalf("resultado da notificação inesperado: %+v", resultado)
	}
	ass := a.repo.assinaturas[assID]
	if ass.Status != StatusAtiva || ass.InicioEm == nil || !ass.FimEm.Equal(a.agora.AddDate(0, 1, 0)) || ass.GatewayID != subID {
		t.Fatalf("assinatura no cartão não ativada pela notificação: %+v", ass)
	}
	if pag := a.repo.pagamentos[pendente.Pagamento.ID]; pag.Status != pagamento.StatusPago || pag.PagoEm == nil {
		t.Fatalf("pagamento do cartão não confirmado: %+v", pag)
	}
	// Reentrega (mesmo token) é duplicada e a Efí não é consultada de novo.
	a.gw.erroNotif = errors.New("nao deveria consultar")
	resultado, err = a.webhook("notification=top-1", url.Values{"notification": {"top-1"}}, "seg-token")
	if err != nil || resultado.Duplicados != 1 {
		t.Fatalf("reentrega da notificação deveria ser duplicada: %+v / %v", resultado, err)
	}
	a.gw.erroNotif = nil

	// Notificação JSON (sem formulário).
	a.gw.notificacoes["top-json"] = &pagamento.Notificacao{Eventos: []pagamento.EventoNotificacao{
		{Tipo: "subscription_charge", CobrancaID: "cobranca-desconhecida", AssinaturaID: "", Status: "paid"},
	}}
	resultado, err = a.webhook(`{"notification":"top-json"}`, nil, "seg-token")
	if err != nil || resultado.Ignorados != 1 || resultado.Processados != 0 {
		t.Fatalf("notificação JSON desconhecida: %+v / %v", resultado, err)
	}

	// Renovação do cartão gerada pela própria Efí (cobrança sem pagamento local).
	fimAnterior := a.agora.Add(2 * 24 * time.Hour)
	a.repo.assinaturas[assID].FimEm = &fimAnterior
	a.gw.notificacoes["top-renovacao"] = &pagamento.Notificacao{Eventos: []pagamento.EventoNotificacao{
		{Tipo: "subscription_charge", CobrancaID: "charge-renovacao-1", AssinaturaID: subID, Status: "paid"},
	}}
	resultado, err = a.webhook(`{"notification":"top-renovacao"}`, nil, "seg-token")
	if err != nil {
		t.Fatalf("webhook renovação cartão: %v", err)
	}
	if resultado.Processados != 1 {
		t.Fatalf("renovação do cartão deveria ser processada: %+v", resultado)
	}
	renovada := a.repo.assinaturas[assID]
	if !renovada.FimEm.Equal(fimAnterior.AddDate(0, 1, 0)) {
		t.Fatalf("fim_em deveria ser estendido a partir do fim anterior: %v, quer %v", renovada.FimEm, fimAnterior.AddDate(0, 1, 0))
	}
	pagRenovacao, err := a.repo.BuscarPagamentoPorGatewayID(ctx, pagamento.GatewayEfi, "charge-renovacao-1")
	if err != nil || pagRenovacao.Status != pagamento.StatusPago || pagRenovacao.Tipo != TipoPagamentoRenovacao || pagRenovacao.ValorCentavos != 19990 {
		t.Fatalf("pagamento de renovação não registrado: %+v / %v", pagRenovacao, err)
	}

	// Agente suspenso pelo gating é republicado quando o pagamento é confirmado.
	a.agentes["agente-1"].Status = "suspenso"
	a.gw.notificacoes["top-renovacao-2"] = &pagamento.Notificacao{Eventos: []pagamento.EventoNotificacao{
		{Tipo: "subscription_charge", CobrancaID: "charge-renovacao-2", AssinaturaID: subID, Status: "paid"},
	}}
	if _, err := a.webhook(`{"notification":"top-renovacao-2"}`, nil, "seg-token"); err != nil {
		t.Fatalf("webhook renovação 2: %v", err)
	}
	if a.agentes["agente-1"].Status != "publicado" {
		t.Fatalf("pagamento confirmado deveria regularizar o agente: %+v", a.agentes["agente-1"])
	}

	// Assinatura cancelada pela Efí: cancela localmente e suspende o agente publicado.
	a.gw.notificacoes["top-cancel"] = &pagamento.Notificacao{Eventos: []pagamento.EventoNotificacao{
		{Tipo: "subscription", AssinaturaID: subID, Status: "canceled"},
	}}
	resultado, err = a.webhook(`{"notification":"top-cancel"}`, nil, "seg-token")
	if err != nil || resultado.Processados != 1 {
		t.Fatalf("webhook cancelamento: %+v / %v", resultado, err)
	}
	if a.repo.assinaturas[assID].Status != StatusCancelada || a.agentes["agente-1"].Status != "suspenso" {
		t.Fatalf("cancelamento pela Efí não aplicado: %+v / %+v", a.repo.assinaturas[assID], a.agentes["agente-1"])
	}
	if ativa, _ := a.svc.TemAtiva(ctx, "agente-1"); ativa {
		t.Fatal("assinatura cancelada não pode continuar ativa")
	}

	// Pagamento posterior para assinatura cancelada é ignorado.
	a.gw.notificacoes["top-pos-cancel"] = &pagamento.Notificacao{Eventos: []pagamento.EventoNotificacao{
		{Tipo: "subscription_charge", CobrancaID: "charge-pos-cancel", AssinaturaID: subID, Status: "paid"},
	}}
	resultado, err = a.webhook(`{"notification":"top-pos-cancel"}`, nil, "seg-token")
	if err != nil || resultado.Processados != 0 || resultado.Ignorados != 1 {
		t.Fatalf("pagamento após cancelamento deveria ser ignorado: %+v / %v", resultado, err)
	}
	if a.repo.assinaturas[assID].Status != StatusCancelada {
		t.Fatal("assinatura cancelada não pode ser reativada por pagamento")
	}

	// Cobrança pendente marcada como não paga (unpaid) vira falhou.
	b := novoAmbiente(t, true)
	b.gw.pagoCartao = false
	pendenteB, err := b.iniciarCartao("agente-2", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar cartão pendente B: %v", err)
	}
	b.gw.notificacoes["top-unpaid"] = &pagamento.Notificacao{Eventos: []pagamento.EventoNotificacao{
		{Tipo: "subscription_charge", CobrancaID: pendenteB.Pagamento.GatewayID, AssinaturaID: "sub-" + pendenteB.Assinatura.ID, Status: "unpaid"},
	}}
	resultado, err = b.webhook(`{"notification":"top-unpaid"}`, nil, "seg-token")
	if err != nil || resultado.Processados != 1 {
		t.Fatalf("webhook unpaid: %+v / %v", resultado, err)
	}
	pagB := b.repo.pagamentos[pendenteB.Pagamento.ID]
	if pagB.Status != pagamento.StatusFalhou || pagB.payload().Motivo != "gateway:unpaid" {
		t.Fatalf("pagamento unpaid deveria ficar falhou: %+v (%+v)", pagB, pagB.payload())
	}
	if b.repo.assinaturas[pendenteB.Assinatura.ID].Status != StatusPendente {
		t.Fatal("assinatura pendente com cobrança não paga não pode ser ativada")
	}

	// Erro ao consultar a notificação: 502 e evento liberado.
	b.gw.notificacoes["top-erro"] = &pagamento.Notificacao{}
	b.gw.erroNotif = errors.New("fora do ar")
	_, err = b.webhook(`{"notification":"top-erro"}`, nil, "seg-token")
	exigirAppErr(t, err, http.StatusBadGateway, "pagamento_gateway_falhou")
	if _, ok := b.eventos.itens["efipay|notif:top-erro"]; ok {
		t.Fatal("evento com erro deveria ser removido para reentrega")
	}
	b.gw.erroNotif = nil
}

// ---------------------------------------------------------------------------
// Manutenção (worker)
// ---------------------------------------------------------------------------

func TestManutencao(t *testing.T) {
	a := novoAmbiente(t, true)
	ctx := context.Background()

	// 1) Assinatura ativa vencida de agente publicado -> expirada + agente suspenso.
	vencida := &Assinatura{ID: "ass-vencida", AgenteID: "agente-1", Plano: PlanoMensal, Status: StatusAtiva}
	inicioV := a.agora.AddDate(0, -1, 0)
	fimV := a.agora.Add(-time.Hour)
	vencida.InicioEm, vencida.FimEm = &inicioV, &fimV
	if err := a.repo.Criar(ctx, vencida); err != nil {
		t.Fatalf("preparar vencida: %v", err)
	}
	// 2) Assinatura ativa vencida de agente em rascunho -> expirada, agente continua rascunho.
	vencidaRascunho := &Assinatura{ID: "ass-vencida-2", AgenteID: "agente-2", Plano: PlanoMensal, Status: StatusAtiva}
	vencidaRascunho.InicioEm, vencidaRascunho.FimEm = &inicioV, &fimV
	if err := a.repo.Criar(ctx, vencidaRascunho); err != nil {
		t.Fatalf("preparar vencida 2: %v", err)
	}

	relatorio, err := a.svc.Manutencao(ctx)
	if err != nil {
		t.Fatalf("Manutencao: %v", err)
	}
	if relatorio.Expiradas != 2 || relatorio.RenovacoesCriadas != 0 {
		t.Fatalf("relatório inesperado: %+v", relatorio)
	}
	if a.repo.assinaturas["ass-vencida"].Status != StatusExpirada || a.repo.assinaturas["ass-vencida-2"].Status != StatusExpirada {
		t.Fatal("assinaturas vencidas deveriam ficar expiradas")
	}
	if a.agentes["agente-1"].Status != "suspenso" || a.agentes["agente-2"].Status != "rascunho" {
		t.Fatalf("gating de suspensão inesperado: %+v / %+v", a.agentes["agente-1"], a.agentes["agente-2"])
	}
	if ativa, _ := a.svc.TemAtiva(ctx, "agente-1"); ativa {
		t.Fatal("assinatura expirada não pode continuar ativa")
	}

	// 3) Assinatura PIX ativa vencendo em 2 dias -> gera renovação PIX pendente.
	b := novoAmbiente(t, true)
	vencendo := &Assinatura{ID: "ass-vencendo", AgenteID: "agente-1", Plano: PlanoMensal, Status: StatusAtiva}
	inicioB := b.agora.AddDate(0, -1, 0)
	fimB := b.agora.Add(2 * 24 * time.Hour)
	vencendo.InicioEm, vencendo.FimEm = &inicioB, &fimB
	if err := b.repo.Criar(ctx, vencendo); err != nil {
		t.Fatalf("preparar vencendo: %v", err)
	}
	// 4) Assinatura no cartão vencendo (tem gateway_id) -> não gera cobrança (Efí renova).
	noCartao := &Assinatura{ID: "ass-cartao", AgenteID: "agente-2", Plano: PlanoMensal, Status: StatusAtiva, GatewayID: "sub-cartao"}
	noCartao.InicioEm, noCartao.FimEm = &inicioB, &fimB
	if err := b.repo.Criar(ctx, noCartao); err != nil {
		t.Fatalf("preparar cartão: %v", err)
	}
	// 5) Assinatura que vence em 10 dias -> fora da janela de renovação.
	distante := &Assinatura{ID: "ass-distante", AgenteID: "agente-1", Plano: PlanoAnual, Status: StatusAtiva}
	inicioD := b.agora.AddDate(0, -2, 0)
	fimD := b.agora.Add(10 * 24 * time.Hour)
	distante.InicioEm, distante.FimEm = &inicioD, &fimD
	if err := b.repo.Criar(ctx, distante); err != nil {
		t.Fatalf("preparar distante: %v", err)
	}

	relatorio, err = b.svc.Manutencao(ctx)
	if err != nil {
		t.Fatalf("Manutencao B: %v", err)
	}
	if relatorio.Expiradas != 0 || relatorio.RenovacoesCriadas != 1 {
		t.Fatalf("relatório B inesperado: %+v", relatorio)
	}
	if len(b.gw.pixChamadas) != 1 || b.gw.pixChamadas[0].ValorCentavos != 19990 || !strings.Contains(b.gw.pixChamadas[0].Descricao, "renovação") {
		t.Fatalf("cobrança de renovação inesperada: %+v", b.gw.pixChamadas)
	}
	pendentes, err := b.repo.ListarPendentesPorAssinatura(ctx, "ass-vencendo")
	if err != nil || len(pendentes) != 1 {
		t.Fatalf("renovação pendente não criada: %+v / %v", pendentes, err)
	}
	renovacao := pendentes[0]
	payload := renovacao.payload()
	if renovacao.Tipo != TipoPagamentoRenovacao || renovacao.ValorCentavos != 19990 || payload.FormaPagamento != pagamento.FormaPix || payload.CopiaECola != "copia-"+payload.TxID {
		t.Fatalf("pagamento de renovação inesperado: %+v (%+v)", renovacao, payload)
	}

	// Rodar de novo não duplica a renovação enquanto ela está pendente.
	relatorio, err = b.svc.Manutencao(ctx)
	if err != nil || relatorio.RenovacoesCriadas != 0 || len(b.gw.pixChamadas) != 1 {
		t.Fatalf("renovação não deveria duplicar: %+v / %v (chamadas=%d)", relatorio, err, len(b.gw.pixChamadas))
	}

	// Pagando a renovação: o ciclo é estendido a partir do fim anterior e o agente suspenso volta.
	b.agentes["agente-1"].Status = "suspenso"
	pagoEm := b.agora.Add(time.Minute)
	b.agora = pagoEm
	b.pagarPix(renovacao.GatewayID, pagoEm)
	resultado, err := b.webhook(`{"pix":[{"txid":"`+renovacao.GatewayID+`"}]}`, nil, "seg-token")
	if err != nil || resultado.Processados != 1 {
		t.Fatalf("webhook renovação: %+v / %v", resultado, err)
	}
	renovada := b.repo.assinaturas["ass-vencendo"]
	if !renovada.FimEm.Equal(fimB.AddDate(0, 1, 0)) || renovada.Status != StatusAtiva {
		t.Fatalf("fim_em deveria ser estendido a partir do fim anterior: %v, quer %v", renovada.FimEm, fimB.AddDate(0, 1, 0))
	}
	if b.agentes["agente-1"].Status != "publicado" {
		t.Fatalf("pagamento da renovação deveria regularizar o agente: %+v", b.agentes["agente-1"])
	}

	// Sem gateway configurado, a manutenção só expira (não tenta renovar).
	c := novoAmbiente(t, false)
	vencendoC := &Assinatura{ID: "ass-c", AgenteID: "agente-1", Plano: PlanoMensal, Status: StatusAtiva}
	fimC := c.agora.Add(24 * time.Hour)
	vencendoC.InicioEm, vencendoC.FimEm = &inicioB, &fimC
	if err := c.repo.Criar(ctx, vencendoC); err != nil {
		t.Fatalf("preparar C: %v", err)
	}
	relatorio, err = c.svc.Manutencao(ctx)
	if err != nil || relatorio.RenovacoesCriadas != 0 || relatorio.Expiradas != 0 {
		t.Fatalf("manutenção sem gateway inesperada: %+v / %v", relatorio, err)
	}
}

func TestSerializacaoPayloadEResultado(t *testing.T) {
	// Garante que o payload JSON é serializado de forma válida e que os campos
	// públicos (Pix, Pagamento, Assinatura) são serializáveis sem vazar segredos.
	a := novoAmbiente(t, true)
	resultado, err := a.iniciarPix("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar PIX: %v", err)
	}
	dados := marshalPayload(payloadPagamento{FormaPagamento: pagamento.FormaPix, Plano: PlanoMensal, TxID: "x", CreditoCentavos: 10})
	if !json.Valid(dados) {
		t.Fatalf("payload inválido: %s", dados)
	}
	serializado, err := json.Marshal(resultado)
	if err != nil {
		t.Fatalf("serializar resultado: %v", err)
	}
	if !strings.Contains(string(serializado), resultado.Pix.CopiaECola) || !strings.Contains(string(serializado), `"plano":"mensal"`) {
		t.Fatalf("resultado serializado inesperado: %s", serializado)
	}
}

func TestAvisoDeAssinaturaConfirmada(t *testing.T) {
	a := novoAmbiente(t, true)
	inicio, err := a.iniciarPix("agente-1", PlanoMensal)
	if err != nil {
		t.Fatalf("Iniciar PIX: %v", err)
	}
	// Criar o PIX ainda não confirma a assinatura: nenhum aviso.
	if len(a.avisos) != 0 {
		t.Fatalf("não deveria avisar antes do pagamento: %v", a.avisos)
	}
	a.pagarPix(inicio.Pagamento.GatewayID, a.agora)
	if _, err := a.webhook(`{"pix":[{"txid":"`+inicio.Pagamento.GatewayID+`"}]}`, nil, "seg-token"); err != nil {
		t.Fatalf("webhook PIX: %v", err)
	}
	if len(a.avisos) != 1 || a.avisos[0] != "agente-1:mensal:ativa" {
		t.Fatalf("aviso de assinatura confirmada inesperado: %v", a.avisos)
	}

	// Repetir a entrega (duplicada) não dispara novo aviso.
	if _, err := a.webhook(`{"pix":[{"txid":"`+inicio.Pagamento.GatewayID+`"}]}`, nil, "seg-token"); err != nil {
		t.Fatalf("reentrega: %v", err)
	}
	if len(a.avisos) != 1 {
		t.Fatalf("reentrega não pode repetir o aviso: %v", a.avisos)
	}
}

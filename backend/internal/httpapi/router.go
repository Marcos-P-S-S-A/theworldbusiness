// Package httpapi expõe a API HTTP do TheWorldBusiness.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agendamento"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/canais"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conta"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/motor"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/push"
)

// Deps reúne os serviços usados pelos handlers.
type Deps struct {
	Logger      *slog.Logger
	Ready       func(ctx context.Context) error
	Auth        *auth.Service
	Empresa     *empresa.Service
	Agente      *agente.Service
	Catalogo    *catalogo.Service
	Assinatura  *assinatura.Service
	Motor       *motor.Service
	Canais      *canais.Service
	Agendamento *agendamento.Service
	Push        *push.Service
	Conta       *conta.Service
	FrontendURL string
}

type servidor struct {
	deps   Deps
	logger *slog.Logger
}

// NewRouter monta as rotas da API e a cadeia de middlewares.
func NewRouter(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	s := &servidor{deps: d, logger: d.Logger}

	mux := http.NewServeMux()

	// Infraestrutura
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)

	// Autenticação
	mux.HandleFunc("POST /v1/auth/registro", s.registrar)
	mux.HandleFunc("POST /v1/auth/login", s.login)
	mux.HandleFunc("POST /v1/auth/refresh", s.refresh)
	mux.HandleFunc("POST /v1/auth/logout", s.logout)
	mux.Handle("GET /v1/me", s.autenticado(http.HandlerFunc(s.me)))
	mux.Handle("DELETE /v1/me", s.autenticado(http.HandlerFunc(s.excluirConta))) // exclusão da conta (senha no corpo)

	// Empresa
	mux.Handle("GET /v1/empresa", s.autenticado(http.HandlerFunc(s.obterEmpresa)))
	mux.Handle("PUT /v1/empresa", s.autenticado(http.HandlerFunc(s.atualizarEmpresa)))

	// Agentes
	mux.Handle("GET /v1/agentes", s.autenticado(http.HandlerFunc(s.listarAgentes)))
	mux.Handle("POST /v1/agentes", s.autenticado(http.HandlerFunc(s.criarAgente)))
	mux.Handle("GET /v1/agentes/{id}", s.autenticado(http.HandlerFunc(s.obterAgente)))
	mux.Handle("PUT /v1/agentes/{id}", s.autenticado(http.HandlerFunc(s.atualizarAgente)))
	mux.Handle("DELETE /v1/agentes/{id}", s.autenticado(http.HandlerFunc(s.excluirAgente)))
	mux.Handle("POST /v1/agentes/{id}/teste", s.autenticado(http.HandlerFunc(s.testarAgente)))
	mux.Handle("POST /v1/agentes/{id}/publicar", s.autenticado(http.HandlerFunc(s.publicarAgente)))
	mux.Handle("POST /v1/agentes/{id}/despublicar", s.autenticado(http.HandlerFunc(s.despublicarAgente)))
	mux.Handle("PUT /v1/agentes/{id}/manual", s.autenticado(http.HandlerFunc(s.enviarManual)))
	mux.Handle("DELETE /v1/agentes/{id}/manual", s.autenticado(http.HandlerFunc(s.removerManual)))

	// Catálogo
	mux.Handle("GET /v1/agentes/{id}/catalogo", s.autenticado(http.HandlerFunc(s.listarCatalogo)))
	mux.Handle("POST /v1/agentes/{id}/catalogo", s.autenticado(http.HandlerFunc(s.criarItemCatalogo)))
	mux.Handle("PUT /v1/catalogo/{itemId}", s.autenticado(http.HandlerFunc(s.atualizarItemCatalogo)))
	mux.Handle("DELETE /v1/catalogo/{itemId}", s.autenticado(http.HandlerFunc(s.excluirItemCatalogo)))

	// Assinatura
	mux.HandleFunc("GET /v1/planos", s.listarPlanos)
	mux.Handle("GET /v1/agentes/{id}/assinatura", s.autenticado(http.HandlerFunc(s.consultarAssinatura)))
	mux.Handle("POST /v1/agentes/{id}/assinatura", s.autenticado(http.HandlerFunc(s.criarAssinatura)))
	mux.Handle("POST /v1/assinaturas/{id}/cancelar", s.autenticado(http.HandlerFunc(s.cancelarAssinatura)))
	mux.HandleFunc("POST /webhooks/efipay", s.receberWebhookEfipay)

	// Canais Meta e widget do site
	mux.Handle("GET /v1/agentes/{id}/canais", s.autenticado(http.HandlerFunc(s.listarCanais)))
	mux.Handle("POST /v1/agentes/{id}/canais/meta", s.autenticado(http.HandlerFunc(s.iniciarMeta)))
	mux.Handle("DELETE /v1/canais/{canalId}", s.autenticado(http.HandlerFunc(s.excluirCanal)))
	mux.HandleFunc("GET /v1/canais/meta/callback", s.callbackMeta)
	mux.HandleFunc("GET /webhooks/meta", s.verificarWebhookMeta)
	mux.HandleFunc("POST /webhooks/meta", s.receberWebhookMeta)
	mux.HandleFunc("GET /widget.js", s.widgetScript)
	mux.HandleFunc("POST /v1/widget/{chave}/mensagens", s.conversarWidget)

	// Experiência do cliente no widget/app: vitrine, horários e agendamento.
	mux.HandleFunc("GET /v1/widget/{chave}", s.abrirVitrineWidget)
	mux.HandleFunc("GET /v1/widget/{chave}/horarios", s.horariosWidget)
	mux.HandleFunc("POST /v1/widget/{chave}/agendamentos", s.agendarWidget)

	// Notificações push: registro do token do aparelho/navegador do usuário logado.
	mux.Handle("POST /v1/dispositivos", s.autenticado(http.HandlerFunc(s.registrarDispositivo)))
	mux.Handle("DELETE /v1/dispositivos", s.autenticado(http.HandlerFunc(s.removerDispositivo)))

	// Rotas não encontradas respondem em JSON.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.escreverErro(w, r, apperr.NaoEncontrado("rota_nao_encontrada", "Rota não encontrada."))
	})

	var h http.Handler = mux
	h = s.comCORS(h)
	h = s.comRecuperacao(h)
	h = s.comLogging(h)
	return h
}

// autenticado exige Bearer token válido e coloca o usuário no contexto.
func (s *servidor) autenticado(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.deps.Auth == nil {
			s.escreverErro(w, r, apperr.Novo(http.StatusServiceUnavailable, "servico_indisponivel", "Serviço de autenticação indisponível."))
			return
		}
		cabecalho := strings.TrimSpace(r.Header.Get("Authorization"))
		const prefixo = "Bearer "
		if len(cabecalho) <= len(prefixo) || !strings.EqualFold(cabecalho[:len(prefixo)], prefixo) {
			s.escreverErro(w, r, apperr.NaoAutorizado("token_ausente", "Faça login para continuar."))
			return
		}
		token := strings.TrimSpace(cabecalho[len(prefixo):])
		usuario, err := s.deps.Auth.Autenticar(r.Context(), token)
		if err != nil {
			s.escreverErro(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), chaveUsuario, usuario)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func usuarioDaRequisicao(r *http.Request) (auth.Usuario, bool) {
	usuario, ok := r.Context().Value(chaveUsuario).(auth.Usuario)
	return usuario, ok
}

func (s *servidor) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *servidor) readyz(w http.ResponseWriter, r *http.Request) {
	if s.deps.Ready == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "indisponivel"})
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), 2*timeSegundos)
	defer cancelar()
	if err := s.deps.Ready(ctx); err != nil {
		s.logger.Warn("readyz: dependencia indisponivel", "request_id", idDaRequisicao(r), "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "indisponivel"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

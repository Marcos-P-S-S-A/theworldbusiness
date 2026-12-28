package httpapi

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
)

const limitePayloadWebhookEfi = 256 << 10 // 256 KB

func (s *servidor) assinaturaDisponivel(w http.ResponseWriter, r *http.Request) bool {
	if s.deps.Assinatura == nil {
		s.escreverErro(w, r, errServicoIndisponivel())
		return false
	}
	return true
}

func (s *servidor) listarPlanos(w http.ResponseWriter, r *http.Request) {
	if !s.assinaturaDisponivel(w, r) {
		return
	}
	planos, err := s.deps.Assinatura.ListarPlanos(r.Context())
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"planos": planos})
}

func (s *servidor) consultarAssinatura(w http.ResponseWriter, r *http.Request) {
	if !s.assinaturaDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	agenteID := r.PathValue("id")
	// Valida a posse do agente antes de expor a assinatura.
	if _, err := s.deps.Agente.Obter(r.Context(), usuario.ID, agenteID); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	assinaturaAtual, err := s.deps.Assinatura.ConsultarDoAgente(r.Context(), agenteID)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, assinaturaAtual)
}

// criarAssinatura contrata uma assinatura (PIX ou cartão recorrente) ou faz upgrade
// do plano (mensal -> anual) com crédito pelo tempo já pago.
func (s *servidor) criarAssinatura(w http.ResponseWriter, r *http.Request) {
	if !s.assinaturaDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	var entrada assinatura.EntradaIniciar
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	resultado, err := s.deps.Assinatura.Iniciar(r.Context(), usuario.ID, r.PathValue("id"), entrada)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, resultado)
}

// cancelarAssinatura cancela a assinatura do agente do usuário.
func (s *servidor) cancelarAssinatura(w http.ResponseWriter, r *http.Request) {
	if !s.assinaturaDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	cancelada, err := s.deps.Assinatura.Cancelar(r.Context(), usuario.ID, r.PathValue("id"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cancelada)
}

// receberWebhookEfipay recebe as notificações da Efí Pay (POST /webhooks/efipay?token=...).
// O token do query string (EFIPAY_WEBHOOK_TOKEN) é conferido em tempo constante; o
// conteúdo (token de notificação ou lista de txids PIX) é sempre reconfirmado no gateway.
func (s *servidor) receberWebhookEfipay(w http.ResponseWriter, r *http.Request) {
	if !s.assinaturaDisponivel(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, limitePayloadWebhookEfi)
	corpo, err := io.ReadAll(r.Body)
	if err != nil {
		s.escreverErro(w, r, apperr.BadRequest("payload_invalido", "Payload do webhook inválido."))
		return
	}
	form := url.Values{}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/x-www-form-urlencoded") {
		if valores, err := url.ParseQuery(string(corpo)); err == nil {
			form = valores
		}
	}
	if form.Get("notification") == "" {
		if notificacao := r.URL.Query().Get("notification"); notificacao != "" {
			form.Set("notification", notificacao)
		}
	}
	token := r.URL.Query().Get("token")
	if token == "" {
		token = r.Header.Get("X-Webhook-Token")
	}
	resultado, err := s.deps.Assinatura.ProcessarWebhook(r.Context(), corpo, form, token)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resultado)
}

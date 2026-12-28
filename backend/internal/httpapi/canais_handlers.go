package httpapi

import (
	"io"
	"net/http"
	"strings"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/canais"
)

const limitePayloadWebhook = 2 << 20 // 2 MB

// canaisDisponivel responde 503 quando o serviço de canais não foi ligado no router.
func (s *servidor) canaisDisponivel(w http.ResponseWriter, r *http.Request) bool {
	if s.deps.Canais == nil {
		s.escreverErro(w, r, errServicoIndisponivel())
		return false
	}
	return true
}

func (s *servidor) listarCanais(w http.ResponseWriter, r *http.Request) {
	if !s.canaisDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	lista, err := s.deps.Canais.Listar(r.Context(), usuario.ID, r.PathValue("id"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canais": lista})
}

func (s *servidor) iniciarMeta(w http.ResponseWriter, r *http.Request) {
	if !s.canaisDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	url, err := s.deps.Canais.IniciarMeta(r.Context(), usuario.ID, r.PathValue("id"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

func (s *servidor) excluirCanal(w http.ResponseWriter, r *http.Request) {
	if !s.canaisDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	if err := s.deps.Canais.Excluir(r.Context(), usuario.ID, r.PathValue("canalId")); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// callbackMeta recebe o retorno do OAuth da Meta (redirecionamento público do
// navegador, validado pelo state assinado e pelo vínculo usuário/agente).
func (s *servidor) callbackMeta(w http.ResponseWriter, r *http.Request) {
	if !s.canaisDisponivel(w, r) {
		return
	}
	query := r.URL.Query()
	if erro := strings.TrimSpace(query.Get("error")); erro != "" {
		s.logger.Warn("oauth meta negado", "error", erro, "descricao", query.Get("error_description"))
		s.escreverErro(w, r, apperr.BadRequest("oauth_negado", "A autorização na Meta foi cancelada ou recusada."))
		return
	}
	resultado, err := s.deps.Canais.ConcluirMeta(r.Context(), query.Get("code"), query.Get("state"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resultado)
}

// verificarWebhookMeta responde à verificação GET da Meta (hub.mode, hub.verify_token, hub.challenge).
func (s *servidor) verificarWebhookMeta(w http.ResponseWriter, r *http.Request) {
	if !s.canaisDisponivel(w, r) {
		return
	}
	query := r.URL.Query()
	desafio, err := s.deps.Canais.VerificarWebhook(query.Get("hub.mode"), query.Get("hub.verify_token"), query.Get("hub.challenge"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, desafio)
}

// receberWebhookMeta recebe os eventos POST da Meta; exige X-Hub-Signature-256 válida.
func (s *servidor) receberWebhookMeta(w http.ResponseWriter, r *http.Request) {
	if !s.canaisDisponivel(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, limitePayloadWebhook)
	corpo, err := io.ReadAll(r.Body)
	if err != nil || len(corpo) == 0 {
		s.escreverErro(w, r, apperr.BadRequest("payload_invalido", "Payload do webhook inválido."))
		return
	}
	resultado, err := s.deps.Canais.ProcessarWebhook(r.Context(), corpo, r.Header.Get("X-Hub-Signature-256"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resultado)
}

// widgetScript serve o script de incorporação do widget do site (GET /widget.js).
func (s *servidor) widgetScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, canais.ScriptWidget)
}

type entradaMensagemWidget struct {
	Mensagem string `json:"mensagem"`
	Contato  string `json:"contato"`
}

// conversarWidget atende uma mensagem do visitante no widget público do site.
func (s *servidor) conversarWidget(w http.ResponseWriter, r *http.Request) {
	if !s.canaisDisponivel(w, r) {
		return
	}
	var entrada entradaMensagemWidget
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	resposta, err := s.deps.Canais.ConversarWidget(r.Context(), r.PathValue("chave"), entrada.Contato, entrada.Mensagem)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resposta)
}

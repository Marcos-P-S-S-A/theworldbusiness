package httpapi

import (
	"net/http"
)

func (s *servidor) listarPlanos(w http.ResponseWriter, r *http.Request) {
	if s.deps.Assinatura == nil {
		s.escreverErro(w, r, errServicoIndisponivel())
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

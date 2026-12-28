package httpapi

import (
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

func (s *servidor) pushDisponivel(w http.ResponseWriter, r *http.Request) bool {
	if s.deps.Push == nil {
		s.escreverErro(w, r, errServicoIndisponivel())
		return false
	}
	return true
}

type entradaDispositivo struct {
	Token      string `json:"token"`
	Plataforma string `json:"plataforma"`
}

// registrarDispositivo registra/atualiza o token de push do aparelho do usuário logado.
func (s *servidor) registrarDispositivo(w http.ResponseWriter, r *http.Request) {
	if !s.pushDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	var entrada entradaDispositivo
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	if err := s.deps.Push.Registrar(r.Context(), usuario.ID, entrada.Token, entrada.Plataforma); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// removerDispositivo desregistra o token de push do aparelho do usuário logado (logout).
func (s *servidor) removerDispositivo(w http.ResponseWriter, r *http.Request) {
	if !s.pushDisponivel(w, r) {
		return
	}
	usuario, _ := usuarioDaRequisicao(r)
	var entrada entradaDispositivo
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	if entrada.Token == "" && entrada.Plataforma == "" {
		s.escreverErro(w, r, apperr.ValidacaoCampo("token", "Informe o token do dispositivo."))
		return
	}
	if err := s.deps.Push.Remover(r.Context(), usuario.ID, entrada.Token); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

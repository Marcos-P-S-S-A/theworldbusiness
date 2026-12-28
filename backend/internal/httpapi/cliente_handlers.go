package httpapi

import (
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agendamento"
)

func (s *servidor) agendamentoDisponivel(w http.ResponseWriter, r *http.Request) bool {
	if s.deps.Agendamento == nil {
		s.escreverErro(w, r, errServicoIndisponivel())
		return false
	}
	return true
}

// abrirVitrineWidget devolve os dados públicos do agente do widget (vitrine do cliente).
func (s *servidor) abrirVitrineWidget(w http.ResponseWriter, r *http.Request) {
	if !s.agendamentoDisponivel(w, r) {
		return
	}
	vitrine, err := s.deps.Agendamento.Abrir(r.Context(), r.PathValue("chave"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, vitrine)
}

// horariosWidget lista os horários livres para agendar um item na data informada.
func (s *servidor) horariosWidget(w http.ResponseWriter, r *http.Request) {
	if !s.agendamentoDisponivel(w, r) {
		return
	}
	q := r.URL.Query()
	disponibilidade, err := s.deps.Agendamento.Horarios(r.Context(), r.PathValue("chave"), q.Get("item_id"), q.Get("data"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, disponibilidade)
}

// agendarWidget marca um horário para o cliente no widget/agente.
func (s *servidor) agendarWidget(w http.ResponseWriter, r *http.Request) {
	if !s.agendamentoDisponivel(w, r) {
		return
	}
	var entrada agendamento.EntradaAgendar
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	novo, err := s.deps.Agendamento.Agendar(r.Context(), r.PathValue("chave"), entrada)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, novo)
}

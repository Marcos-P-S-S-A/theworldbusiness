package httpapi

import (
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
)

func errUsuarioAusente() error {
	return apperr.NaoAutorizado("token_ausente", "Faça login para continuar.")
}

func (s *servidor) obterEmpresa(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	empresaAtual, err := s.deps.Empresa.Obter(r.Context(), usuario.ID)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, empresaAtual)
}

func (s *servidor) atualizarEmpresa(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	var entrada empresa.Entrada
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	atualizada, err := s.deps.Empresa.Atualizar(r.Context(), usuario.ID, entrada)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, atualizada)
}

package httpapi

import (
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
)

func (s *servidor) listarCatalogo(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	itens, err := s.deps.Catalogo.Listar(r.Context(), usuario.ID, r.PathValue("id"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"itens": itens})
}

func (s *servidor) criarItemCatalogo(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	var entrada catalogo.Entrada
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	criado, err := s.deps.Catalogo.Criar(r.Context(), usuario.ID, r.PathValue("id"), entrada)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, criado)
}

func (s *servidor) atualizarItemCatalogo(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	var entrada catalogo.Entrada
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	atualizado, err := s.deps.Catalogo.Atualizar(r.Context(), usuario.ID, r.PathValue("itemId"), entrada)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, atualizado)
}

func (s *servidor) excluirItemCatalogo(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	if err := s.deps.Catalogo.Excluir(r.Context(), usuario.ID, r.PathValue("itemId")); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

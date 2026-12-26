package httpapi

import (
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
)

type entradaRegistro struct {
	Nome  string `json:"nome"`
	Email string `json:"email"`
	Senha string `json:"senha"`
}

type entradaLogin struct {
	Email string `json:"email"`
	Senha string `json:"senha"`
}

type entradaRefresh struct {
	RefreshToken string `json:"refresh_token"`
}

func (s *servidor) registrar(w http.ResponseWriter, r *http.Request) {
	var entrada entradaRegistro
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	sessao, err := s.deps.Auth.Registrar(r.Context(), auth.EntradaRegistro{
		Nome:  entrada.Nome,
		Email: entrada.Email,
		Senha: entrada.Senha,
	})
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, sessao)
}

func (s *servidor) login(w http.ResponseWriter, r *http.Request) {
	var entrada entradaLogin
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	sessao, err := s.deps.Auth.Login(r.Context(), entrada.Email, entrada.Senha)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sessao)
}

func (s *servidor) refresh(w http.ResponseWriter, r *http.Request) {
	var entrada entradaRefresh
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	sessao, err := s.deps.Auth.Refresh(r.Context(), entrada.RefreshToken)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sessao)
}

func (s *servidor) logout(w http.ResponseWriter, r *http.Request) {
	var entrada entradaRefresh
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	if err := s.deps.Auth.Logout(r.Context(), entrada.RefreshToken); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) me(w http.ResponseWriter, r *http.Request) {
	usuario, ok := usuarioDaRequisicao(r)
	if !ok {
		s.escreverErro(w, r, errUsuarioAusente())
		return
	}
	perfil, err := s.deps.Auth.Perfil(r.Context(), usuario.ID)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, perfil)
}

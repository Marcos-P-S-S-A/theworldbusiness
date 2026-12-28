package httpapi

import "net/http"

type entradaExcluirConta struct {
	Senha string `json:"senha"`
}

// excluirConta apaga a conta do usuário logado e todos os dados vinculados.
// Exige a senha atual como confirmação; assinaturas recorrentes são canceladas antes.
func (s *servidor) excluirConta(w http.ResponseWriter, r *http.Request) {
	if s.deps.Conta == nil {
		s.escreverErro(w, r, errServicoIndisponivel())
		return
	}
	usuario, ok := usuarioDaRequisicao(r)
	if !ok {
		s.escreverErro(w, r, errUsuarioAusente())
		return
	}
	var entrada entradaExcluirConta
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	if err := s.deps.Conta.ExcluirConta(r.Context(), usuario.ID, entrada.Senha); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

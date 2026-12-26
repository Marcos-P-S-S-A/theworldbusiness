package httpapi

import (
	"io"
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

func (s *servidor) listarAgentes(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	agentes, err := s.deps.Agente.Listar(r.Context(), usuario.ID)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agentes": agentes})
}

func (s *servidor) criarAgente(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	var entrada agente.Entrada
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	criado, err := s.deps.Agente.Criar(r.Context(), usuario.ID, entrada)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, criado)
}

func (s *servidor) obterAgente(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	encontrado, err := s.deps.Agente.Obter(r.Context(), usuario.ID, r.PathValue("id"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, encontrado)
}

func (s *servidor) atualizarAgente(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	var entrada agente.Entrada
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	atualizado, err := s.deps.Agente.Atualizar(r.Context(), usuario.ID, r.PathValue("id"), entrada)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, atualizado)
}

func (s *servidor) excluirAgente(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	if err := s.deps.Agente.Excluir(r.Context(), usuario.ID, r.PathValue("id")); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) publicarAgente(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	publicado, err := s.deps.Agente.Publicar(r.Context(), usuario.ID, r.PathValue("id"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, publicado)
}

func (s *servidor) despublicarAgente(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	despublicado, err := s.deps.Agente.Despublicar(r.Context(), usuario.ID, r.PathValue("id"))
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, despublicado)
}

type entradaTeste struct {
	Mensagem string `json:"mensagem"`
}

func (s *servidor) testarAgente(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	var entrada entradaTeste
	if err := decodificarJSON(w, r, &entrada); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	if s.deps.Motor == nil {
		s.escreverErro(w, r, apperr.Novo(http.StatusServiceUnavailable, "servico_indisponivel", "Motor de conversa indisponível."))
		return
	}
	resposta, err := s.deps.Motor.Testar(r.Context(), usuario.ID, r.PathValue("id"), entrada.Mensagem)
	if err != nil {
		s.escreverErro(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resposta)
}

func (s *servidor) enviarManual(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)

	// Limite do corpo com pequena margem para o envelope multipart.
	r.Body = http.MaxBytesReader(w, r.Body, agente.TamanhoMaximoManualPDF+64*1024)
	if err := r.ParseMultipartForm(agente.TamanhoMaximoManualPDF + 1<<20); err != nil {
		s.escreverErro(w, r, apperr.ValidacaoCampo("arquivo", "Envie o PDF no campo \"arquivo\" (máx. 10 MB)."))
		return
	}
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}

	arquivo, cabecalho, err := r.FormFile("arquivo")
	if err != nil {
		s.escreverErro(w, r, apperr.ValidacaoCampo("arquivo", "Envie o PDF no campo \"arquivo\"."))
		return
	}
	defer func() { _ = arquivo.Close() }()

	conteudo, err := io.ReadAll(io.LimitReader(arquivo, agente.TamanhoMaximoManualPDF+1))
	if err != nil {
		s.escreverErro(w, r, apperr.ValidacaoCampo("arquivo", "Não foi possível ler o arquivo enviado."))
		return
	}
	if err := s.deps.Agente.SalvarManualPDF(r.Context(), usuario.ID, r.PathValue("id"), cabecalho.Filename, conteudo); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *servidor) removerManual(w http.ResponseWriter, r *http.Request) {
	usuario, _ := usuarioDaRequisicao(r)
	if err := s.deps.Agente.RemoverManualPDF(r.Context(), usuario.ID, r.PathValue("id")); err != nil {
		s.escreverErro(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

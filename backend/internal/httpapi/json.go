package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

// writeJSON escreve a resposta JSON com o status informado.
func writeJSON(w http.ResponseWriter, status int, corpo any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(corpo)
}

// escreverErro converte erros de aplicação em JSON; erros inesperados viram 500 genérico.
func (s *servidor) escreverErro(w http.ResponseWriter, r *http.Request, err error) {
	var erroApp *apperr.Error
	if errors.As(err, &erroApp) {
		writeJSON(w, erroApp.Status, map[string]any{"erro": erroApp})
		return
	}
	s.logger.Error("erro interno", "request_id", idDaRequisicao(r), "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"erro": apperr.Novo(http.StatusInternalServerError, "erro_interno", "Erro interno do servidor."),
	})
}

var errJSONInvalido = apperr.BadRequest("json_invalido", "Corpo da requisição inválido.")

func errServicoIndisponivel() error {
	return apperr.Novo(http.StatusServiceUnavailable, "servico_indisponivel", "Serviço indisponível no momento.")
}

// decodificarJSON lê um único objeto JSON (até 1 MB), rejeitando campos desconhecidos.
func decodificarJSON(w http.ResponseWriter, r *http.Request, destino any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decodificador := json.NewDecoder(r.Body)
	decodificador.DisallowUnknownFields()
	if err := decodificador.Decode(destino); err != nil {
		return errJSONInvalido
	}
	if err := decodificador.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apperr.BadRequest("json_invalido", "Envie um único objeto JSON no corpo da requisição.")
	}
	return nil
}

// Package apperr define os erros de aplicação com status HTTP e código estável.
package apperr

import "net/http"

// Error é um erro de aplicação exposto ao cliente da API.
type Error struct {
	Status   int               `json:"-"`
	Codigo   string            `json:"codigo"`
	Mensagem string            `json:"mensagem"`
	Campos   map[string]string `json:"campos,omitempty"`
}

func (e *Error) Error() string { return e.Mensagem }

// Novo cria um erro de aplicação com status e código informados.
func Novo(status int, codigo, mensagem string) *Error {
	return &Error{Status: status, Codigo: codigo, Mensagem: mensagem}
}

// Validacao representa erro de validação de campos (HTTP 422).
func Validacao(campos map[string]string) *Error {
	return &Error{
		Status:   http.StatusUnprocessableEntity,
		Codigo:   "validacao",
		Mensagem: "Dados inválidos.",
		Campos:   campos,
	}
}

// ValidacaoCampo representa erro de validação de um único campo.
func ValidacaoCampo(campo, mensagem string) *Error {
	return Validacao(map[string]string{campo: mensagem})
}

// BadRequest representa uma requisição malformada (HTTP 400).
func BadRequest(codigo, mensagem string) *Error {
	return Novo(http.StatusBadRequest, codigo, mensagem)
}

// NaoAutorizado representa falta de autenticação válida (HTTP 401).
func NaoAutorizado(codigo, mensagem string) *Error {
	return Novo(http.StatusUnauthorized, codigo, mensagem)
}

// PagamentoNecessario representa recurso bloqueado por assinatura inativa (HTTP 402).
func PagamentoNecessario(codigo, mensagem string) *Error {
	return Novo(http.StatusPaymentRequired, codigo, mensagem)
}

// NaoEncontrado representa recurso inexistente (HTTP 404).
func NaoEncontrado(codigo, mensagem string) *Error {
	return Novo(http.StatusNotFound, codigo, mensagem)
}

// Conflito representa conflito com o estado atual do recurso (HTTP 409).
func Conflito(codigo, mensagem string) *Error {
	return Novo(http.StatusConflict, codigo, mensagem)
}

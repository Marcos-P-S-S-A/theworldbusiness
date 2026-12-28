// Package empresa cuida dos dados do negócio do usuário (passo 1 do wizard).
package empresa

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// ErrNaoEncontrada indica que o usuário ainda não cadastrou a empresa.
var ErrNaoEncontrada = errors.New("empresa: nao encontrada")

// Empresa é o negócio atendido pelos agentes de um usuário.
type Empresa struct {
	ID           string    `json:"id"`
	UsuarioID    string    `json:"usuario_id"`
	Nome         string    `json:"nome"`
	SegmentoCNAE string    `json:"segmento_cnae"`
	Estado       string    `json:"estado"`
	Municipios   []string  `json:"municipios"`
	CriadoEm     time.Time `json:"criado_em"`
	AtualizadoEm time.Time `json:"atualizado_em"`
}

// Entrada são os dados aceitos na atualização da empresa.
type Entrada struct {
	Nome         string   `json:"nome"`
	SegmentoCNAE string   `json:"segmento_cnae"`
	Estado       string   `json:"estado"`
	Municipios   []string `json:"municipios"`
}

// Repository persiste empresas (uma por usuário).
type Repository interface {
	BuscarPorUsuario(ctx context.Context, usuarioID string) (*Empresa, error)
	// Salvar insere ou atualiza pelo usuario_id e preenche ID/timestamps.
	Salvar(ctx context.Context, e *Empresa) error
}

// Service implementa as regras da empresa.
type Service struct {
	repo Repository
}

// Novo cria o serviço de empresa.
func Novo(repo Repository) *Service {
	return &Service{repo: repo}
}

// Obter devolve a empresa do usuário.
func (s *Service) Obter(ctx context.Context, usuarioID string) (*Empresa, error) {
	empresa, err := s.repo.BuscarPorUsuario(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return nil, apperr.NaoEncontrado("empresa_nao_encontrada", "Empresa ainda não cadastrada.")
		}
		return nil, err
	}
	return empresa, nil
}

// IDDoUsuario devolve o ID da empresa do usuário ou erro de conflito se ainda não existir.
func (s *Service) IDDoUsuario(ctx context.Context, usuarioID string) (string, error) {
	empresa, err := s.repo.BuscarPorUsuario(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return "", apperr.Conflito("empresa_nao_cadastrada", "Cadastre a empresa antes de continuar.")
		}
		return "", err
	}
	return empresa.ID, nil
}

// NomeDoUsuario devolve o nome da empresa do usuário (vazio se ainda não existir).
func (s *Service) NomeDoUsuario(ctx context.Context, usuarioID string) (string, error) {
	empresa, err := s.repo.BuscarPorUsuario(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return "", nil
		}
		return "", err
	}
	return empresa.Nome, nil
}

// NomePorID devolve o nome da empresa pelo id (vazio se ainda não existir).
func (s *Service) NomePorID(ctx context.Context, empresaID string) (string, error) {
	repo, ok := s.repo.(interface {
		NomePorID(ctx context.Context, empresaID string) (string, error)
	})
	if !ok {
		return "", nil
	}
	return repo.NomePorID(ctx, empresaID)
}

var ufsValidas = map[string]bool{
	"AC": true, "AL": true, "AP": true, "AM": true, "BA": true, "CE": true, "DF": true,
	"ES": true, "GO": true, "MA": true, "MT": true, "MS": true, "MG": true, "PA": true,
	"PB": true, "PR": true, "PE": true, "PI": true, "RJ": true, "RN": true, "RS": true,
	"RO": true, "RR": true, "SC": true, "SP": true, "SE": true, "TO": true,
}

func validarCNAE(valor string) bool {
	if valor == "" || len(valor) > 16 {
		return false
	}
	// Aceita 7 dígitos (ex.: 6201501) ou o formato IBGE (ex.: 6201-5/01).
	if len(valor) == 7 {
		for _, r := range valor {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	if len(valor) == 9 && valor[4] == '-' && valor[6] == '/' {
		for i, r := range valor {
			if i == 4 || i == 6 {
				continue
			}
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	return false
}

// Atualizar valida e grava os dados da empresa (cria se for o primeiro cadastro).
func (s *Service) Atualizar(ctx context.Context, usuarioID string, entrada Entrada) (*Empresa, error) {
	campos := map[string]string{}

	nome := strings.TrimSpace(entrada.Nome)
	if nome == "" {
		campos["nome"] = "Informe o nome do negócio."
	} else if utf8.RuneCountInString(nome) > 120 {
		campos["nome"] = "Use no máximo 120 caracteres."
	}

	segmento := strings.TrimSpace(entrada.SegmentoCNAE)
	if segmento != "" && !validarCNAE(segmento) {
		campos["segmento_cnae"] = "Informe um código CNAE válido (ex.: 6201-5/01)."
	}

	estado := strings.ToUpper(strings.TrimSpace(entrada.Estado))
	if estado != "" && !ufsValidas[estado] {
		campos["estado"] = "Informe uma UF válida (ex.: SP)."
	}

	municipios := make([]string, 0, len(entrada.Municipios))
	vistos := map[string]bool{}
	for _, bruto := range entrada.Municipios {
		m := strings.TrimSpace(bruto)
		if m == "" || vistos[m] {
			continue
		}
		vistos[m] = true
		if utf8.RuneCountInString(m) > 120 {
			campos["municipios"] = "Nome de município muito longo."
			break
		}
		municipios = append(municipios, m)
	}
	if len(municipios) > 0 && estado == "" {
		campos["municipios"] = "Informe o estado antes de selecionar municípios."
	}
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}

	empresa, err := s.repo.BuscarPorUsuario(ctx, usuarioID)
	if err != nil {
		if !errors.Is(err, ErrNaoEncontrada) {
			return nil, err
		}
		empresa = &Empresa{ID: uid.Novo(), UsuarioID: usuarioID}
	}

	empresa.Nome = nome
	empresa.SegmentoCNAE = segmento
	empresa.Estado = estado
	if estado == "" {
		empresa.Municipios = []string{}
	} else {
		empresa.Municipios = municipios
	}

	if err := s.repo.Salvar(ctx, empresa); err != nil {
		return nil, err
	}
	return empresa, nil
}

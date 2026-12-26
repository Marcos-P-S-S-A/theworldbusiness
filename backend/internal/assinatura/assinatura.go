// Package assinatura modela os planos e a assinatura de cada agente.
// A cobrança recorrente (Efí Pay) e o gating ficam na demanda 4.1.1-6.
package assinatura

import (
	"context"
	"errors"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

// Status possíveis de uma assinatura.
const (
	StatusPendente  = "pendente"
	StatusAtiva     = "ativa"
	StatusExpirada  = "expirada"
	StatusCancelada = "cancelada"
)

// Erros de repositório do pacote assinatura.
var (
	ErrPlanoNaoEncontrado = errors.New("assinatura: plano nao encontrado")
	ErrNaoEncontrada      = errors.New("assinatura: nao encontrada")
)

// Plano é um dos planos comerciais do TheWorldBusiness.
type Plano struct {
	Codigo             string `json:"codigo"`
	PrecoCentavos      int64  `json:"preco_centavos"`
	PeriodicidadeMeses int    `json:"periodicidade_meses"`
}

// Assinatura vincula um agente a um plano e a um ciclo de cobrança.
type Assinatura struct {
	ID           string     `json:"id"`
	AgenteID     string     `json:"agente_id"`
	Plano        string     `json:"plano"`
	Status       string     `json:"status"`
	InicioEm     *time.Time `json:"inicio_em,omitempty"`
	FimEm        *time.Time `json:"fim_em,omitempty"`
	GatewayID    string     `json:"gateway_id,omitempty"`
	CriadoEm     time.Time  `json:"criado_em"`
	AtualizadoEm time.Time  `json:"atualizado_em"`
}

// Repository persiste planos e assinaturas.
type Repository interface {
	ListarPlanos(ctx context.Context) ([]Plano, error)
	BuscarPlano(ctx context.Context, codigo string) (*Plano, error)
	BuscarRecentePorAgente(ctx context.Context, agenteID string) (*Assinatura, error)
	BuscarAtivaPorAgente(ctx context.Context, agenteID string, agora time.Time) (*Assinatura, error)
	BuscarPorID(ctx context.Context, id string) (*Assinatura, error)
	Criar(ctx context.Context, a *Assinatura) error
	Atualizar(ctx context.Context, a *Assinatura) error
}

// Service expõe a consulta de planos e assinaturas e a verificação de gating.
type Service struct {
	repo  Repository
	agora func() time.Time
}

// Novo cria o serviço de assinaturas.
func Novo(repo Repository) *Service {
	return &Service{repo: repo, agora: time.Now}
}

// ListarPlanos devolve os planos cadastrados.
func (s *Service) ListarPlanos(ctx context.Context) ([]Plano, error) {
	planos, err := s.repo.ListarPlanos(ctx)
	if err != nil {
		return nil, err
	}
	if planos == nil {
		planos = []Plano{}
	}
	return planos, nil
}

// ConsultarDoAgente devolve a assinatura mais recente do agente.
func (s *Service) ConsultarDoAgente(ctx context.Context, agenteID string) (*Assinatura, error) {
	assinatura, err := s.repo.BuscarRecentePorAgente(ctx, agenteID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return nil, apperr.NaoEncontrado("assinatura_nao_encontrada", "Este agente ainda não possui assinatura.")
		}
		return nil, err
	}
	return assinatura, nil
}

// TemAtiva informa se o agente tem assinatura ativa e dentro do prazo.
func (s *Service) TemAtiva(ctx context.Context, agenteID string) (bool, error) {
	_, err := s.repo.BuscarAtivaPorAgente(ctx, agenteID, s.agora())
	if err != nil {
		if errors.Is(err, ErrNaoEncontrada) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

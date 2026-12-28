// Package conversa guarda conversas e mensagens trocadas com cada contato.
package conversa

import (
	"context"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// JanelaTurnos é o número de mensagens recentes usado como histórico pelo motor.
const JanelaTurnos = 40

// Direções de uma mensagem.
const (
	DirecaoEntrada = "entrada"
	DirecaoSaida   = "saida"
)

// Status de envio de uma mensagem (mensagens.status_envio).
const (
	StatusRecebida = "recebida"
	StatusPendente = "pendente"
	StatusEnviada  = "enviada"
	StatusEntregue = "entregue"
	StatusErro     = "erro"
)

// Conversa é o fio de mensagens entre um contato externo e um agente em um canal.
type Conversa struct {
	ID             string    `json:"id"`
	AgenteID       string    `json:"agente_id"`
	CanalID        string    `json:"canal_id"`
	ContatoExterno string    `json:"contato_externo"`
	CriadoEm       time.Time `json:"criado_em"`
	AtualizadoEm   time.Time `json:"atualizado_em"`
}

// Mensagem é uma mensagem trocada na conversa.
type Mensagem struct {
	ID          string    `json:"id"`
	ConversaID  string    `json:"conversa_id"`
	Direcao     string    `json:"direcao"`
	Conteudo    string    `json:"conteudo"`
	StatusEnvio string    `json:"status_envio"`
	CriadoEm    time.Time `json:"criado_em"`
}

// Repository persiste conversas e mensagens.
type Repository interface {
	BuscarOuCriarConversa(ctx context.Context, agenteID, canalID, contatoExterno string) (*Conversa, error)
	RegistrarMensagem(ctx context.Context, m *Mensagem) error
	// AtualizarStatusMensagem altera o status_envio de uma mensagem já gravada.
	AtualizarStatusMensagem(ctx context.Context, id, status string) error
	// ListarUltimasMensagens devolve até limite mensagens em ordem cronológica.
	ListarUltimasMensagens(ctx context.Context, conversaID string, limite int) ([]Mensagem, error)
}

// Service orquestra conversas e o histórico recente.
type Service struct {
	repo Repository
}

// Novo cria o serviço de conversas.
func Novo(repo Repository) *Service {
	return &Service{repo: repo}
}

// ObterOuCriar devolve a conversa do contato naquele agente e canal.
func (s *Service) ObterOuCriar(ctx context.Context, agenteID, canalID, contatoExterno string) (*Conversa, error) {
	return s.repo.BuscarOuCriarConversa(ctx, agenteID, canalID, contatoExterno)
}

// Registrar adiciona uma mensagem à conversa.
func (s *Service) Registrar(ctx context.Context, conversaID, direcao, conteudo, statusEnvio string) (*Mensagem, error) {
	mensagem := &Mensagem{
		ID:          uid.Novo(),
		ConversaID:  conversaID,
		Direcao:     direcao,
		Conteudo:    conteudo,
		StatusEnvio: statusEnvio,
	}
	if err := s.repo.RegistrarMensagem(ctx, mensagem); err != nil {
		return nil, err
	}
	return mensagem, nil
}

// AtualizarStatusMensagem altera o status_envio de uma mensagem já registrada.
func (s *Service) AtualizarStatusMensagem(ctx context.Context, id, status string) error {
	return s.repo.AtualizarStatusMensagem(ctx, id, status)
}

// Historico devolve as últimas JanelaTurnos mensagens, da mais antiga à mais recente.
func (s *Service) Historico(ctx context.Context, conversaID string) ([]Mensagem, error) {
	mensagens, err := s.repo.ListarUltimasMensagens(ctx, conversaID, JanelaTurnos)
	if err != nil {
		return nil, err
	}
	if mensagens == nil {
		mensagens = []Mensagem{}
	}
	return mensagens, nil
}

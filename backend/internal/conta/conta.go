// Package conta cuida do ciclo de vida da conta do usuário, incluindo a exclusão
// definitiva dos dados pessoais (LGPD e exigência de exclusão de conta das lojas).
package conta

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
)

// Repositorio persiste a conta e consulta as assinaturas que precisam ser encerradas no gateway.
type Repositorio interface {
	BuscarUsuarioPorID(ctx context.Context, id string) (*auth.Usuario, error)
	// ListarAssinaturasComGatewayDoUsuario devolve as assinaturas ativas ou pendentes
	// dos agentes do usuário que têm assinatura recorrente no gateway (cartão).
	ListarAssinaturasComGatewayDoUsuario(ctx context.Context, usuarioID string) ([]assinatura.Assinatura, error)
	// ExcluirUsuario remove o usuário; empresa, agentes, catálogo, canais, conversas,
	// assinaturas, pagamentos, agendamentos, dispositivos e refresh tokens são apagados em cascata.
	ExcluirUsuario(ctx context.Context, id string) error
}

// CanceladorGateway encerra a recorrência no gateway (satisfeito por pagamento.Gateway).
type CanceladorGateway interface {
	Configurado() bool
	CancelarAssinaturaCartao(ctx context.Context, assinaturaGatewayID string) error
}

// Dependencias reúne as colaborações do serviço de conta.
type Dependencias struct {
	Repo    Repositorio
	Gateway CanceladorGateway
	Logger  *slog.Logger
}

// Service implementa a exclusão da conta.
type Service struct {
	repo    Repositorio
	gateway CanceladorGateway
	logger  *slog.Logger
}

// Novo cria o serviço de conta.
func Novo(d Dependencias) *Service {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repo: d.Repo, gateway: d.Gateway, logger: logger}
}

var (
	erroServicoIndisponivel = apperr.Novo(http.StatusServiceUnavailable, "servico_indisponivel", "Serviço de conta indisponível.")
	erroSenhaObrigatoria    = apperr.ValidacaoCampo("senha", "Informe sua senha para confirmar a exclusão.")
	erroSenhaInvalida       = apperr.Novo(http.StatusForbidden, "senha_invalida", "Senha incorreta.")
	erroContaNaoEncontrada  = apperr.NaoEncontrado("usuario_nao_encontrado", "Conta não encontrada.")
)

// ExcluirConta confirma a senha, encerra as assinaturas recorrentes no gateway (best-effort,
// apenas registrando falha no log) e apaga o usuário e todos os dados vinculados.
// A operação é irreversível.
func (s *Service) ExcluirConta(ctx context.Context, usuarioID, senha string) error {
	if s == nil || s.repo == nil {
		return erroServicoIndisponivel
	}
	if strings.TrimSpace(senha) == "" {
		return erroSenhaObrigatoria
	}
	usuario, err := s.repo.BuscarUsuarioPorID(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, auth.ErrUsuarioNaoEncontrado) {
			return erroContaNaoEncontrada
		}
		return err
	}
	if !auth.VerificarSenha(usuario.SenhaHash, senha) {
		return erroSenhaInvalida
	}
	assinaturas, err := s.repo.ListarAssinaturasComGatewayDoUsuario(ctx, usuarioID)
	if err != nil {
		return err
	}
	for _, a := range assinaturas {
		if a.GatewayID == "" || s.gateway == nil || !s.gateway.Configurado() {
			continue
		}
		if err := s.gateway.CancelarAssinaturaCartao(ctx, a.GatewayID); err != nil {
			// A conta é apagada de qualquer forma: sem registro local o worker não renova mais
			// nada. A falha fica no log para conferência manual no gateway.
			s.logger.Warn("conta: cancelar assinatura recorrente no gateway falhou",
				"assinatura_id", a.ID, "gateway_id", a.GatewayID, "err", err)
		}
	}
	if err := s.repo.ExcluirUsuario(ctx, usuarioID); err != nil {
		if errors.Is(err, auth.ErrUsuarioNaoEncontrado) {
			return erroContaNaoEncontrada
		}
		return err
	}
	return nil
}

// Package push registra dispositivos (tokens FCM/APNs/Web Push) e envia
// notificações push pelo Firebase Cloud Messaging (HTTP v1). Sem credenciais do
// Firebase o registro de dispositivos continua funcionando e os envios são
// apenas ignorados (com log em nível debug).
package push

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Plataformas aceitas em dispositivos_push.plataforma.
const (
	PlataformaAndroid = "android"
	PlataformaIOS     = "ios"
	PlataformaWeb     = "web"
)

// Limites do token do dispositivo e do conteúdo da notificação.
const (
	LimiteToken    = 4096
	MinimoToken    = 10
	LimiteTitulo   = 120
	LimiteCorpo    = 500
	LimiteDadoPush = 200
)

// ErrTokenInvalido indica que o FCM recusou o token (aparelho desinstalou, token expirou...).
var ErrTokenInvalido = errors.New("push: token de dispositivo invalido")

// Dispositivo é um aparelho/navegador registrado para receber push de um usuário.
type Dispositivo struct {
	ID           string    `json:"id"`
	UsuarioID    string    `json:"-"`
	Token        string    `json:"-"`
	Plataforma   string    `json:"plataforma"`
	CriadoEm     time.Time `json:"criado_em"`
	AtualizadoEm time.Time `json:"atualizado_em"`
}

// Repository persiste os dispositivos de push.
type Repository interface {
	// Registrar insere o token ou transfere/atualiza o registro existente (upsert por token).
	Registrar(ctx context.Context, d *Dispositivo) error
	Remover(ctx context.Context, usuarioID, token string) error
	ListarPorUsuario(ctx context.Context, usuarioID string) ([]Dispositivo, error)
	RemoverPorToken(ctx context.Context, token string) error
}

// Enviador entrega uma notificação a um token (implementado por ClienteFCM; fakes nos testes).
type Enviador interface {
	Configurado() bool
	Enviar(ctx context.Context, token, titulo, corpo string, dados map[string]string) error
}

// Dependencias reúne o que o serviço de push usa.
type Dependencias struct {
	Dispositivos Repository
	Enviador     Enviador
	Logger       *slog.Logger
}

// Service registra dispositivos e envia notificações aos usuários.
type Service struct {
	dispositivos Repository
	enviador     Enviador
	logger       *slog.Logger
}

// Novo cria o serviço de push.
func Novo(d Dependencias) *Service {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{dispositivos: d.Dispositivos, enviador: d.Enviador, logger: logger}
}

// Configurado informa se o envio pelo FCM está ativo (credenciais válidas).
func (s *Service) Configurado() bool {
	return s != nil && s.dispositivos != nil && s.enviador != nil && s.enviador.Configurado()
}

// Registrar valida e grava (ou atualiza) o token do dispositivo para o usuário.
func (s *Service) Registrar(ctx context.Context, usuarioID, token, plataforma string) error {
	if s == nil || s.dispositivos == nil {
		return apperr.Novo(http.StatusServiceUnavailable, "servico_indisponivel", "Serviço de notificações indisponível.")
	}
	token = strings.TrimSpace(token)
	plataforma = strings.ToLower(strings.TrimSpace(plataforma))
	campos := map[string]string{}
	switch {
	case token == "":
		campos["token"] = "Informe o token do dispositivo."
	case utf8.RuneCountInString(token) < MinimoToken || utf8.RuneCountInString(token) > LimiteToken:
		campos["token"] = "Token do dispositivo inválido."
	}
	if plataforma != PlataformaAndroid && plataforma != PlataformaIOS && plataforma != PlataformaWeb {
		campos["plataforma"] = "Plataforma inválida (use android, ios ou web)."
	}
	if len(campos) > 0 {
		return apperr.Validacao(campos)
	}
	dispositivo := &Dispositivo{ID: uid.Novo(), UsuarioID: usuarioID, Token: token, Plataforma: plataforma}
	return s.dispositivos.Registrar(ctx, dispositivo)
}

// Remover desregistra o token do usuário (ex.: logout). Token inexistente não é erro.
func (s *Service) Remover(ctx context.Context, usuarioID, token string) error {
	if s == nil || s.dispositivos == nil {
		return apperr.Novo(http.StatusServiceUnavailable, "servico_indisponivel", "Serviço de notificações indisponível.")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return apperr.ValidacaoCampo("token", "Informe o token do dispositivo.")
	}
	return s.dispositivos.Remover(ctx, usuarioID, token)
}

// NotificarUsuario envia a notificação a todos os dispositivos do usuário
// (best-effort: falhas de envio são registradas em log; tokens inválidos são removidos).
func (s *Service) NotificarUsuario(ctx context.Context, usuarioID, titulo, corpo string, dados map[string]string) error {
	if s == nil || s.dispositivos == nil {
		return nil
	}
	if !s.Configurado() {
		s.logger.Debug("push desligado no servidor; notificacao nao enviada", "usuario_id", usuarioID, "titulo", titulo)
		return nil
	}
	dispositivos, err := s.dispositivos.ListarPorUsuario(ctx, usuarioID)
	if err != nil {
		return err
	}
	if len(dispositivos) == 0 {
		return nil
	}
	titulo = limitar(strings.TrimSpace(titulo), LimiteTitulo)
	corpo = limitar(strings.TrimSpace(corpo), LimiteCorpo)
	limpos := make(map[string]string, len(dados))
	for chave, valor := range dados {
		if chave == "" || valor == "" {
			continue
		}
		limpos[limitar(chave, 40)] = limitar(valor, LimiteDadoPush)
	}
	for _, dispositivo := range dispositivos {
		if err := s.enviador.Enviar(ctx, dispositivo.Token, titulo, corpo, limpos); err != nil {
			if errors.Is(err, ErrTokenInvalido) {
				if errRemover := s.dispositivos.RemoverPorToken(ctx, dispositivo.Token); errRemover != nil {
					s.logger.Warn("push: falha ao remover token invalido", "err", errRemover)
				}
				continue
			}
			s.logger.Warn("push: falha ao enviar notificacao", "usuario_id", usuarioID, "plataforma", dispositivo.Plataforma, "err", err)
		}
	}
	return nil
}

// ContarDispositivos devolve quantos dispositivos o usuário tem registrados (diagnóstico/testes).
func (s *Service) ContarDispositivos(ctx context.Context, usuarioID string) (int, error) {
	if s == nil || s.dispositivos == nil {
		return 0, nil
	}
	dispositivos, err := s.dispositivos.ListarPorUsuario(ctx, usuarioID)
	if err != nil {
		return 0, err
	}
	return len(dispositivos), nil
}

func limitar(texto string, limite int) string {
	runas := []rune(texto)
	if len(runas) <= limite {
		return texto
	}
	return string(runas[:limite])
}

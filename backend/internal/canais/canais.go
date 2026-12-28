// Package canais gerencia os canais de atendimento do agente: OAuth e webhook
// da Meta (WhatsApp, Messenger e Instagram) e o widget do site. Credenciais
// ficam cifradas em repouso (AES-256-GCM) e o state do OAuth é assinado.
package canais

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/meta"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/motor"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Tipos de canal (canais.tipo).
const (
	TipoWhatsApp  = "whatsapp"
	TipoMessenger = "messenger"
	TipoInstagram = "instagram"
	TipoWidget    = "widget"
)

// Status de canal (canais.status).
const (
	StatusDesconectado = "desconectado"
	StatusConectado    = "conectado"
	StatusErro         = "erro"
)

// Origem dos eventos de webhook gravados em webhook_eventos.origem.
const OrigemWebhookMeta = "meta"

// Erros de repositório do pacote canais.
var (
	ErrNaoEncontrado = errors.New("canais: nao encontrado")
	ErrCanalEmUso    = errors.New("canais: canal externo ja conectado a outro agente")
)

// Canal é um canal de atendimento ligado a um agente.
type Canal struct {
	ID                   string `json:"id"`
	AgenteID             string `json:"agente_id"`
	Tipo                 string `json:"tipo"`
	Status               string `json:"status"`
	IdentificadorExterno string `json:"identificador_externo"`
	// CredenciaisCifradas guarda o JSON {token, nome} cifrado; nunca é serializada.
	CredenciaisCifradas []byte    `json:"-"`
	CriadoEm            time.Time `json:"criado_em"`
	AtualizadoEm        time.Time `json:"atualizado_em"`
}

// Credenciais é o conteúdo cifrado em canais.credenciais_cifradas.
type Credenciais struct {
	Token string `json:"token"`
	Nome  string `json:"nome,omitempty"`
}

// Repository persiste canais.
type Repository interface {
	ListarPorAgente(ctx context.Context, agenteID string) ([]Canal, error)
	BuscarPorID(ctx context.Context, id string) (*Canal, error)
	// BuscarPorExterno busca pelo par (tipo, identificador_externo).
	BuscarPorExterno(ctx context.Context, tipo, identificadorExterno string) (*Canal, error)
	// Conectar grava os canais descobertos no OAuth numa transação (upsert pelo
	// par tipo/identificador). Se algum identificador pertencer a outro agente,
	// nada é gravado e devolve ErrCanalEmUso.
	Conectar(ctx context.Context, agenteID string, lista []Canal) error
	Excluir(ctx context.Context, id string) error
}

// EventoRepository persiste os eventos de webhook para idempotência.
type EventoRepository interface {
	// RegistrarEvento insere o evento; devolve id e novo=false se a chave já existia.
	RegistrarEvento(ctx context.Context, origem, chave string, payload []byte) (id string, novo bool, err error)
	MarcarProcessado(ctx context.Context, id string) error
	RemoverEvento(ctx context.Context, id string) error
}

// AgenteResolver busca agentes (com posse do usuário ou por id, uso interno).
type AgenteResolver interface {
	Obter(ctx context.Context, usuarioID, agenteID string) (*agente.Agente, error)
	ObterPorID(ctx context.Context, agenteID string) (*agente.Agente, error)
}

// AssinaturaChecker verifica se o agente tem assinatura ativa (gating).
type AssinaturaChecker interface {
	TemAtiva(ctx context.Context, agenteID string) (bool, error)
}

// Dependencias reúne o que o serviço de canais usa.
type Dependencias struct {
	Repo               Repository
	Eventos            EventoRepository
	Agentes            AgenteResolver
	Assinaturas        AssinaturaChecker
	Conversas          *conversa.Service
	Motor              *motor.Service
	Meta               *meta.Client
	ChaveCifra         string
	RedirectURI        string
	WebhookVerifyToken string
	Logger             *slog.Logger
	Agora              func() time.Time
}

// Service implementa as regras de canais, OAuth Meta, webhook e widget.
type Service struct {
	repo        Repository
	eventos     EventoRepository
	agentes     AgenteResolver
	assinaturas AssinaturaChecker
	conversas   *conversa.Service
	motor       *motor.Service
	cliente     *meta.Client
	cifra       *Cifra
	estado      *Estado
	redirectURI string
	verifyToken string
	logger      *slog.Logger
	agora       func() time.Time
}

// Novo monta o serviço de canais com a chave de cifra informada (TOKEN_ENCRYPTION_KEY).
func Novo(d Dependencias) (*Service, error) {
	if d.Repo == nil {
		return nil, errors.New("canais: repositorio obrigatorio")
	}
	if d.Agentes == nil {
		return nil, errors.New("canais: resolvedor de agentes obrigatorio")
	}
	material, err := interpretarChave(d.ChaveCifra)
	if err != nil {
		return nil, err
	}
	cifra, err := NovaCifra(d.ChaveCifra)
	if err != nil {
		return nil, err
	}
	cliente := d.Meta
	if cliente == nil {
		cliente = meta.Novo(meta.Opcoes{})
	}
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	agora := d.Agora
	if agora == nil {
		agora = time.Now
	}
	return &Service{
		repo:        d.Repo,
		eventos:     d.Eventos,
		agentes:     d.Agentes,
		assinaturas: d.Assinaturas,
		conversas:   d.Conversas,
		motor:       d.Motor,
		cliente:     cliente,
		cifra:       cifra,
		estado:      NovoEstado(material),
		redirectURI: strings.TrimSpace(d.RedirectURI),
		verifyToken: strings.TrimSpace(d.WebhookVerifyToken),
		logger:      logger,
		agora:       agora,
	}, nil
}

// Listar devolve os canais do agente do usuário (sem credenciais).
func (s *Service) Listar(ctx context.Context, usuarioID, agenteID string) ([]Canal, error) {
	if _, err := s.agentes.Obter(ctx, usuarioID, agenteID); err != nil {
		return nil, err
	}
	lista, err := s.repo.ListarPorAgente(ctx, agenteID)
	if err != nil {
		return nil, err
	}
	if lista == nil {
		lista = []Canal{}
	}
	return lista, nil
}

// IniciarMeta devolve a URL de autorização da Meta para conectar canais ao agente.
// Exige assinatura ativa e integração Meta configurada.
func (s *Service) IniciarMeta(ctx context.Context, usuarioID, agenteID string) (string, error) {
	if _, err := s.agentes.Obter(ctx, usuarioID, agenteID); err != nil {
		return "", err
	}
	if err := s.exigirAssinatura(ctx, agenteID); err != nil {
		return "", err
	}
	if !s.cliente.Configurado() {
		return "", apperr.Novo(http.StatusServiceUnavailable, "meta_nao_configurada", "Integração Meta não configurada (META_APP_ID/META_APP_SECRET).")
	}
	state, err := s.estado.Gerar(usuarioID, agenteID, s.agora())
	if err != nil {
		return "", err
	}
	return s.cliente.URLAutorizacao(state, s.redirectURI), nil
}

// ResultadoMeta é a resposta do callback do OAuth com os canais do agente.
type ResultadoMeta struct {
	AgenteID string  `json:"agente_id"`
	Canais   []Canal `json:"canais"`
}

// ConcluirMeta finaliza o OAuth: valida o state, troca o code por token de longa
// duração, descobre páginas/Instagram/WhatsApp, inscreve o webhook e grava os
// canais com as credenciais cifradas.
func (s *Service) ConcluirMeta(ctx context.Context, codigo, estado string) (*ResultadoMeta, error) {
	if !s.cliente.Configurado() {
		return nil, apperr.Novo(http.StatusServiceUnavailable, "meta_nao_configurada", "Integração Meta não configurada (META_APP_ID/META_APP_SECRET).")
	}
	usuarioID, agenteID, err := s.estado.Validar(estado, s.agora())
	if err != nil {
		return nil, apperr.BadRequest("state_invalido", "Estado do OAuth inválido ou expirado. Inicie a conexão novamente.")
	}
	if _, err := s.agentes.Obter(ctx, usuarioID, agenteID); err != nil {
		return nil, err
	}
	if err := s.exigirAssinatura(ctx, agenteID); err != nil {
		return nil, err
	}
	codigo = strings.TrimSpace(codigo)
	if codigo == "" {
		return nil, apperr.BadRequest("codigo_ausente", "Código de autorização ausente.")
	}

	curto, err := s.cliente.TrocarCodigo(ctx, codigo, s.redirectURI)
	if err != nil {
		s.logger.Warn("oauth meta: troca de codigo falhou", "agente_id", agenteID, "err", err)
		return nil, apperr.Novo(http.StatusBadGateway, "meta_oauth_falhou", "Não foi possível concluir a autorização com a Meta. Tente novamente.")
	}
	longo, err := s.cliente.TokenLongaDuracao(ctx, curto)
	if err != nil {
		s.logger.Warn("oauth meta: token de longa duracao falhou", "agente_id", agenteID, "err", err)
		return nil, apperr.Novo(http.StatusBadGateway, "meta_oauth_falhou", "Não foi possível obter o token de longa duração da Meta. Tente novamente.")
	}
	contas, err := s.cliente.DescobrirContas(ctx, longo)
	if err != nil {
		if errors.Is(err, meta.ErrSemContas) {
			return nil, apperr.Novo(http.StatusUnprocessableEntity, "nenhuma_conta_meta", "Nenhuma página, conta do Instagram ou WhatsApp foi encontrada para este login.")
		}
		s.logger.Warn("oauth meta: descoberta de contas falhou", "agente_id", agenteID, "err", err)
		return nil, apperr.Novo(http.StatusBadGateway, "meta_oauth_falhou", "Não foi possível listar as contas da Meta. Tente novamente.")
	}

	conectados := make([]Canal, 0, len(contas))
	for _, conta := range contas {
		credenciais, err := json.Marshal(Credenciais{Token: conta.Token, Nome: conta.Nome})
		if err != nil {
			return nil, fmt.Errorf("canais: serializar credenciais: %w", err)
		}
		cifradas, err := s.cifra.Cifrar(credenciais)
		if err != nil {
			return nil, err
		}
		status := StatusConectado
		if !conta.InscricaoOK {
			status = StatusErro
		}
		conectados = append(conectados, Canal{
			ID:                   uid.Novo(),
			AgenteID:             agenteID,
			Tipo:                 conta.Tipo,
			Status:               status,
			IdentificadorExterno: conta.Identificador,
			CredenciaisCifradas:  cifradas,
		})
	}
	if err := s.repo.Conectar(ctx, agenteID, conectados); err != nil {
		if errors.Is(err, ErrCanalEmUso) {
			return nil, apperr.Conflito("canal_em_uso", "Um dos canais encontrados já está conectado a outro agente.")
		}
		return nil, err
	}
	lista, err := s.repo.ListarPorAgente(ctx, agenteID)
	if err != nil {
		return nil, err
	}
	if lista == nil {
		lista = []Canal{}
	}
	return &ResultadoMeta{AgenteID: agenteID, Canais: lista}, nil
}

// Excluir desconecta um canal do agente do usuário (o canal do widget é protegido).
func (s *Service) Excluir(ctx context.Context, usuarioID, canalID string) error {
	canal, err := s.repo.BuscarPorID(ctx, canalID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return apperr.NaoEncontrado("canal_nao_encontrado", "Canal não encontrado.")
		}
		return err
	}
	if _, err := s.agentes.Obter(ctx, usuarioID, canal.AgenteID); err != nil {
		var erroApp *apperr.Error
		if errors.As(err, &erroApp) && erroApp.Status == http.StatusNotFound {
			return apperr.NaoEncontrado("canal_nao_encontrado", "Canal não encontrado.")
		}
		return err
	}
	if canal.Tipo == TipoWidget {
		return apperr.Conflito("canal_widget_protegido", "O canal do widget do site não pode ser desconectado.")
	}
	if err := s.repo.Excluir(ctx, canal.ID); err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return apperr.NaoEncontrado("canal_nao_encontrado", "Canal não encontrado.")
		}
		return err
	}
	return nil
}

// VerificarWebhook confere hub.mode/hub.verify_token da verificação da Meta e
// devolve o hub.challenge para ecoar.
func (s *Service) VerificarWebhook(modo, token, desafio string) (string, error) {
	if strings.TrimSpace(modo) != "subscribe" {
		return "", apperr.BadRequest("modo_invalido", "Modo de verificação inválido.")
	}
	esperado := s.verifyToken
	informado := strings.TrimSpace(token)
	if esperado == "" || subtle.ConstantTimeCompare([]byte(informado), []byte(esperado)) != 1 {
		return "", apperr.Novo(http.StatusForbidden, "verificacao_invalida", "Token de verificação do webhook inválido.")
	}
	return desafio, nil
}

// exigirAssinatura aplica o gating: sem assinatura ativa, 402 assinatura_inativa.
func (s *Service) exigirAssinatura(ctx context.Context, agenteID string) error {
	ativa := false
	if s.assinaturas != nil {
		var err error
		ativa, err = s.assinaturas.TemAtiva(ctx, agenteID)
		if err != nil {
			return err
		}
	}
	if !ativa {
		return apperr.PagamentoNecessario("assinatura_inativa", "É necessário ter uma assinatura ativa para usar este recurso.")
	}
	return nil
}

// decifrarCredenciais abre o JSON cifrado do canal.
func (s *Service) decifrarCredenciais(canal *Canal) (Credenciais, error) {
	var credenciais Credenciais
	if len(canal.CredenciaisCifradas) == 0 {
		return credenciais, errors.New("canais: canal sem credenciais")
	}
	aberto, err := s.cifra.Decifrar(canal.CredenciaisCifradas)
	if err != nil {
		return credenciais, err
	}
	if err := json.Unmarshal(aberto, &credenciais); err != nil {
		return credenciais, fmt.Errorf("canais: credenciais invalidas: %w", err)
	}
	if strings.TrimSpace(credenciais.Token) == "" {
		return credenciais, errors.New("canais: credenciais sem token")
	}
	return credenciais, nil
}

// Package auth cuida de cadastro, login, tokens e sessão dos usuários.
package auth

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

const (
	// PapelEmpresario é o usuário que contrata e treina seus agentes.
	PapelEmpresario = "empresario"
	// PapelAdmin é o papel interno de administração.
	PapelAdmin = "admin"
)

// Erros de repositório do pacote auth.
var (
	ErrEmailEmUso           = errors.New("auth: email em uso")
	ErrUsuarioNaoEncontrado = errors.New("auth: usuario nao encontrado")
	ErrRefreshNaoEncontrado = errors.New("auth: refresh token nao encontrado")
)

// Usuario é a conta de acesso ao sistema.
type Usuario struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	SenhaHash    string    `json:"-"`
	Nome         string    `json:"nome"`
	Papel        string    `json:"papel"`
	CriadoEm     time.Time `json:"criado_em"`
	AtualizadoEm time.Time `json:"atualizado_em"`
}

// RefreshToken é um token opaco de renovação armazenado apenas como hash.
type RefreshToken struct {
	ID         string
	UsuarioID  string
	TokenHash  string
	ExpiraEm   time.Time
	RevogadoEm *time.Time
	CriadoEm   time.Time
}

// Repository persiste usuários e refresh tokens.
type Repository interface {
	CriarUsuario(ctx context.Context, u *Usuario) error
	BuscarUsuarioPorEmail(ctx context.Context, email string) (*Usuario, error)
	BuscarUsuarioPorID(ctx context.Context, id string) (*Usuario, error)
	CriarRefreshToken(ctx context.Context, t *RefreshToken) error
	BuscarRefreshTokenPorHash(ctx context.Context, hash string) (*RefreshToken, error)
	// RevogarRefreshToken marca o token como revogado e devolve true se ele
	// ainda estava ativo (garantia de uso único em rotação concorrente).
	RevogarRefreshToken(ctx context.Context, id string, em time.Time) (bool, error)
}

// EntradaRegistro são os dados de cadastro.
type EntradaRegistro struct {
	Nome  string `json:"nome"`
	Email string `json:"email"`
	Senha string `json:"senha"`
}

// Sessao é a resposta de cadastro, login e renovação de sessão.
type Sessao struct {
	Usuario      Usuario   `json:"usuario"`
	AccessToken  string    `json:"access_token"`
	ExpiraEm     time.Time `json:"expira_em"`
	RefreshToken string    `json:"refresh_token"`
}

// Opcoes configura o serviço de autenticação.
type Opcoes struct {
	Secret     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	Agora      func() time.Time
}

// Service implementa as regras de autenticação.
type Service struct {
	repo       Repository
	secret     string
	accessTTL  time.Duration
	refreshTTL time.Duration
	agora      func() time.Time
	hashFalso  string
}

// Novo cria o serviço de autenticação com os padrões de validade das sessões.
func Novo(repo Repository, opts Opcoes) (*Service, error) {
	if repo == nil {
		return nil, errors.New("auth: repositorio obrigatorio")
	}
	if opts.Secret == "" {
		return nil, errors.New("auth: segredo JWT obrigatorio")
	}
	if opts.AccessTTL <= 0 {
		opts.AccessTTL = 15 * time.Minute
	}
	if opts.RefreshTTL <= 0 {
		opts.RefreshTTL = 30 * 24 * time.Hour
	}
	if opts.Agora == nil {
		opts.Agora = time.Now
	}
	hashFalso, err := HashSenha("theworldbusiness-dummy-password")
	if err != nil {
		return nil, err
	}
	return &Service{
		repo:       repo,
		secret:     opts.Secret,
		accessTTL:  opts.AccessTTL,
		refreshTTL: opts.RefreshTTL,
		agora:      opts.Agora,
		hashFalso:  hashFalso,
	}, nil
}

var errCredenciaisInvalidas = apperr.NaoAutorizado("credenciais_invalidas", "E-mail ou senha inválidos.")

// validarEmail devolve o e-mail normalizado e indica se é válido.
func validarEmail(email string) (string, bool) {
	limpo := strings.ToLower(strings.TrimSpace(email))
	if len(limpo) == 0 || len(limpo) > 254 || strings.ContainsAny(limpo, " \t\r\n") {
		return limpo, false
	}
	arroba := strings.LastIndex(limpo, "@")
	if arroba <= 0 || arroba == len(limpo)-1 {
		return limpo, false
	}
	dominio := limpo[arroba+1:]
	if !strings.Contains(dominio, ".") || strings.HasPrefix(dominio, ".") || strings.HasSuffix(dominio, ".") || strings.Contains(dominio, "..") {
		return limpo, false
	}
	return limpo, true
}

// Registrar cadastra um novo usuário (papel empresario) e já abre a sessão.
func (s *Service) Registrar(ctx context.Context, entrada EntradaRegistro) (*Sessao, error) {
	campos := map[string]string{}

	nome := strings.TrimSpace(entrada.Nome)
	if nome == "" {
		campos["nome"] = "Informe seu nome."
	} else if utf8.RuneCountInString(nome) > 120 {
		campos["nome"] = "Use no máximo 120 caracteres."
	}

	email, ok := validarEmail(entrada.Email)
	if !ok {
		campos["email"] = "Informe um e-mail válido."
	}

	if len(entrada.Senha) < 8 {
		campos["senha"] = "A senha deve ter pelo menos 8 caracteres."
	} else if len(entrada.Senha) > 200 {
		campos["senha"] = "A senha deve ter no máximo 200 caracteres."
	}

	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}

	hash, err := HashSenha(entrada.Senha)
	if err != nil {
		return nil, err
	}
	usuario := &Usuario{
		ID:        uid.Novo(),
		Email:     email,
		SenhaHash: hash,
		Nome:      nome,
		Papel:     PapelEmpresario,
	}
	if err := s.repo.CriarUsuario(ctx, usuario); err != nil {
		if errors.Is(err, ErrEmailEmUso) {
			return nil, apperr.Conflito("email_em_uso", "Este e-mail já está cadastrado.")
		}
		return nil, err
	}
	return s.novaSessao(ctx, usuario)
}

// Login valida e-mail e senha e abre uma nova sessão.
func (s *Service) Login(ctx context.Context, email, senha string) (*Sessao, error) {
	emailNormalizado, okEmail := validarEmail(email)
	if !okEmail || senha == "" {
		return nil, errCredenciaisInvalidas
	}

	usuario, err := s.repo.BuscarUsuarioPorEmail(ctx, emailNormalizado)
	if err != nil {
		if errors.Is(err, ErrUsuarioNaoEncontrado) {
			// Mantém o custo do argon2id para não revelar se o e-mail existe.
			VerificarSenha(s.hashFalso, senha)
			return nil, errCredenciaisInvalidas
		}
		return nil, err
	}
	if !VerificarSenha(usuario.SenhaHash, senha) {
		return nil, errCredenciaisInvalidas
	}
	return s.novaSessao(ctx, usuario)
}

var errSessaoInvalida = apperr.NaoAutorizado("refresh_invalido", "Sessão expirada. Entre novamente.")

// Refresh rotaciona o refresh token: o apresentado é revogado e um novo par é emitido.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (*Sessao, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil, errSessaoInvalida
	}

	token, err := s.repo.BuscarRefreshTokenPorHash(ctx, HashToken(refreshToken))
	if err != nil {
		if errors.Is(err, ErrRefreshNaoEncontrado) {
			return nil, errSessaoInvalida
		}
		return nil, err
	}

	agora := s.agora()
	if token.RevogadoEm != nil || !token.ExpiraEm.After(agora) {
		return nil, errSessaoInvalida
	}

	revogado, err := s.repo.RevogarRefreshToken(ctx, token.ID, agora)
	if err != nil {
		return nil, err
	}
	if !revogado {
		return nil, errSessaoInvalida
	}

	usuario, err := s.repo.BuscarUsuarioPorID(ctx, token.UsuarioID)
	if err != nil {
		if errors.Is(err, ErrUsuarioNaoEncontrado) {
			return nil, errSessaoInvalida
		}
		return nil, err
	}
	return s.novaSessao(ctx, usuario)
}

// Logout revoga o refresh token apresentado. É idempotente.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil
	}
	token, err := s.repo.BuscarRefreshTokenPorHash(ctx, HashToken(refreshToken))
	if err != nil {
		if errors.Is(err, ErrRefreshNaoEncontrado) {
			return nil
		}
		return err
	}
	if token.RevogadoEm != nil {
		return nil
	}
	_, err = s.repo.RevogarRefreshToken(ctx, token.ID, s.agora())
	return err
}

// Autenticar valida o access token e devolve o usuário das claims.
func (s *Service) Autenticar(ctx context.Context, accessToken string) (Usuario, error) {
	var usuario Usuario
	claims, err := VerificarAccessToken(s.secret, strings.TrimSpace(accessToken), s.agora())
	if err != nil {
		return usuario, apperr.NaoAutorizado("token_invalido", "Sessão inválida ou expirada.")
	}
	return Usuario{ID: claims.Sub, Email: claims.Email, Papel: claims.Papel}, nil
}

// Perfil carrega os dados atuais do usuário autenticado.
func (s *Service) Perfil(ctx context.Context, usuarioID string) (*Usuario, error) {
	usuario, err := s.repo.BuscarUsuarioPorID(ctx, usuarioID)
	if err != nil {
		if errors.Is(err, ErrUsuarioNaoEncontrado) {
			return nil, apperr.NaoAutorizado("token_invalido", "Sessão inválida ou expirada.")
		}
		return nil, err
	}
	return usuario, nil
}

// novaSessao emite o access token e persiste um novo refresh token.
func (s *Service) novaSessao(ctx context.Context, usuario *Usuario) (*Sessao, error) {
	agora := s.agora()
	accessToken, expiraEm, err := EmitirAccessToken(s.secret, *usuario, agora, s.accessTTL)
	if err != nil {
		return nil, err
	}
	refreshTexto, refreshHash, err := GerarRefreshToken()
	if err != nil {
		return nil, err
	}
	refresh := &RefreshToken{
		ID:        uid.Novo(),
		UsuarioID: usuario.ID,
		TokenHash: refreshHash,
		ExpiraEm:  agora.Add(s.refreshTTL),
	}
	if err := s.repo.CriarRefreshToken(ctx, refresh); err != nil {
		return nil, err
	}
	return &Sessao{
		Usuario:      *usuario,
		AccessToken:  accessToken,
		ExpiraEm:     expiraEm,
		RefreshToken: refreshTexto,
	}, nil
}

package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

func erroApp(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var erro *apperr.Error
	if !errors.As(err, &erro) {
		t.Fatalf("esperava *apperr.Error, veio %T (%v)", err, err)
	}
	return erro
}

func TestHashEVerificarSenha(t *testing.T) {
	hash, err := HashSenha("senha-segura-123")
	if err != nil {
		t.Fatalf("HashSenha: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("hash deveria estar no formato PHC argon2id: %q", hash)
	}
	if !VerificarSenha(hash, "senha-segura-123") {
		t.Fatal("senha correta deveria ser aceita")
	}
	if VerificarSenha(hash, "senha-errada") {
		t.Fatal("senha errada não pode ser aceita")
	}
	outro, err := HashSenha("senha-segura-123")
	if err != nil {
		t.Fatalf("HashSenha: %v", err)
	}
	if hash == outro {
		t.Fatal("hashes da mesma senha devem usar salts diferentes")
	}
}

func TestVerificarSenhaHashInvalido(t *testing.T) {
	for _, hash := range []string{"", "abc", "$argon2id$v=19$m=65536,t=3,p=2$invalido$invalido", "$bcrypt$..."} {
		if VerificarSenha(hash, "qualquer") {
			t.Fatalf("hash inválido %q não pode ser aceito", hash)
		}
	}
}

func TestAccessTokenIdaEVolta(t *testing.T) {
	agora := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	usuario := Usuario{ID: "u-1", Email: "ana@exemplo.com", Papel: PapelEmpresario}

	token, expiraEm, err := EmitirAccessToken("segredo", usuario, agora, 15*time.Minute)
	if err != nil {
		t.Fatalf("EmitirAccessToken: %v", err)
	}
	if !expiraEm.Equal(agora.Add(15 * time.Minute)) {
		t.Fatalf("expiraEm = %v", expiraEm)
	}

	claims, err := VerificarAccessToken("segredo", token, agora.Add(time.Minute))
	if err != nil {
		t.Fatalf("VerificarAccessToken: %v", err)
	}
	if claims.Sub != "u-1" || claims.Email != "ana@exemplo.com" || claims.Papel != PapelEmpresario {
		t.Fatalf("claims inesperadas: %+v", claims)
	}
	if claims.Emissor != emissorToken {
		t.Fatalf("emissor = %q", claims.Emissor)
	}
}

func TestAccessTokenRejeicoes(t *testing.T) {
	agora := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	usuario := Usuario{ID: "u-1", Email: "ana@exemplo.com", Papel: PapelEmpresario}
	token, _, err := EmitirAccessToken("segredo", usuario, agora, 15*time.Minute)
	if err != nil {
		t.Fatalf("EmitirAccessToken: %v", err)
	}
	partes := strings.Split(token, ".")

	if _, err := VerificarAccessToken("segredo", token, agora.Add(15*time.Minute)); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("token expirado deveria falhar: %v", err)
	}
	if _, err := VerificarAccessToken("outro-segredo", token, agora); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("segredo errado deveria falhar: %v", err)
	}
	if _, err := VerificarAccessToken("segredo", partes[0]+"."+partes[1]+".assinatura", agora); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("assinatura alterada deveria falhar: %v", err)
	}
	if _, err := VerificarAccessToken("segredo", "abc", agora); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("token malformado deveria falhar: %v", err)
	}
	if _, err := VerificarAccessToken("", token, agora); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("segredo vazio deveria falhar: %v", err)
	}

	// Cabeçalho alg=none não pode ser aceito.
	cabecalho, _ := json.Marshal(map[string]string{"alg": "none", "typ": "JWT"})
	carga, _ := json.Marshal(Claims{Sub: "u-1", ExpiraEm: agora.Add(time.Hour).Unix(), Emissor: emissorToken})
	falso := base64.RawURLEncoding.EncodeToString(cabecalho) + "." + base64.RawURLEncoding.EncodeToString(carga) + "."
	if _, err := VerificarAccessToken("segredo", falso, agora); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("alg=none deveria falhar: %v", err)
	}

	// Emissor diferente é rejeitado mesmo com assinatura válida.
	cabecalhoHS, _ := json.Marshal(cabecalhoJWT{Algoritmo: "HS256", Tipo: "JWT"})
	cargaOutro, _ := json.Marshal(Claims{Sub: "u-1", ExpiraEm: agora.Add(time.Hour).Unix(), Emissor: "outro"})
	dados := base64.RawURLEncoding.EncodeToString(cabecalhoHS) + "." + base64.RawURLEncoding.EncodeToString(cargaOutro)
	outroEmissor := dados + "." + assinar("segredo", dados)
	if _, err := VerificarAccessToken("segredo", outroEmissor, agora); !errors.Is(err, ErrTokenInvalido) {
		t.Fatalf("emissor errado deveria falhar: %v", err)
	}
}

type repoFake struct {
	mu        sync.Mutex
	usuarios  map[string]*Usuario
	porEmail  map[string]string
	tokens    map[string]*RefreshToken
	sequencia int
}

func novoRepoFake() *repoFake {
	return &repoFake{
		usuarios: map[string]*Usuario{},
		porEmail: map[string]string{},
		tokens:   map[string]*RefreshToken{},
	}
}

func (r *repoFake) CriarUsuario(_ context.Context, u *Usuario) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, existe := r.porEmail[u.Email]; existe {
		return ErrEmailEmUso
	}
	copia := *u
	copia.CriadoEm = time.Now()
	copia.AtualizadoEm = copia.CriadoEm
	r.usuarios[u.ID] = &copia
	r.porEmail[u.Email] = u.ID
	u.CriadoEm, u.AtualizadoEm = copia.CriadoEm, copia.AtualizadoEm
	return nil
}

func (r *repoFake) BuscarUsuarioPorEmail(_ context.Context, email string) (*Usuario, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.porEmail[email]
	if !ok {
		return nil, ErrUsuarioNaoEncontrado
	}
	copia := *r.usuarios[id]
	return &copia, nil
}

func (r *repoFake) BuscarUsuarioPorID(_ context.Context, id string) (*Usuario, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.usuarios[id]
	if !ok {
		return nil, ErrUsuarioNaoEncontrado
	}
	copia := *u
	return &copia, nil
}

func (r *repoFake) CriarRefreshToken(_ context.Context, t *RefreshToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copia := *t
	r.tokens[t.TokenHash] = &copia
	return nil
}

func (r *repoFake) BuscarRefreshTokenPorHash(_ context.Context, hash string) (*RefreshToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tokens[hash]
	if !ok {
		return nil, ErrRefreshNaoEncontrado
	}
	copia := *t
	return &copia, nil
}

func (r *repoFake) RevogarRefreshToken(_ context.Context, id string, em time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.tokens {
		if t.ID == id && t.RevogadoEm == nil {
			momento := em
			t.RevogadoEm = &momento
			return true, nil
		}
	}
	return false, nil
}

func TestRegistroLoginRefreshLogout(t *testing.T) {
	ctx := context.Background()
	repo := novoRepoFake()
	relogio := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	svc, err := Novo(repo, Opcoes{Secret: "segredo-teste", Agora: func() time.Time { return relogio }})
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}

	sessao, err := svc.Registrar(ctx, EntradaRegistro{Nome: "  Ana Souza ", Email: " Ana@Exemplo.COM ", Senha: "senha-forte-1"})
	if err != nil {
		t.Fatalf("Registrar: %v", err)
	}
	if sessao.Usuario.Email != "ana@exemplo.com" || sessao.Usuario.Nome != "Ana Souza" {
		t.Fatalf("dados normalizados inesperados: %+v", sessao.Usuario)
	}
	if sessao.Usuario.Papel != PapelEmpresario || sessao.Usuario.ID == "" {
		t.Fatalf("usuário inesperado: %+v", sessao.Usuario)
	}
	if sessao.AccessToken == "" || sessao.RefreshToken == "" || !sessao.ExpiraEm.After(relogio) {
		t.Fatalf("sessão incompleta: %+v", sessao)
	}
	if _, existe := repo.tokens[HashToken(sessao.RefreshToken)]; !existe {
		t.Fatal("refresh token deveria ser persistido como hash")
	}
	if _, existe := repo.tokens[sessao.RefreshToken]; existe {
		t.Fatal("refresh token não pode ser persistido em texto puro")
	}

	// E-mail duplicado (normalizado).
	_, err = svc.Registrar(ctx, EntradaRegistro{Nome: "Outra", Email: "ANA@exemplo.com", Senha: "senha-forte-2"})
	if ae := erroApp(t, err); ae.Status != 409 || ae.Codigo != "email_em_uso" {
		t.Fatalf("duplicado: %+v", ae)
	}

	// Validação de campos.
	_, err = svc.Registrar(ctx, EntradaRegistro{Nome: "", Email: "sem-arroba", Senha: "123"})
	ae := erroApp(t, err)
	if ae.Status != 422 || ae.Codigo != "validacao" {
		t.Fatalf("validação: %+v", ae)
	}
	for _, campo := range []string{"nome", "email", "senha"} {
		if ae.Campos[campo] == "" {
			t.Fatalf("faltou erro do campo %s: %+v", campo, ae.Campos)
		}
	}

	// Login inválido (senha errada e e-mail inexistente devolvem mesmo erro).
	_, err = svc.Login(ctx, "ana@exemplo.com", "errada")
	if ae := erroApp(t, err); ae.Status != 401 || ae.Codigo != "credenciais_invalidas" {
		t.Fatalf("senha errada: %+v", ae)
	}
	_, err = svc.Login(ctx, "ninguem@exemplo.com", "senha-forte-1")
	if ae := erroApp(t, err); ae.Status != 401 || ae.Codigo != "credenciais_invalidas" {
		t.Fatalf("usuário inexistente: %+v", ae)
	}

	login, err := svc.Login(ctx, "ANA@EXEMPLO.COM", "senha-forte-1")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	autenticado, err := svc.Autenticar(ctx, login.AccessToken)
	if err != nil {
		t.Fatalf("Autenticar: %v", err)
	}
	if autenticado.ID != sessao.Usuario.ID {
		t.Fatalf("Autenticar devolveu %+v", autenticado)
	}
	if _, err := svc.Autenticar(ctx, "token-invalido"); err == nil {
		t.Fatal("token inválido deveria falhar")
	}

	perfil, err := svc.Perfil(ctx, sessao.Usuario.ID)
	if err != nil {
		t.Fatalf("Perfil: %v", err)
	}
	if perfil.Email != "ana@exemplo.com" || perfil.SenhaHash == "" {
		t.Fatalf("perfil inesperado: %+v", perfil)
	}

	// Rotação: refresh antigo é revogado e não pode ser reutilizado.
	rotacionada, err := svc.Refresh(ctx, login.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if rotacionada.RefreshToken == login.RefreshToken {
		t.Fatal("refresh deveria rotacionar o token")
	}
	_, err = svc.Refresh(ctx, login.RefreshToken)
	if ae := erroApp(t, err); ae.Status != 401 || ae.Codigo != "refresh_invalido" {
		t.Fatalf("reuso do refresh: %+v", ae)
	}
	_, err = svc.Refresh(ctx, "desconhecido")
	if ae := erroApp(t, err); ae.Status != 401 {
		t.Fatalf("refresh desconhecido: %+v", ae)
	}

	// Logout revoga o refresh e é idempotente.
	if err := svc.Logout(ctx, rotacionada.RefreshToken); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if err := svc.Logout(ctx, rotacionada.RefreshToken); err != nil {
		t.Fatalf("Logout repetido: %v", err)
	}
	if err := svc.Logout(ctx, "desconhecido"); err != nil {
		t.Fatalf("Logout desconhecido: %v", err)
	}
	_, err = svc.Refresh(ctx, rotacionada.RefreshToken)
	if ae := erroApp(t, err); ae.Status != 401 || ae.Codigo != "refresh_invalido" {
		t.Fatalf("refresh após logout: %+v", ae)
	}

	// Expiração do refresh token (30 dias por padrão).
	expirada, err := svc.Login(ctx, "ana@exemplo.com", "senha-forte-1")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	relogio = relogio.Add(31 * 24 * time.Hour)
	_, err = svc.Refresh(ctx, expirada.RefreshToken)
	if ae := erroApp(t, err); ae.Status != 401 || ae.Codigo != "refresh_invalido" {
		t.Fatalf("refresh expirado: %+v", ae)
	}
}

func TestNovoExigeRepositorioESegredo(t *testing.T) {
	if _, err := Novo(nil, Opcoes{Secret: "x"}); err == nil {
		t.Fatal("repositório nulo deveria falhar")
	}
	if _, err := Novo(novoRepoFake(), Opcoes{}); err == nil {
		t.Fatal("segredo vazio deveria falhar")
	}
}

// Package agente cuida do cadastro e das regras dos agentes de IA (passos 2 a 9 do wizard).
package agente

import (
	"bytes"
	"context"
	"errors"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// Status possíveis de um agente.
const (
	StatusRascunho  = "rascunho"
	StatusPublicado = "publicado"
	StatusSuspenso  = "suspenso"
)

// TamanhoMaximoManualPDF é o limite do PDF de instruções (10 MB).
const TamanhoMaximoManualPDF = 10 << 20

// Erros de repositório do pacote agente.
var (
	ErrNaoEncontrado       = errors.New("agente: nao encontrado")
	ErrManualNaoEncontrado = errors.New("agente: manual pdf nao encontrado")
)

// Agente é o assistente de IA treinado por uma empresa.
type Agente struct {
	ID                    string    `json:"id"`
	EmpresaID             string    `json:"empresa_id"`
	Nome                  string    `json:"nome"`
	Apresentacao          string    `json:"apresentacao"`
	Regras                Regras    `json:"regras"`
	NomeResponsavel       string    `json:"nome_responsavel"`
	WhatsAppResponsavel   string    `json:"whatsapp_responsavel"`
	WhatsAppTransferencia string    `json:"whatsapp_transferencia"`
	ManualPDFNome         string    `json:"manual_pdf_nome"`
	Status                string    `json:"status"`
	CriadoEm              time.Time `json:"criado_em"`
	AtualizadoEm          time.Time `json:"atualizado_em"`
}

// Entrada são os dados aceitos ao criar ou atualizar um agente.
type Entrada struct {
	Nome                  string `json:"nome"`
	Apresentacao          string `json:"apresentacao"`
	Regras                Regras `json:"regras"`
	NomeResponsavel       string `json:"nome_responsavel"`
	WhatsAppResponsavel   string `json:"whatsapp_responsavel"`
	WhatsAppTransferencia string `json:"whatsapp_transferencia"`
}

// ResumoCatalogo são as regras que influenciam o catálogo.
type ResumoCatalogo struct {
	RealizaAgendamentos bool
	VendeProdutos       bool
	TiposProduto        []string
}

// Repository persiste agentes e suas regras (e cria o canal widget padrão).
type Repository interface {
	ListarPorEmpresa(ctx context.Context, empresaID string) ([]Agente, error)
	BuscarPorID(ctx context.Context, id string) (*Agente, error)
	// Criar grava o agente, as regras e o canal widget ativo por padrão.
	Criar(ctx context.Context, a *Agente) error
	// Atualizar grava os dados do agente e regras (insere regras se não existirem).
	Atualizar(ctx context.Context, a *Agente) error
	Excluir(ctx context.Context, id string) error
	AtualizarStatus(ctx context.Context, id, status string) error
	SalvarManualPDF(ctx context.Context, id, nome string, conteudo []byte) error
	RemoverManualPDF(ctx context.Context, id string) error
	BuscarManualPDF(ctx context.Context, id string) (nome string, conteudo []byte, err error)
}

// EmpresaResolver informa a empresa do usuário ou erro se ainda não existir.
type EmpresaResolver interface {
	IDDoUsuario(ctx context.Context, usuarioID string) (string, error)
	NomeDoUsuario(ctx context.Context, usuarioID string) (string, error)
}

// AssinaturaChecker verifica se o agente tem assinatura ativa (gating).
type AssinaturaChecker interface {
	TemAtiva(ctx context.Context, agenteID string) (bool, error)
}

// Service implementa as regras de negócio dos agentes.
type Service struct {
	repo        Repository
	empresas    EmpresaResolver
	assinaturas AssinaturaChecker
	agora       func() time.Time
}

// Novo cria o serviço de agentes.
func Novo(repo Repository, empresas EmpresaResolver, assinaturas AssinaturaChecker) *Service {
	return &Service{repo: repo, empresas: empresas, assinaturas: assinaturas, agora: time.Now}
}

// Listar devolve os agentes da empresa do usuário.
func (s *Service) Listar(ctx context.Context, usuarioID string) ([]Agente, error) {
	empresaID, err := s.empresas.IDDoUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	agentes, err := s.repo.ListarPorEmpresa(ctx, empresaID)
	if err != nil {
		return nil, err
	}
	if agentes == nil {
		agentes = []Agente{}
	}
	return agentes, nil
}

// Obter devolve um agente do usuário.
func (s *Service) Obter(ctx context.Context, usuarioID, agenteID string) (*Agente, error) {
	return s.obterDoUsuario(ctx, usuarioID, agenteID)
}

// NomeEmpresa devolve o nome da empresa do usuário (vazio se ainda não existir).
func (s *Service) NomeEmpresa(ctx context.Context, usuarioID string) (string, error) {
	return s.empresas.NomeDoUsuario(ctx, usuarioID)
}

// ResumoCatalogo devolve as regras do agente relevantes para o catálogo.
func (s *Service) ResumoCatalogo(ctx context.Context, usuarioID, agenteID string) (ResumoCatalogo, error) {
	agente, err := s.obterDoUsuario(ctx, usuarioID, agenteID)
	if err != nil {
		return ResumoCatalogo{}, err
	}
	tipos := make([]string, len(agente.Regras.TiposProduto))
	copy(tipos, agente.Regras.TiposProduto)
	return ResumoCatalogo{
		RealizaAgendamentos: agente.Regras.RealizaAgendamentos,
		VendeProdutos:       agente.Regras.VendeProdutos,
		TiposProduto:        tipos,
	}, nil
}

// Criar valida e cadastra um novo agente em rascunho.
func (s *Service) Criar(ctx context.Context, usuarioID string, entrada Entrada) (*Agente, error) {
	dados, campos := validarEntrada(entrada)
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}
	empresaID, err := s.empresas.IDDoUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}

	agora := s.agora()
	novo := &Agente{
		ID:                    uid.Novo(),
		EmpresaID:             empresaID,
		Nome:                  dados.nome,
		Apresentacao:          dados.apresentacao,
		Regras:                dados.regras,
		NomeResponsavel:       dados.nomeResponsavel,
		WhatsAppResponsavel:   dados.whatsappResponsavel,
		WhatsAppTransferencia: dados.whatsappTransferencia,
		Status:                StatusRascunho,
		CriadoEm:              agora,
		AtualizadoEm:          agora,
	}
	if err := s.repo.Criar(ctx, novo); err != nil {
		return nil, err
	}
	return novo, nil
}

// Atualizar valida e grava alterações do agente (o status não muda por aqui).
func (s *Service) Atualizar(ctx context.Context, usuarioID, agenteID string, entrada Entrada) (*Agente, error) {
	existente, err := s.obterDoUsuario(ctx, usuarioID, agenteID)
	if err != nil {
		return nil, err
	}
	dados, campos := validarEntrada(entrada)
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}

	existente.Nome = dados.nome
	existente.Apresentacao = dados.apresentacao
	existente.Regras = dados.regras
	existente.NomeResponsavel = dados.nomeResponsavel
	existente.WhatsAppResponsavel = dados.whatsappResponsavel
	existente.WhatsAppTransferencia = dados.whatsappTransferencia
	existente.AtualizadoEm = s.agora()

	if err := s.repo.Atualizar(ctx, existente); err != nil {
		return nil, err
	}
	return existente, nil
}

// Excluir remove um agente do usuário.
func (s *Service) Excluir(ctx context.Context, usuarioID, agenteID string) error {
	if _, err := s.obterDoUsuario(ctx, usuarioID, agenteID); err != nil {
		return err
	}
	return s.repo.Excluir(ctx, agenteID)
}

// Publicar ativa o agente nos canais, exigindo assinatura ativa (gating).
func (s *Service) Publicar(ctx context.Context, usuarioID, agenteID string) (*Agente, error) {
	agente, err := s.obterDoUsuario(ctx, usuarioID, agenteID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(agente.Nome) == "" {
		return nil, apperr.ValidacaoCampo("nome", "Informe o nome do agente antes de publicar.")
	}

	ativa := false
	if s.assinaturas != nil {
		ativa, err = s.assinaturas.TemAtiva(ctx, agente.ID)
		if err != nil {
			return nil, err
		}
	}
	if !ativa {
		return nil, apperr.PagamentoNecessario("assinatura_inativa", "É necessário ter uma assinatura ativa para publicar o agente.")
	}

	if agente.Status != StatusPublicado {
		if err := s.repo.AtualizarStatus(ctx, agente.ID, StatusPublicado); err != nil {
			return nil, err
		}
		agente.Status = StatusPublicado
		agente.AtualizadoEm = s.agora()
	}
	return agente, nil
}

// Despublicar devolve o agente ao status rascunho.
func (s *Service) Despublicar(ctx context.Context, usuarioID, agenteID string) (*Agente, error) {
	agente, err := s.obterDoUsuario(ctx, usuarioID, agenteID)
	if err != nil {
		return nil, err
	}
	if agente.Status != StatusRascunho {
		if err := s.repo.AtualizarStatus(ctx, agente.ID, StatusRascunho); err != nil {
			return nil, err
		}
		agente.Status = StatusRascunho
		agente.AtualizadoEm = s.agora()
	}
	return agente, nil
}

// DefinirStatus altera o status do agente sem checar posse (uso interno do gating de
// assinatura: suspende o agente inadimplente e o republica após a regularização).
func (s *Service) DefinirStatus(ctx context.Context, agenteID, status string) error {
	if status != StatusRascunho && status != StatusPublicado && status != StatusSuspenso {
		return apperr.ValidacaoCampo("status", "Status de agente inválido.")
	}
	if _, err := s.repo.BuscarPorID(ctx, agenteID); err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
		}
		return err
	}
	return s.repo.AtualizarStatus(ctx, agenteID, status)
}

// SalvarManualPDF valida e guarda o PDF de instruções do agente.
func (s *Service) SalvarManualPDF(ctx context.Context, usuarioID, agenteID, nomeArquivo string, conteudo []byte) error {
	agente, err := s.obterDoUsuario(ctx, usuarioID, agenteID)
	if err != nil {
		return err
	}
	if len(conteudo) == 0 {
		return apperr.ValidacaoCampo("arquivo", "Envie um arquivo PDF.")
	}
	if len(conteudo) > TamanhoMaximoManualPDF {
		return apperr.ValidacaoCampo("arquivo", "O PDF deve ter no máximo 10 MB.")
	}
	if !bytes.HasPrefix(conteudo, []byte("%PDF-")) {
		return apperr.ValidacaoCampo("arquivo", "O arquivo enviado não é um PDF válido.")
	}

	nome := strings.ReplaceAll(strings.TrimSpace(nomeArquivo), "\\", "/")
	nome = strings.TrimSpace(path.Base(nome))
	if nome == "" || nome == "." || nome == "/" {
		nome = "manual.pdf"
	}
	if runas := []rune(nome); len(runas) > 200 {
		nome = string(runas[:200])
	}
	return s.repo.SalvarManualPDF(ctx, agente.ID, nome, conteudo)
}

// RemoverManualPDF apaga o PDF de instruções do agente.
func (s *Service) RemoverManualPDF(ctx context.Context, usuarioID, agenteID string) error {
	agente, err := s.obterDoUsuario(ctx, usuarioID, agenteID)
	if err != nil {
		return err
	}
	return s.repo.RemoverManualPDF(ctx, agente.ID)
}

// ManualPDF devolve nome e conteúdo do manual PDF do agente do usuário.
// Sem manual, devolve valores vazios e nenhum erro.
func (s *Service) ManualPDF(ctx context.Context, usuarioID, agenteID string) (string, []byte, error) {
	agenteAtual, err := s.obterDoUsuario(ctx, usuarioID, agenteID)
	if err != nil {
		return "", nil, err
	}
	nome, conteudo, err := s.repo.BuscarManualPDF(ctx, agenteAtual.ID)
	if err != nil {
		if errors.Is(err, ErrManualNaoEncontrado) {
			return "", nil, nil
		}
		return "", nil, err
	}
	return nome, conteudo, nil
}

// NomeEmpresaDoAgente devolve o nome da empresa dona do agente (vazio se não existir).
func (s *Service) NomeEmpresaDoAgente(ctx context.Context, agenteID string) (string, error) {
	agenteAtual, err := s.repo.BuscarPorID(ctx, agenteID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return "", nil
		}
		return "", err
	}
	if resolvedor, ok := s.empresas.(interface {
		NomePorID(ctx context.Context, empresaID string) (string, error)
	}); ok {
		return resolvedor.NomePorID(ctx, agenteAtual.EmpresaID)
	}
	return "", nil
}

// ObterPorID devolve o agente pelo id (uso interno de canais e webhook; não verifica posse).
func (s *Service) ObterPorID(ctx context.Context, agenteID string) (*Agente, error) {
	agenteAtual, err := s.repo.BuscarPorID(ctx, agenteID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return nil, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
		}
		return nil, err
	}
	return agenteAtual, nil
}

// ManualPDFPorAgente devolve nome e conteúdo do manual PDF pelo id do agente.
// Sem manual, devolve valores vazios e nenhum erro.
func (s *Service) ManualPDFPorAgente(ctx context.Context, agenteID string) (string, []byte, error) {
	nome, conteudo, err := s.repo.BuscarManualPDF(ctx, agenteID)
	if err != nil {
		if errors.Is(err, ErrManualNaoEncontrado) {
			return "", nil, nil
		}
		return "", nil, err
	}
	return nome, conteudo, nil
}

type dadosValidados struct {
	nome                  string
	apresentacao          string
	regras                Regras
	nomeResponsavel       string
	whatsappResponsavel   string
	whatsappTransferencia string
}

func validarEntrada(entrada Entrada) (dadosValidados, map[string]string) {
	campos := map[string]string{}
	dados := dadosValidados{
		nome:                  strings.TrimSpace(entrada.Nome),
		apresentacao:          strings.TrimSpace(entrada.Apresentacao),
		regras:                NormalizarRegras(entrada.Regras),
		nomeResponsavel:       strings.TrimSpace(entrada.NomeResponsavel),
		whatsappResponsavel:   strings.TrimSpace(entrada.WhatsAppResponsavel),
		whatsappTransferencia: strings.TrimSpace(entrada.WhatsAppTransferencia),
	}

	if dados.nome == "" {
		campos["nome"] = "Informe o nome do agente."
	} else if utf8.RuneCountInString(dados.nome) > 80 {
		campos["nome"] = "Use no máximo 80 caracteres."
	}
	if utf8.RuneCountInString(dados.apresentacao) > 2000 {
		campos["apresentacao"] = "Use no máximo 2000 caracteres."
	}
	if utf8.RuneCountInString(dados.nomeResponsavel) > 120 {
		campos["nome_responsavel"] = "Use no máximo 120 caracteres."
	}
	if !telefoneValido(dados.whatsappResponsavel) {
		campos["whatsapp_responsavel"] = "Informe apenas números, +, espaços, parênteses e hífen (máx. 30 caracteres)."
	}
	if !telefoneValido(dados.whatsappTransferencia) {
		campos["whatsapp_transferencia"] = "Informe apenas números, +, espaços, parênteses e hífen (máx. 30 caracteres)."
	}

	for campo, mensagem := range ValidarRegras(dados.regras) {
		campos[campo] = mensagem
	}
	return dados, campos
}

func telefoneValido(valor string) bool {
	if len(valor) > 30 {
		return false
	}
	for _, r := range valor {
		switch {
		case r >= '0' && r <= '9':
		case r == '+', r == '-', r == ' ', r == '(', r == ')':
		default:
			return false
		}
	}
	return true
}

func (s *Service) obterDoUsuario(ctx context.Context, usuarioID, agenteID string) (*Agente, error) {
	empresaID, err := s.empresas.IDDoUsuario(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	agente, err := s.repo.BuscarPorID(ctx, agenteID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return nil, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
		}
		return nil, err
	}
	if agente.EmpresaID != empresaID {
		// Não revela a existência de agentes de outras empresas.
		return nil, apperr.NaoEncontrado("agente_nao_encontrado", "Agente não encontrado.")
	}
	return agente, nil
}

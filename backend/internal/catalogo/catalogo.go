// Package catalogo cuida dos itens (serviços e produtos) vendidos por cada agente.
package catalogo

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/uid"
)

// MaxItensPorAgente é o limite de itens do catálogo (formset 0–10 do wizard).
const MaxItensPorAgente = 10

// Tipos de item do catálogo.
const (
	TipoServico        = "servico"
	TipoProdutoFisico  = agente.TipoProdutoFisico
	TipoProdutoVirtual = agente.TipoProdutoVirtual
	TipoImovel         = agente.TipoProdutoImovel
)

// Unidades de duração.
const (
	UnidadeMinuto = "minuto"
	UnidadeHora   = "hora"
	UnidadeDia    = "dia"
)

var tiposValidos = map[string]bool{
	TipoServico:        true,
	TipoProdutoFisico:  true,
	TipoProdutoVirtual: true,
	TipoImovel:         true,
}

var unidadesValidas = map[string]bool{
	UnidadeMinuto: true,
	UnidadeHora:   true,
	UnidadeDia:    true,
}

// Erros de repositório do pacote catalogo.
var (
	ErrNaoEncontrado = errors.New("catalogo: item nao encontrado")
	ErrNomeDuplicado = errors.New("catalogo: ja existe item com esse nome")
)

// Item é um serviço ou produto do catálogo de um agente.
type Item struct {
	ID              string    `json:"id"`
	AgenteID        string    `json:"agente_id"`
	Nome            string    `json:"nome"`
	NomeNormalizado string    `json:"nome_normalizado"`
	Tipo            string    `json:"tipo"`
	PrecoCentavos   int64     `json:"preco_centavos"`
	Duracao         *int      `json:"duracao,omitempty"`
	DuracaoUnidade  string    `json:"duracao_unidade,omitempty"`
	Link            string    `json:"link"`
	Ativo           bool      `json:"ativo"`
	CriadoEm        time.Time `json:"criado_em"`
	AtualizadoEm    time.Time `json:"atualizado_em"`
}

// Entrada são os dados aceitos ao criar ou atualizar um item.
type Entrada struct {
	Nome           string `json:"nome"`
	Tipo           string `json:"tipo"`
	PrecoCentavos  int64  `json:"preco_centavos"`
	Duracao        *int   `json:"duracao"`
	DuracaoUnidade string `json:"duracao_unidade"`
	Link           string `json:"link"`
	Ativo          *bool  `json:"ativo"`
}

// Repository persiste os itens do catálogo.
type Repository interface {
	ListarPorAgente(ctx context.Context, agenteID string) ([]Item, error)
	BuscarPorID(ctx context.Context, id string) (*Item, error)
	Criar(ctx context.Context, item *Item) error
	Atualizar(ctx context.Context, item *Item) error
	Excluir(ctx context.Context, id string) error
	ContarPorAgente(ctx context.Context, agenteID string) (int, error)
}

// Agentes fornece as regras do agente e valida a posse pelo usuário.
type Agentes interface {
	ResumoCatalogo(ctx context.Context, usuarioID, agenteID string) (agente.ResumoCatalogo, error)
}

// Service implementa as regras do catálogo.
type Service struct {
	repo    Repository
	agentes Agentes
}

// Novo cria o serviço de catálogo.
func Novo(repo Repository, agentes Agentes) *Service {
	return &Service{repo: repo, agentes: agentes}
}

// Listar devolve os itens do catálogo do agente.
func (s *Service) Listar(ctx context.Context, usuarioID, agenteID string) ([]Item, error) {
	if _, err := s.agentes.ResumoCatalogo(ctx, usuarioID, agenteID); err != nil {
		return nil, err
	}
	itens, err := s.repo.ListarPorAgente(ctx, agenteID)
	if err != nil {
		return nil, err
	}
	if itens == nil {
		itens = []Item{}
	}
	return itens, nil
}

// ListarPorAgente devolve os itens do catálogo pelo id do agente, sem checar
// posse (uso interno de canais/webhook/widget, que já validaram o agente).
func (s *Service) ListarPorAgente(ctx context.Context, agenteID string) ([]Item, error) {
	itens, err := s.repo.ListarPorAgente(ctx, agenteID)
	if err != nil {
		return nil, err
	}
	if itens == nil {
		itens = []Item{}
	}
	return itens, nil
}

// Criar valida e adiciona um item ao catálogo do agente.
func (s *Service) Criar(ctx context.Context, usuarioID, agenteID string, entrada Entrada) (*Item, error) {
	resumo, err := s.agentes.ResumoCatalogo(ctx, usuarioID, agenteID)
	if err != nil {
		return nil, err
	}
	validado, campos := validarEntrada(entrada, resumo)
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}
	total, err := s.repo.ContarPorAgente(ctx, agenteID)
	if err != nil {
		return nil, err
	}
	if total >= MaxItensPorAgente {
		return nil, apperr.Conflito("limite_catalogo", "O catálogo permite no máximo 10 itens por agente.")
	}

	item := &Item{
		ID:              uid.Novo(),
		AgenteID:        agenteID,
		Nome:            validado.nome,
		NomeNormalizado: validado.nomeNormalizado,
		Tipo:            validado.tipo,
		PrecoCentavos:   validado.precoCentavos,
		Duracao:         validado.duracao,
		DuracaoUnidade:  validado.duracaoUnidade,
		Link:            validado.link,
		Ativo:           true,
	}
	if entrada.Ativo != nil {
		item.Ativo = *entrada.Ativo
	}
	if err := s.repo.Criar(ctx, item); err != nil {
		return nil, traduzirErroRepositorio(err)
	}
	return item, nil
}

// Atualizar substitui os dados de um item existente do usuário.
func (s *Service) Atualizar(ctx context.Context, usuarioID, itemID string, entrada Entrada) (*Item, error) {
	item, err := s.buscarDoUsuario(ctx, usuarioID, itemID)
	if err != nil {
		return nil, err
	}
	validado, campos := validarEntrada(entrada, item.resumo)
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}

	item.Item.Nome = validado.nome
	item.Item.NomeNormalizado = validado.nomeNormalizado
	item.Item.Tipo = validado.tipo
	item.Item.PrecoCentavos = validado.precoCentavos
	item.Item.Duracao = validado.duracao
	item.Item.DuracaoUnidade = validado.duracaoUnidade
	item.Item.Link = validado.link
	if entrada.Ativo != nil {
		item.Item.Ativo = *entrada.Ativo
	}
	if err := s.repo.Atualizar(ctx, &item.Item); err != nil {
		return nil, traduzirErroRepositorio(err)
	}
	return &item.Item, nil
}

// Excluir remove um item do catálogo do usuário.
func (s *Service) Excluir(ctx context.Context, usuarioID, itemID string) error {
	if _, err := s.buscarDoUsuario(ctx, usuarioID, itemID); err != nil {
		return err
	}
	return s.repo.Excluir(ctx, itemID)
}

type itemComResumo struct {
	Item
	resumo agente.ResumoCatalogo
}

func (s *Service) buscarDoUsuario(ctx context.Context, usuarioID, itemID string) (*itemComResumo, error) {
	item, err := s.repo.BuscarPorID(ctx, itemID)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return nil, apperr.NaoEncontrado("item_nao_encontrado", "Item do catálogo não encontrado.")
		}
		return nil, err
	}
	resumo, err := s.agentes.ResumoCatalogo(ctx, usuarioID, item.AgenteID)
	if err != nil {
		if ae, ok := err.(*apperr.Error); ok && ae.Codigo == "agente_nao_encontrado" {
			return nil, apperr.NaoEncontrado("item_nao_encontrado", "Item do catálogo não encontrado.")
		}
		return nil, err
	}
	return &itemComResumo{Item: *item, resumo: resumo}, nil
}

func traduzirErroRepositorio(err error) error {
	if errors.Is(err, ErrNomeDuplicado) {
		return apperr.Conflito("nome_duplicado", "Já existe um item com esse nome no catálogo.")
	}
	return err
}

// Normalizar produz a chave de comparação de nomes: minúsculas, sem acentos,
// apenas letras/dígitos e espaços simples.
func Normalizar(texto string) string {
	var b strings.Builder
	ultimoEspaco := true
	for _, r := range strings.ToLower(strings.TrimSpace(texto)) {
		r = semAcento(r)
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			ultimoEspaco = false
		default:
			if !ultimoEspaco {
				b.WriteByte(' ')
				ultimoEspaco = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func semAcento(r rune) rune {
	switch r {
	case 'á', 'à', 'â', 'ã', 'ä', 'å':
		return 'a'
	case 'é', 'è', 'ê', 'ë':
		return 'e'
	case 'í', 'ì', 'î', 'ï':
		return 'i'
	case 'ó', 'ò', 'ô', 'õ', 'ö':
		return 'o'
	case 'ú', 'ù', 'û', 'ü':
		return 'u'
	case 'ç':
		return 'c'
	case 'ñ':
		return 'n'
	case 'ý', 'ÿ':
		return 'y'
	}
	return r
}

type dadosValidados struct {
	nome            string
	nomeNormalizado string
	tipo            string
	precoCentavos   int64
	duracao         *int
	duracaoUnidade  string
	link            string
}

func validarEntrada(entrada Entrada, resumo agente.ResumoCatalogo) (dadosValidados, map[string]string) {
	campos := map[string]string{}
	dados := dadosValidados{}

	dados.nome = strings.TrimSpace(entrada.Nome)
	dados.nomeNormalizado = Normalizar(dados.nome)
	if dados.nome == "" {
		campos["nome"] = "Informe o nome do item."
	} else if utf8.RuneCountInString(dados.nome) > 120 {
		campos["nome"] = "Use no máximo 120 caracteres."
	} else if dados.nomeNormalizado == "" {
		campos["nome"] = "Informe um nome com letras ou números."
	}

	dados.tipo = strings.TrimSpace(entrada.Tipo)
	if !tiposValidos[dados.tipo] {
		campos["tipo"] = "Tipo deve ser servico, produto_fisico, produto_virtual ou imovel."
	}

	if entrada.PrecoCentavos < 0 {
		campos["preco_centavos"] = "O preço não pode ser negativo."
	} else if entrada.PrecoCentavos > 100_000_000_000 {
		campos["preco_centavos"] = "Preço acima do limite permitido."
	}
	dados.precoCentavos = entrada.PrecoCentavos

	dados.link = strings.TrimSpace(entrada.Link)
	if dados.link != "" {
		alvo, err := url.Parse(dados.link)
		if len(dados.link) > 500 || err != nil || (alvo.Scheme != "http" && alvo.Scheme != "https") || alvo.Host == "" {
			campos["link"] = "Informe um link http(s) válido."
		}
	}

	duracaoObrigatoria := dados.tipo == TipoServico || dados.tipo == TipoProdutoVirtual
	if entrada.Duracao == nil {
		if duracaoObrigatoria {
			campos["duracao"] = "Informe uma duração maior que zero."
		}
	} else if *entrada.Duracao <= 0 {
		campos["duracao"] = "Informe uma duração maior que zero."
	} else {
		duracao := *entrada.Duracao
		dados.duracao = &duracao
	}

	unidade := strings.TrimSpace(entrada.DuracaoUnidade)
	if dados.duracao == nil {
		if unidade != "" {
			campos["duracao_unidade"] = "Informe a duração ao definir a unidade."
		}
	} else {
		if unidade == "" {
			if dados.tipo == TipoProdutoVirtual {
				unidade = UnidadeDia
			} else {
				unidade = UnidadeMinuto
			}
		}
		if !unidadesValidas[unidade] {
			campos["duracao_unidade"] = "Unidade deve ser minuto, hora ou dia."
		} else if dados.tipo == TipoProdutoVirtual && unidade != UnidadeDia {
			campos["duracao_unidade"] = "Para produto virtual a duração deve ser em dias (acesso por X dias)."
		} else {
			dados.duracaoUnidade = unidade
		}
	}

	switch dados.tipo {
	case TipoServico:
		if !resumo.RealizaAgendamentos {
			campos["tipo"] = "O agente não está configurado para atendimentos/agendamentos."
		}
	case TipoProdutoFisico, TipoProdutoVirtual, TipoImovel:
		if !resumo.VendeProdutos {
			campos["tipo"] = "O agente não está configurado para venda de produtos."
		} else if len(resumo.TiposProduto) > 0 && !contem(resumo.TiposProduto, dados.tipo) {
			campos["tipo"] = "Tipo de produto não habilitado nas regras do agente."
		}
	}

	return dados, campos
}

func contem(lista []string, valor string) bool {
	for _, item := range lista {
		if item == valor {
			return true
		}
	}
	return false
}

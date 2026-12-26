package motor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/pdftext"
)

// maxManualCaracteres limita o trecho extraído do manual PDF incluído no prompt.
const maxManualCaracteres = pdftext.MaxCaracteresPadrao

// Service atende ao chat de teste do agente (wizard e painel).
type Service struct {
	agentes     *agente.Service
	catalogo    *catalogo.Service
	respondedor Respondedor

	muManual sync.Mutex
	manuais  map[string]string // hash SHA-256 do PDF -> texto extraído
}

// Novo monta o serviço do motor com o respondedor informado (padrão determinístico).
func Novo(agentes *agente.Service, catalogoSvc *catalogo.Service, respondedor Respondedor) *Service {
	if respondedor == nil {
		respondedor = Deterministico{}
	}
	return &Service{agentes: agentes, catalogo: catalogoSvc, respondedor: respondedor}
}

// Resposta é o retorno do chat de teste.
type Resposta struct {
	Resposta string `json:"resposta"`
}

// Testar responde a uma mensagem no contexto do agente do usuário.
// Mensagem vazia devolve a saudação inicial com a lista de preços.
func (s *Service) Testar(ctx context.Context, usuarioID, agenteID, mensagem string) (*Resposta, error) {
	if s == nil || s.agentes == nil || s.catalogo == nil || s.respondedor == nil {
		return nil, errors.New("motor: servico nao configurado")
	}
	agenteAtual, err := s.agentes.Obter(ctx, usuarioID, agenteID)
	if err != nil {
		return nil, err
	}
	itens, err := s.catalogo.Listar(ctx, usuarioID, agenteID)
	if err != nil {
		return nil, err
	}
	nomeEmpresa, err := s.agentes.NomeEmpresa(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	contexto := Contexto{
		AgenteNome:            agenteAtual.Nome,
		Apresentacao:          agenteAtual.Apresentacao,
		EmpresaNome:           nomeEmpresa,
		Regras:                agenteAtual.Regras,
		Itens:                 itens,
		WhatsAppTransferencia: agenteAtual.WhatsAppTransferencia,
		NomeResponsavel:       agenteAtual.NomeResponsavel,
	}
	if nome, conteudo, err := s.agentes.ManualPDF(ctx, usuarioID, agenteID); err == nil && len(conteudo) > 0 {
		contexto.ManualNome = nome
		contexto.ManualTexto = s.textoManual(conteudo)
	}
	texto, err := s.respondedor.Responder(ctx, contexto, mensagem)
	if err != nil {
		return nil, err
	}
	return &Resposta{Resposta: texto}, nil
}

// textoManual extrai o texto do PDF com cache em memória por hash do conteúdo.
func (s *Service) textoManual(conteudo []byte) string {
	soma := sha256.Sum256(conteudo)
	chave := hex.EncodeToString(soma[:])

	s.muManual.Lock()
	if texto, ok := s.manuais[chave]; ok {
		s.muManual.Unlock()
		return texto
	}
	s.muManual.Unlock()

	texto, err := pdftext.Extrair(conteudo, maxManualCaracteres)
	if err != nil {
		texto = ""
	}

	s.muManual.Lock()
	if s.manuais == nil {
		s.manuais = map[string]string{}
	}
	if len(s.manuais) >= 32 {
		// Cache simples e limitado: descarta tudo ao encher.
		s.manuais = map[string]string{}
	}
	s.manuais[chave] = texto
	s.muManual.Unlock()
	return texto
}

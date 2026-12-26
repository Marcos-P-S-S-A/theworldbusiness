package motor

import (
	"context"
	"errors"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
)

// Service atende ao chat de teste do agente (wizard e painel).
type Service struct {
	agentes     *agente.Service
	catalogo    *catalogo.Service
	respondedor Respondedor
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
	contexto := Contexto{
		AgenteNome:            agenteAtual.Nome,
		Apresentacao:          agenteAtual.Apresentacao,
		Regras:                agenteAtual.Regras,
		Itens:                 itens,
		WhatsAppTransferencia: agenteAtual.WhatsAppTransferencia,
	}
	texto, err := s.respondedor.Responder(ctx, contexto, mensagem)
	if err != nil {
		return nil, err
	}
	return &Resposta{Resposta: texto}, nil
}

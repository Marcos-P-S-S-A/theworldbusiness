package canais

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
)

// Limites de entrada do widget do site.
const (
	TamanhoMaximoMensagemWidget = 2000
	TamanhoMaximoContatoWidget  = 80
	ContatoPadraoWidget         = "visitante"
)

// RespostaWidget é o retorno de uma mensagem enviada pelo widget do site.
type RespostaWidget struct {
	Resposta   string `json:"resposta"`
	ConversaID string `json:"conversa_id"`
}

// ConversarWidget responde a uma mensagem do visitante no widget do site.
// Só atende agente publicado e com assinatura ativa (gating).
func (s *Service) ConversarWidget(ctx context.Context, chave, contato, mensagem string) (*RespostaWidget, error) {
	chave = strings.TrimSpace(chave)
	contato = strings.TrimSpace(contato)
	if contato == "" {
		contato = ContatoPadraoWidget
	}
	mensagem = strings.TrimSpace(mensagem)

	campos := map[string]string{}
	switch {
	case mensagem == "":
		campos["mensagem"] = "Informe a mensagem."
	case len([]rune(mensagem)) > TamanhoMaximoMensagemWidget:
		campos["mensagem"] = "Use no máximo 2000 caracteres."
	}
	if !contatoWidgetValido(contato) {
		campos["contato"] = "Identificador de contato inválido."
	}
	if len(campos) > 0 {
		return nil, apperr.Validacao(campos)
	}

	canal, err := s.repo.BuscarPorExterno(ctx, TipoWidget, chave)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return nil, apperr.NaoEncontrado("widget_nao_encontrado", "Widget não encontrado.")
		}
		return nil, err
	}
	if canal.Status != StatusConectado {
		return nil, apperr.NaoEncontrado("widget_nao_encontrado", "Widget não encontrado.")
	}

	agenteAtual, err := s.agentes.ObterPorID(ctx, canal.AgenteID)
	if err != nil {
		var erroApp *apperr.Error
		if errors.As(err, &erroApp) && erroApp.Status == http.StatusNotFound {
			return nil, apperr.NaoEncontrado("widget_nao_encontrado", "Widget não encontrado.")
		}
		return nil, err
	}
	if agenteAtual.Status != agente.StatusPublicado {
		return nil, apperr.Novo(http.StatusForbidden, "agente_nao_publicado", "Este agente ainda não foi publicado.")
	}
	if err := s.exigirAssinatura(ctx, agenteAtual.ID); err != nil {
		return nil, err
	}
	if s.conversas == nil || s.motor == nil {
		return nil, errors.New("canais: conversas/motor nao configurados")
	}

	conversaAtual, err := s.conversas.ObterOuCriar(ctx, agenteAtual.ID, canal.ID, contato)
	if err != nil {
		return nil, err
	}
	historico, err := s.conversas.Historico(ctx, conversaAtual.ID)
	if err != nil {
		return nil, err
	}
	if _, err := s.conversas.Registrar(ctx, conversaAtual.ID, conversa.DirecaoEntrada, mensagem, conversa.StatusRecebida); err != nil {
		return nil, err
	}
	resposta, err := s.motor.ResponderNoAgente(ctx, agenteAtual.ID, historico, mensagem)
	if err != nil {
		return nil, err
	}
	if _, err := s.conversas.Registrar(ctx, conversaAtual.ID, conversa.DirecaoSaida, resposta, conversa.StatusEntregue); err != nil {
		return nil, err
	}
	return &RespostaWidget{Resposta: resposta, ConversaID: conversaAtual.ID}, nil
}

func contatoWidgetValido(contato string) bool {
	if contato == "" || len(contato) > TamanhoMaximoContatoWidget {
		return false
	}
	for _, r := range contato {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

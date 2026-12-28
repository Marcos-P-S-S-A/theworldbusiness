package canais

import (
	"context"
	"errors"
	"net/http"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/meta"
)

// ResultadoWebhook resume o processamento de um lote de eventos da Meta.
type ResultadoWebhook struct {
	Recebidos   int `json:"recebidos"`
	Processados int `json:"processados"`
	Duplicados  int `json:"duplicados"`
	Ignorados   int `json:"ignorados"`
}

// ProcessarWebhook valida a assinatura X-Hub-Signature-256, deduplica cada evento
// em webhook_eventos e responde às mensagens de texto usando o motor do agente,
// enviando a resposta pela Graph API. Eventos já vistos são contados como
// duplicados e não geram nova mensagem nem novo envio.
func (s *Service) ProcessarWebhook(ctx context.Context, corpo []byte, assinatura string) (*ResultadoWebhook, error) {
	if !s.cliente.Configurado() {
		return nil, apperr.Novo(http.StatusServiceUnavailable, "meta_nao_configurada", "Integração Meta não configurada (META_APP_ID/META_APP_SECRET).")
	}
	if !meta.VerificarAssinatura(s.cliente.AppSecret(), corpo, assinatura) {
		return nil, apperr.Novo(http.StatusForbidden, "assinatura_invalida", "Assinatura do webhook inválida.")
	}
	if s.eventos == nil {
		return nil, errors.New("canais: repositorio de eventos nao configurado")
	}
	eventos, err := meta.InterpretarPayload(corpo)
	if err != nil {
		return nil, apperr.BadRequest("payload_invalido", "Payload do webhook inválido.")
	}

	resultado := &ResultadoWebhook{Recebidos: len(eventos)}
	for _, evento := range eventos {
		idEvento, novo, err := s.eventos.RegistrarEvento(ctx, OrigemWebhookMeta, evento.Chave, corpo)
		if err != nil {
			return nil, err
		}
		if !novo {
			resultado.Duplicados++
			continue
		}
		processado, err := s.processarEvento(ctx, evento)
		if err != nil {
			// Libera a chave para a próxima entrega da Meta tentar de novo.
			_ = s.eventos.RemoverEvento(ctx, idEvento)
			s.logger.Warn("webhook meta: falha ao processar evento", "chave", evento.Chave, "err", err)
			return nil, err
		}
		if err := s.eventos.MarcarProcessado(ctx, idEvento); err != nil {
			return nil, err
		}
		if processado {
			resultado.Processados++
		} else {
			resultado.Ignorados++
		}
	}
	return resultado, nil
}

// processarEvento trata um evento já registrado. Devolve processado=true quando
// a mensagem virou conversa e teve resposta; false quando foi ignorado (evento
// que não é mensagem de texto, canal inexistente, agente não publicado ou sem
// assinatura ativa).
func (s *Service) processarEvento(ctx context.Context, evento meta.Evento) (bool, error) {
	if evento.Tipo != meta.EventoTipoMensagem {
		return false, nil
	}
	if s.conversas == nil || s.motor == nil {
		return false, errors.New("canais: conversas/motor nao configurados")
	}
	canal, err := s.repo.BuscarPorExterno(ctx, evento.CanalTipo, evento.CanalExterno)
	if err != nil {
		if errors.Is(err, ErrNaoEncontrado) {
			return false, nil
		}
		return false, err
	}
	agenteAtual, err := s.agentes.ObterPorID(ctx, canal.AgenteID)
	if err != nil {
		var erroApp *apperr.Error
		if errors.As(err, &erroApp) && erroApp.Status == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	if agenteAtual.Status != agente.StatusPublicado {
		return false, nil
	}
	ativa := false
	if s.assinaturas != nil {
		ativa, err = s.assinaturas.TemAtiva(ctx, canal.AgenteID)
		if err != nil {
			return false, err
		}
	}
	if !ativa {
		return false, nil
	}
	credenciais, err := s.decifrarCredenciais(canal)
	if err != nil {
		return false, err
	}

	conversaAtual, err := s.conversas.ObterOuCriar(ctx, canal.AgenteID, canal.ID, evento.ContatoExterno)
	if err != nil {
		return false, err
	}
	historico, err := s.conversas.Historico(ctx, conversaAtual.ID)
	if err != nil {
		return false, err
	}
	if _, err := s.conversas.Registrar(ctx, conversaAtual.ID, conversa.DirecaoEntrada, evento.Texto, conversa.StatusRecebida); err != nil {
		return false, err
	}
	resposta, err := s.motor.ResponderNoAgente(ctx, canal.AgenteID, historico, evento.Texto)
	if err != nil {
		return false, err
	}
	saida, err := s.conversas.Registrar(ctx, conversaAtual.ID, conversa.DirecaoSaida, resposta, conversa.StatusPendente)
	if err != nil {
		return false, err
	}

	status := conversa.StatusEnviada
	if _, err := s.cliente.EnviarMensagem(ctx, meta.Envio{
		Tipo:           canal.Tipo,
		DestinatarioID: canal.IdentificadorExterno,
		Token:          credenciais.Token,
		Para:           evento.ContatoExterno,
		Texto:          resposta,
	}); err != nil {
		// A resposta fica registrada com status erro/pendente para retentativa futura do worker.
		status = conversa.StatusErro
		s.logger.Warn("webhook meta: envio da resposta falhou", "canal_id", canal.ID, "tipo", canal.Tipo, "err", err)
	}
	if err := s.conversas.AtualizarStatusMensagem(ctx, saida.ID, status); err != nil {
		return false, err
	}
	return true, nil
}

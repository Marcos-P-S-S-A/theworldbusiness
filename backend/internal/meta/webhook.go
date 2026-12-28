package meta

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Tipos de evento interpretados do webhook.
const (
	EventoTipoMensagem = "mensagem"
	EventoTipoIgnorado = "ignorado"
)

// LimiteTextoMensagem é o tamanho máximo do texto vindo de um canal externo.
const LimiteTextoMensagem = 4000

// ErrPayloadInvalido indica um corpo de webhook que não é um JSON de eventos da Meta.
var ErrPayloadInvalido = errors.New("meta: payload de webhook invalido")

// Evento é uma unidade idempotente extraída do corpo do webhook.
type Evento struct {
	// Chave identifica o evento para idempotência (ex.: "msg:<mid>" ou "event:<hash>").
	Chave string
	// Tipo é EventoTipoMensagem (mensagem de texto recebida) ou EventoTipoIgnorado.
	Tipo string
	// CanalTipo é whatsapp, messenger ou instagram (vazio quando ignorado).
	CanalTipo string
	// CanalExterno identifica o canal do agente: page id, ig user id ou phone_number_id.
	CanalExterno string
	// ContatoExterno identifica o remetente: PSID, IGSID ou telefone.
	ContatoExterno string
	Texto          string
	MensagemID     string
}

// VerificarAssinatura confere o cabeçalho X-Hub-Signature-256 (HMAC-SHA256 hex
// do corpo com o segredo do app, prefixado por "sha256=") em tempo constante.
func VerificarAssinatura(appSecret string, corpo []byte, cabecalho string) bool {
	if appSecret == "" {
		return false
	}
	const prefixo = "sha256="
	cabecalho = strings.TrimSpace(cabecalho)
	if len(cabecalho) != len(prefixo)+64 || !strings.EqualFold(cabecalho[:len(prefixo)], prefixo) {
		return false
	}
	recebido, err := hex.DecodeString(cabecalho[len(prefixo):])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(corpo)
	return hmac.Equal(recebido, mac.Sum(nil))
}

type payloadWebhook struct {
	Object string           `json:"object"`
	Entry  []entradaWebhook `json:"entry"`
}

type entradaWebhook struct {
	ID        string            `json:"id"`
	Time      json.RawMessage   `json:"time"`
	Messaging []mensagemDirecta `json:"messaging"`
	Changes   []mudancaWebhook  `json:"changes"`
}

type mensagemDirecta struct {
	Sender struct {
		ID string `json:"id"`
	} `json:"sender"`
	Recipient struct {
		ID string `json:"id"`
	} `json:"recipient"`
	Timestamp json.RawMessage `json:"timestamp"`
	Message   *struct {
		MID         string `json:"mid"`
		Text        string `json:"text"`
		IsEcho      bool   `json:"is_echo"`
		Attachments []any  `json:"attachments"`
	} `json:"message"`
}

type mudancaWebhook struct {
	Field string          `json:"field"`
	Value json.RawMessage `json:"value"`
}

type valorWhatsApp struct {
	Metadata struct {
		PhoneNumberID string `json:"phone_number_id"`
	} `json:"metadata"`
	Messages []struct {
		From      string `json:"from"`
		ID        string `json:"id"`
		Timestamp string `json:"timestamp"`
		Type      string `json:"type"`
		Text      *struct {
			Body string `json:"body"`
		} `json:"text"`
	} `json:"messages"`
	Statuses []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"statuses"`
}

// InterpretarPayload lê o corpo JSON de um webhook da Meta e devolve os eventos
// (mensagens de texto e eventos ignorados) com suas chaves de idempotência.
func InterpretarPayload(corpo []byte) ([]Evento, error) {
	var payload payloadWebhook
	if err := json.Unmarshal(corpo, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPayloadInvalido, err)
	}
	if payload.Object == "" && len(payload.Entry) == 0 {
		return nil, ErrPayloadInvalido
	}

	eventos := make([]Evento, 0)
	for _, entrada := range payload.Entry {
		switch payload.Object {
		case "page", "instagram":
			tipoCanal := TipoMessenger
			if payload.Object == "instagram" {
				tipoCanal = TipoInstagram
			}
			eventos = append(eventos, eventosDirectos(entrada, tipoCanal)...)
		case "whatsapp_business_account":
			eventos = append(eventos, eventosWhatsApp(entrada)...)
		default:
			eventos = append(eventos, eventoIgnoradoGenerico(entrada.ID, payload.Object, entrada.Changes)...)
		}
	}
	return eventos, nil
}

func eventosDirectos(entrada entradaWebhook, tipoCanal string) []Evento {
	eventos := make([]Evento, 0, len(entrada.Messaging))
	if len(entrada.Messaging) == 0 && len(entrada.Changes) == 0 {
		eventos = append(eventos, eventoIgnoradoGenerico(entrada.ID, "vazio", nil)...)
	}
	for _, m := range entrada.Messaging {
		canalExterno := strings.TrimSpace(m.Recipient.ID)
		if canalExterno == "" {
			canalExterno = entrada.ID
		}
		contato := strings.TrimSpace(m.Sender.ID)
		if m.Message == nil {
			// delivery, read, postback etc.: sem texto para responder.
			eventos = append(eventos, Evento{
				Chave:     chaveHash("event", entrada.ID, tipoCanal, contato, string(m.Timestamp)),
				Tipo:      EventoTipoIgnorado,
				CanalTipo: tipoCanal,
			})
			continue
		}
		chave := ""
		if mid := strings.TrimSpace(m.Message.MID); mid != "" {
			chave = "msg:" + mid
		} else {
			chave = chaveHash("msg", entrada.ID, contato, string(m.Timestamp), m.Message.Text)
		}
		texto := limitarTexto(m.Message.Text)
		if m.Message.IsEcho || texto == "" {
			eventos = append(eventos, Evento{
				Chave:          chave,
				Tipo:           EventoTipoIgnorado,
				CanalTipo:      tipoCanal,
				MensagemID:     m.Message.MID,
				ContatoExterno: contato,
			})
			continue
		}
		eventos = append(eventos, Evento{
			Chave:          chave,
			Tipo:           EventoTipoMensagem,
			CanalTipo:      tipoCanal,
			CanalExterno:   canalExterno,
			ContatoExterno: contato,
			Texto:          texto,
			MensagemID:     strings.TrimSpace(m.Message.MID),
		})
	}
	for _, mudanca := range entrada.Changes {
		eventos = append(eventos, eventoIgnoradoGenerico(entrada.ID, tipoCanal+":"+mudanca.Field, []mudancaWebhook{mudanca})...)
	}
	return eventos
}

func eventosWhatsApp(entrada entradaWebhook) []Evento {
	eventos := make([]Evento, 0)
	if len(entrada.Changes) == 0 {
		return append(eventos, eventoIgnoradoGenerico(entrada.ID, "whatsapp:vazio", nil)...)
	}
	for _, mudanca := range entrada.Changes {
		if mudanca.Field != "messages" {
			eventos = append(eventos, eventoIgnoradoGenerico(entrada.ID, "whatsapp:"+mudanca.Field, []mudancaWebhook{mudanca})...)
			continue
		}
		var valor valorWhatsApp
		if err := json.Unmarshal(mudanca.Value, &valor); err != nil {
			eventos = append(eventos, eventoIgnoradoGenerico(entrada.ID, "whatsapp:messages", []mudancaWebhook{mudanca})...)
			continue
		}
		for _, m := range valor.Messages {
			chave := ""
			if id := strings.TrimSpace(m.ID); id != "" {
				chave = "msg:" + id
			} else {
				chave = chaveHash("msg", entrada.ID, m.From, m.Timestamp, m.Type)
			}
			texto := ""
			if m.Type == "text" && m.Text != nil {
				texto = limitarTexto(m.Text.Body)
			}
			if texto == "" {
				eventos = append(eventos, Evento{
					Chave:          chave,
					Tipo:           EventoTipoIgnorado,
					CanalTipo:      TipoWhatsApp,
					MensagemID:     strings.TrimSpace(m.ID),
					ContatoExterno: strings.TrimSpace(m.From),
				})
				continue
			}
			eventos = append(eventos, Evento{
				Chave:          chave,
				Tipo:           EventoTipoMensagem,
				CanalTipo:      TipoWhatsApp,
				CanalExterno:   strings.TrimSpace(valor.Metadata.PhoneNumberID),
				ContatoExterno: strings.TrimSpace(m.From),
				Texto:          texto,
				MensagemID:     strings.TrimSpace(m.ID),
			})
		}
		for _, status := range valor.Statuses {
			eventos = append(eventos, Evento{
				Chave:     "status:" + strings.TrimSpace(status.ID) + ":" + strings.TrimSpace(status.Status),
				Tipo:      EventoTipoIgnorado,
				CanalTipo: TipoWhatsApp,
			})
		}
		if len(valor.Messages) == 0 && len(valor.Statuses) == 0 {
			eventos = append(eventos, eventoIgnoradoGenerico(entrada.ID, "whatsapp:messages", []mudancaWebhook{mudanca})...)
		}
	}
	return eventos
}

func eventoIgnoradoGenerico(entradaID, rotulo string, mudancas []mudancaWebhook) []Evento {
	partes := []string{entradaID, rotulo}
	for _, m := range mudancas {
		partes = append(partes, m.Field, string(m.Value))
	}
	return []Evento{{
		Chave: chaveHash("event", partes...),
		Tipo:  EventoTipoIgnorado,
	}}
}

func chaveHash(prefixo string, partes ...string) string {
	h := sha256.New()
	for _, parte := range partes {
		h.Write([]byte(parte))
		h.Write([]byte{0})
	}
	return prefixo + ":" + hex.EncodeToString(h.Sum(nil))[:32]
}

func limitarTexto(texto string) string {
	texto = strings.TrimSpace(texto)
	runas := []rune(texto)
	if len(runas) > LimiteTextoMensagem {
		texto = string(runas[:LimiteTextoMensagem])
	}
	return texto
}

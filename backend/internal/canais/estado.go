package canais

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ValidadeEstado é o prazo para concluir o retorno do OAuth da Meta.
const ValidadeEstado = 15 * time.Minute

// ErrEstadoInvalido indica state ausente, adulterado, expirado ou de outra origem.
var ErrEstadoInvalido = errors.New("canais: estado oauth invalido ou expirado")

// Estado assina e valida o parâmetro state do OAuth (HMAC-SHA256), sem tabela extra.
type Estado struct {
	chave    []byte
	validade time.Duration
}

type payloadEstado struct {
	UsuarioID string `json:"u"`
	AgenteID  string `json:"a"`
	ExpiraEm  int64  `json:"e"`
	Nonce     string `json:"n"`
}

// NovoEstado deriva uma chave própria de assinatura a partir do material da cifra.
func NovoEstado(materialChave []byte) *Estado {
	soma := sha256.Sum256(append(append([]byte{}, materialChave...), []byte(":meta-oauth-state")...))
	return &Estado{chave: soma[:], validade: ValidadeEstado}
}

// Gerar cria o state assinado para o usuário e agente.
func (e *Estado) Gerar(usuarioID, agenteID string, agora time.Time) (string, error) {
	nonce := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("canais: gerar nonce do state: %w", err)
	}
	payload, err := json.Marshal(payloadEstado{
		UsuarioID: usuarioID,
		AgenteID:  agenteID,
		ExpiraEm:  agora.Add(e.validade).Unix(),
		Nonce:     hex.EncodeToString(nonce),
	})
	if err != nil {
		return "", err
	}
	corpo := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, e.chave)
	mac.Write([]byte(corpo))
	assinatura := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return corpo + "." + assinatura, nil
}

// Validar confere a assinatura e o prazo e devolve usuário e agente do state.
func (e *Estado) Validar(state string, agora time.Time) (string, string, error) {
	partes := strings.Split(strings.TrimSpace(state), ".")
	if len(partes) != 2 || partes[0] == "" || partes[1] == "" {
		return "", "", ErrEstadoInvalido
	}
	recebida, err := base64.RawURLEncoding.DecodeString(partes[1])
	if err != nil {
		return "", "", ErrEstadoInvalido
	}
	mac := hmac.New(sha256.New, e.chave)
	mac.Write([]byte(partes[0]))
	if !hmac.Equal(recebida, mac.Sum(nil)) {
		return "", "", ErrEstadoInvalido
	}
	payload, err := base64.RawURLEncoding.DecodeString(partes[0])
	if err != nil {
		return "", "", ErrEstadoInvalido
	}
	var dados payloadEstado
	if err := json.Unmarshal(payload, &dados); err != nil {
		return "", "", ErrEstadoInvalido
	}
	if dados.UsuarioID == "" || dados.AgenteID == "" || agora.Unix() > dados.ExpiraEm {
		return "", "", ErrEstadoInvalido
	}
	return dados.UsuarioID, dados.AgenteID, nil
}

package canais

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Cifra cifra e decifra credenciais de canais com AES-256-GCM.
// A chave vem de TOKEN_ENCRYPTION_KEY (64 hex, base64 de 32 bytes ou 32 bytes crus).
type Cifra struct {
	aead cipher.AEAD
}

// NovaCifra interpreta a chave informada e prepara o AES-256-GCM.
func NovaCifra(chave string) (*Cifra, error) {
	material, err := interpretarChave(chave)
	if err != nil {
		return nil, err
	}
	bloco, err := aes.NewCipher(material)
	if err != nil {
		return nil, fmt.Errorf("canais: criar cifra: %w", err)
	}
	aead, err := cipher.NewGCM(bloco)
	if err != nil {
		return nil, fmt.Errorf("canais: criar gcm: %w", err)
	}
	return &Cifra{aead: aead}, nil
}

func interpretarChave(chave string) ([]byte, error) {
	chave = strings.TrimSpace(chave)
	if chave == "" {
		return nil, errors.New("canais: TOKEN_ENCRYPTION_KEY vazia")
	}
	if len(chave) == 64 {
		bytes, err := hex.DecodeString(chave)
		if err == nil && len(bytes) == 32 {
			return bytes, nil
		}
	}
	for _, codificacao := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if bytes, err := codificacao.DecodeString(chave); err == nil && len(bytes) == 32 {
			return bytes, nil
		}
	}
	if len(chave) == 32 {
		return []byte(chave), nil
	}
	return nil, errors.New("canais: TOKEN_ENCRYPTION_KEY invalida (use 64 caracteres hex, base64 de 32 bytes ou 32 bytes)")
}

// Cifrar devolve nonce||ciphertext (nonce aleatório de 12 bytes).
func (c *Cifra) Cifrar(texto []byte) ([]byte, error) {
	if c == nil || c.aead == nil {
		return nil, errors.New("canais: cifra nao configurada")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("canais: gerar nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, texto, nil), nil
}

// Decifrar abre um valor gerado por Cifrar.
func (c *Cifra) Decifrar(dados []byte) ([]byte, error) {
	if c == nil || c.aead == nil {
		return nil, errors.New("canais: cifra nao configurada")
	}
	tamanhoNonce := c.aead.NonceSize()
	if len(dados) < tamanhoNonce+c.aead.Overhead() {
		return nil, errors.New("canais: credenciais cifradas invalidas")
	}
	nonce, texto := dados[:tamanhoNonce], dados[tamanhoNonce:]
	aberto, err := c.aead.Open(nil, nonce, texto, nil)
	if err != nil {
		return nil, fmt.Errorf("canais: decifrar credenciais: %w", err)
	}
	return aberto, nil
}

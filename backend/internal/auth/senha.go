package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTempo    = 3
	argonMemoria  = 64 * 1024 // KiB
	argonThreads  = 2
	argonChaveLen = 32
	argonSaltLen  = 16
)

// HashSenha gera o hash argon2id da senha no formato PHC (autodescritivo).
func HashSenha(senha string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: gerar salt: %w", err)
	}
	hash := argon2.IDKey([]byte(senha), salt, argonTempo, argonMemoria, argonThreads, argonChaveLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoria, argonTempo, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(hash)), nil
}

// VerificarSenha compara a senha com o hash armazenado em tempo constante.
func VerificarSenha(hash, senha string) bool {
	partes := strings.Split(hash, "$")
	if len(partes) != 6 || partes[0] != "" || partes[1] != "argon2id" {
		return false
	}

	var versao int
	if _, err := fmt.Sscanf(partes[2], "v=%d", &versao); err != nil || versao != argon2.Version {
		return false
	}
	var memoria, tempo, threads uint32
	if _, err := fmt.Sscanf(partes[3], "m=%d,t=%d,p=%d", &memoria, &tempo, &threads); err != nil {
		return false
	}
	if memoria == 0 || tempo == 0 || threads == 0 {
		return false
	}

	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(partes[4])
	if err != nil || len(salt) == 0 {
		return false
	}
	esperado, err := b64.DecodeString(partes[5])
	if err != nil || len(esperado) == 0 {
		return false
	}

	obtido := argon2.IDKey([]byte(senha), salt, tempo, memoria, uint8(threads), uint32(len(esperado)))
	return subtle.ConstantTimeCompare(esperado, obtido) == 1
}

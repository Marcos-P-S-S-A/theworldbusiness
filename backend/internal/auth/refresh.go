package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// GerarRefreshToken cria o token opaco entregue ao cliente e o hash a persistir.
func GerarRefreshToken() (token string, hash string, err error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(bytes)
	return token, HashToken(token), nil
}

// HashToken devolve o SHA-256 hexadecimal do token opaco.
func HashToken(token string) string {
	soma := sha256.Sum256([]byte(token))
	return hex.EncodeToString(soma[:])
}

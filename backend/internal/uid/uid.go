// Package uid gera identificadores UUID versão 4 sem dependências externas.
package uid

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// Novo devolve um UUID v4 aleatório no formato textual.
func Novo() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("uid: falha ao gerar aleatoriedade: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // versão 4
	b[8] = (b[8] & 0x3f) | 0x80 // variante RFC 4122

	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

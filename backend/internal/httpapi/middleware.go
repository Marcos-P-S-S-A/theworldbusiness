package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/apperr"
)

type chaveContexto string

const (
	chaveUsuario   chaveContexto = "usuario"
	chaveRequestID chaveContexto = "request_id"
)

const timeSegundos = 2 * time.Second

type gravadorResposta struct {
	http.ResponseWriter
	status int
}

func (g *gravadorResposta) WriteHeader(status int) {
	g.status = status
	g.ResponseWriter.WriteHeader(status)
}

func idDaRequisicao(r *http.Request) string {
	if id, ok := r.Context().Value(chaveRequestID).(string); ok {
		return id
	}
	return ""
}

func novoIDRequisicao() string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

// comLogging atribui request id, cabeçalhos de segurança e registra cada requisição.
func (s *servidor) comLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		id := novoIDRequisicao()
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		ctx := context.WithValue(r.Context(), chaveRequestID, id)
		gravador := &gravadorResposta{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(gravador, r.WithContext(ctx))

		s.logger.Info("http",
			"request_id", id,
			"method", r.Method,
			"path", r.URL.Path,
			"status", gravador.status,
			"duration_ms", time.Since(inicio).Milliseconds(),
		)
	})
}

// comRecuperacao converte pânicos em resposta 500 sem derrubar o servidor.
func (s *servidor) comRecuperacao(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				s.logger.Error("panico recuperado",
					"request_id", idDaRequisicao(r),
					"panic", p,
					"stack", string(debug.Stack()),
				)
				writeJSON(w, http.StatusInternalServerError, map[string]any{
					"erro": apperr.Novo(http.StatusInternalServerError, "erro_interno", "Erro interno do servidor."),
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// comCORS libera o app web (FRONTEND_URL), responde aos preflights e libera
// o widget do site (script e API pública por chave) para qualquer origem.
func (s *servidor) comCORS(next http.Handler) http.Handler {
	origemApp := strings.TrimRight(strings.TrimSpace(s.deps.FrontendURL), "/")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origem := strings.TrimSpace(r.Header.Get("Origin"))
		publicoWidget := r.URL.Path == "/widget.js" || strings.HasPrefix(r.URL.Path, "/v1/widget/")
		if publicoWidget {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			// Authorization entra na lista porque o app web envia o Bearer da sessão
			// também nas chamadas públicas do widget (área do cliente).
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
		} else {
			if origem != "" && origemApp != "" && origem == origemApp {
				w.Header().Set("Access-Control-Allow-Origin", origem)
				w.Header().Set("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

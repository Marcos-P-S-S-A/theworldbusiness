// Comando api: servidor HTTP do backend do TheWorldBusiness.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agendamento"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/auth"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/canais"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/catalogo"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/config"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/conversa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/httpapi"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/llm"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/meta"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/motor"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/pagamento"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	segredo, err := segredoJWT(cfg.JWTSecret, cfg.Env, logger)
	if err != nil {
		logger.Error("configuracao invalida", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("falha ao configurar o pool do postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	pingCtx, cancelarPing := context.WithTimeout(ctx, 10*time.Second)
	if err := pool.Ping(pingCtx); err != nil {
		cancelarPing()
		logger.Error("postgres indisponivel", "err", err)
		os.Exit(1)
	}
	cancelarPing()

	st := store.Novo(pool)

	authSvc, err := auth.Novo(st.Auth(), auth.Opcoes{Secret: segredo})
	if err != nil {
		logger.Error("falha ao criar servico de autenticacao", "err", err)
		os.Exit(1)
	}
	empresaSvc := empresa.Novo(st.Empresas())

	// Pagamento: Efí Pay (PIX e cartão recorrente). O webhook leva o token secreto
	// (EFIPAY_WEBHOOK_TOKEN) na URL para autenticar as notificações recebidas.
	webhookEfi := ""
	if cfg.APIPublicURL != "" && cfg.EfiWebhookToken != "" {
		webhookEfi = cfg.APIPublicURL + "/webhooks/efipay?token=" + url.QueryEscape(cfg.EfiWebhookToken)
	}
	gatewayEfi, err := pagamento.NovoEfi(pagamento.OpcoesEfi{
		ClientID:     cfg.EfiClientID,
		ClientSecret: cfg.EfiClientSecret,
		Ambiente:     cfg.EfiAmbiente,
		CertPEM:      cfg.EfiCertPEM,
		KeyPEM:       cfg.EfiKeyPEM,
		PixChave:     cfg.EfiPixChave,
		WebhookURL:   webhookEfi,
	})
	if err != nil {
		logger.Error("falha ao configurar gateway Efí Pay", "err", err)
		os.Exit(1)
	}
	if !gatewayEfi.Configurado() {
		logger.Warn("pagamento Efí Pay não configurado (EFIPAY_CLIENT_ID/EFIPAY_CLIENT_SECRET); contratação e webhook respondem 503")
	} else {
		if strings.EqualFold(cfg.EfiAmbiente, "producao") && (cfg.EfiCertPEM == "" || cfg.EfiKeyPEM == "") {
			logger.Warn("EFIPAY_AMBIENTE=producao sem certificado mTLS (EFIPAY_CERT_PEM/EFIPAY_KEY_PEM); a Efí deve recusar as chamadas")
		}
		if cfg.EfiWebhookToken == "" {
			logger.Warn("EFIPAY_WEBHOOK_TOKEN não definido; o webhook /webhooks/efipay vai recusar notificações")
		}
		if cfg.EfiPixChave == "" {
			logger.Warn("EFIPAY_PIX_CHAVE não definida; as cobranças PIX serão criadas sem chave")
		}
	}
	var agenteSvc *agente.Service
	assinaturaSvc := assinatura.Novo(assinatura.Dependencias{
		Repo:       st.Assinaturas(),
		Pagamentos: st.Assinaturas(),
		Eventos:    st.Webhooks(),
		Gateway:    gatewayEfi,
		ObterAgente: func(ctx context.Context, usuarioID, agenteID string) (*assinatura.AgenteResumo, error) {
			a, err := agenteSvc.Obter(ctx, usuarioID, agenteID)
			if err != nil {
				return nil, err
			}
			return &assinatura.AgenteResumo{ID: a.ID, Status: a.Status}, nil
		},
		ObterAgentePorID: func(ctx context.Context, agenteID string) (*assinatura.AgenteResumo, error) {
			a, err := agenteSvc.ObterPorID(ctx, agenteID)
			if err != nil {
				return nil, err
			}
			return &assinatura.AgenteResumo{ID: a.ID, Status: a.Status}, nil
		},
		DefinirStatusAgente: func(ctx context.Context, agenteID, status string) error {
			return agenteSvc.DefinirStatus(ctx, agenteID, status)
		},
		WebhookToken: cfg.EfiWebhookToken,
		Logger:       logger,
	})
	agenteSvc = agente.Novo(st.Agentes(), empresaSvc, assinaturaSvc)
	catalogoSvc := catalogo.Novo(st.Catalogo(), agenteSvc)

	// Motor: LLM local via Ollama quando OLLAMA_MODEL está definido; senão (ou em falha) determinístico.
	var respondedor motor.Respondedor = motor.Deterministico{}
	if cfg.OllamaModel != "" {
		clienteLLM := llm.Novo(cfg.OllamaURL, cfg.OllamaModel)
		respondedor = motor.NovoLLM(clienteLLM, logger)
		logger.Info("motor com LLM local via Ollama", "url", cfg.OllamaURL, "modelo", cfg.OllamaModel)
		verificarModeloLLM(ctx, clienteLLM, logger)
	} else {
		logger.Info("motor deterministico (OLLAMA_MODEL nao definido)")
	}
	motorSvc := motor.Novo(agenteSvc, catalogoSvc, respondedor)

	// Canais: OAuth/webhook Meta e widget do site. TOKEN_ENCRYPTION_KEY cifra as
	// credenciais dos canais; em produção é obrigatória, em desenvolvimento cai na
	// chave fixa de desenvolvimento (api e worker precisam decifrar os mesmos dados).
	chaveCifra := cfg.TokenEncryptionKey
	if chaveCifra == "" {
		if cfg.Env == "production" {
			logger.Error("TOKEN_ENCRYPTION_KEY é obrigatório em produção")
			os.Exit(1)
		}
		chaveCifra = config.ChaveCifraDesenvolvimento
		logger.Warn("TOKEN_ENCRYPTION_KEY não definido; usando chave de desenvolvimento (não use em produção)")
	}
	metaCliente := meta.Novo(meta.Opcoes{
		AppID:     cfg.MetaAppID,
		AppSecret: cfg.MetaAppSecret,
		Versao:    cfg.MetaGraphVersion,
		GraphURL:  cfg.MetaGraphURL,
		OAuthURL:  cfg.MetaOAuthURL,
	})
	if !metaCliente.Configurado() {
		logger.Warn("integração Meta não configurada (META_APP_ID/META_APP_SECRET); canais Meta respondem 503 até configurar")
	} else if cfg.MetaWebhookVerifyToken == "" {
		logger.Warn("META_WEBHOOK_VERIFY_TOKEN não definido; a verificação do webhook da Meta vai recusar")
	}
	conversaSvc := conversa.Novo(st.Conversas())
	canaisSvc, err := canais.Novo(canais.Dependencias{
		Repo:               st.Canais(),
		Eventos:            st.Webhooks(),
		Agentes:            agenteSvc,
		Assinaturas:        assinaturaSvc,
		Conversas:          conversaSvc,
		Motor:              motorSvc,
		Meta:               metaCliente,
		ChaveCifra:         chaveCifra,
		RedirectURI:        cfg.APIPublicURL + "/v1/canais/meta/callback",
		WebhookVerifyToken: cfg.MetaWebhookVerifyToken,
		Logger:             logger,
	})
	if err != nil {
		logger.Error("falha ao criar servico de canais", "err", err)
		os.Exit(1)
	}
	agendamentoSvc := agendamento.Novo(agendamento.Dependencias{
		Widgets:  canaisSvc,
		Empresas: empresaSvc,
		Catalogo: catalogoSvc,
		Repo:     st.Agendamentos(),
		Logger:   logger,
	})

	handler := httpapi.NewRouter(httpapi.Deps{
		Logger:      logger,
		Ready:       st.Ping,
		Auth:        authSvc,
		Empresa:     empresaSvc,
		Agente:      agenteSvc,
		Catalogo:    catalogoSvc,
		Assinatura:  assinaturaSvc,
		Motor:       motorSvc,
		Canais:      canaisSvc,
		Agendamento: agendamentoSvc,
		FrontendURL: cfg.FrontendURL,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("api ouvindo", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("falha no servidor http", "err", err)
			stop()
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancelar := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelar()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("falha no shutdown", "err", err)
		os.Exit(1)
	}
	logger.Info("api encerrada")
}

// verificarModeloLLM só registra aviso no arranque se o Ollama ou o modelo não estiverem
// acessíveis; a API continua no ar com o fallback determinístico do motor.
func verificarModeloLLM(ctx context.Context, cliente *llm.Client, logger *slog.Logger) {
	ctxVerif, cancelar := context.WithTimeout(ctx, 5*time.Second)
	defer cancelar()
	ok, err := cliente.PossuiModelo(ctxVerif)
	if err != nil {
		logger.Warn("Ollama indisponivel no arranque; o motor usara o fallback deterministico ate o LLM responder",
			"url", cliente.URL(), "modelo", cliente.Modelo(), "err", err)
		return
	}
	if !ok {
		logger.Warn("modelo nao encontrado no Ollama; instale com \"ollama pull <modelo>\" (enquanto isso vale o fallback deterministico)",
			"modelo", cliente.Modelo())
	}
}

// segredoJWT usa JWT_SECRET; em desenvolvimento aceita um segredo aleatório temporário.
func segredoJWT(configurado, env string, logger *slog.Logger) (string, error) {
	if configurado != "" {
		return configurado, nil
	}
	if env == "production" {
		return "", errors.New("JWT_SECRET é obrigatório em produção")
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	logger.Warn("JWT_SECRET não definido; usando segredo aleatório temporário (sessões expiram ao reiniciar)")
	return hex.EncodeToString(bytes), nil
}

// Comando worker: jobs assíncronos do TheWorldBusiness.
//
// Nesta etapa (4.1.1-6) o worker executa a manutenção da cobrança recorrente a cada
// 10 minutos: expira assinaturas vencidas (suspende o agente publicado pelo gating)
// e gera a próxima cobrança PIX das assinaturas que vencem em até 3 dias.
package main

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/agente"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/assinatura"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/config"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/empresa"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/pagamento"
	"github.com/Marcos-P-S-S-A/theworldbusiness/backend/internal/store"
)

const intervaloManutencao = 10 * time.Minute

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("worker: falha ao configurar o pool do postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	pingCtx, cancelarPing := context.WithTimeout(ctx, 10*time.Second)
	if err := pool.Ping(pingCtx); err != nil {
		cancelarPing()
		logger.Error("worker: postgres indisponivel", "err", err)
		os.Exit(1)
	}
	cancelarPing()

	st := store.Novo(pool)
	empresaSvc := empresa.Novo(st.Empresas())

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
		logger.Error("worker: falha ao configurar gateway Efí Pay", "err", err)
		os.Exit(1)
	}
	if !gatewayEfi.Configurado() {
		logger.Warn("worker: pagamento Efí Pay não configurado; apenas expiração de assinaturas vencidas será executada")
	} else if strings.EqualFold(cfg.EfiAmbiente, "producao") && (cfg.EfiCertPEM == "" || cfg.EfiKeyPEM == "") {
		logger.Warn("worker: EFIPAY_AMBIENTE=producao sem certificado mTLS (EFIPAY_CERT_PEM/EFIPAY_KEY_PEM)")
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

	executar := func() {
		relatorio, err := assinaturaSvc.Manutencao(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logger.Error("worker: manutencao de assinaturas falhou", "err", err)
			return
		}
		if relatorio.Expiradas > 0 || relatorio.RenovacoesCriadas > 0 {
			logger.Info("worker: manutencao de assinaturas",
				"expiradas", relatorio.Expiradas, "renovacoes_criadas", relatorio.RenovacoesCriadas)
		} else {
			logger.Debug("worker: manutencao de assinaturas sem pendencias")
		}
	}

	executar()
	logger.Info("worker iniciado", "intervalo_manutencao", intervaloManutencao.String())
	ticker := time.NewTicker(intervaloManutencao)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			logger.Info("worker encerrado")
			return
		case <-ticker.C:
			executar()
		}
	}
}

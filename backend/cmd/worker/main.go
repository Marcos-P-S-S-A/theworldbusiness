// Comando worker: jobs assíncronos do TheWorldBusiness.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("worker iniciado")
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("worker encerrado")
			return
		case <-ticker.C:
			// TODO: processar jobs (envio de mensagens, cobrança recorrente, retentativas).
			logger.Debug("worker ocioso")
		}
	}
}

package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	// OpenWrtにはzoneinfoが無いため、タイムゾーンDBをバイナリへ埋め込む
	_ "time/tzdata"

	pkglogger "github.com/tokane888/router-manager-go/pkg/logger"
	"github.com/tokane888/router-manager-go/services/api/internal/config"
	"github.com/tokane888/router-manager-go/services/api/internal/handler"
	"github.com/tokane888/router-manager-go/services/api/internal/infrastructure/dnsmasq"
	"github.com/tokane888/router-manager-go/services/api/internal/infrastructure/reservation"
	"github.com/tokane888/router-manager-go/services/api/internal/usecase"
)

// アプリのversion。デフォルトは開発版。cloud上ではbuild時に-ldflagsフラグ経由でバージョンを埋め込む
var version = "dev"

const shutdownTimeout = 10 * time.Second

func main() {
	cfg, err := config.NewConfig(version)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	logger := pkglogger.NewLogger(cfg.Logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	blocker := usecase.NewDomainBlocker(
		dnsmasq.NewBlocklist(cfg.Dnsmasq),
		dnsmasq.NewRestarter(cfg.Dnsmasq, logger),
		logger,
	)
	sshReservation := usecase.NewSSHReservation(cfg.SSHReservation, reservation.NewFileStore(cfg.Reservation))

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           handler.New(blocker, sshReservation, logger),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("API server starting", slog.Int("port", cfg.Port))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("failed to start API server", slog.Any("error", err))
			stop()
			os.Exit(1) //nolint:gocritic // stop()で明示的に後始末済み
		}
	case <-ctx.Done():
		logger.Info("shutting down API server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("failed to shutdown API server", slog.Any("error", err))
		}
	}
}

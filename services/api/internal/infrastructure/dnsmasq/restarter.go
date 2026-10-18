package dnsmasq

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"time"
)

// Restarter dnsmasqを再起動し、ブロックリストの変更を反映する
type Restarter struct {
	initScript string
	dryRun     bool
	timeout    time.Duration
	logger     *slog.Logger
}

// NewRestarter creates a new Restarter
func NewRestarter(cfg Config, logger *slog.Logger) *Restarter {
	return &Restarter{
		initScript: cfg.InitScript,
		dryRun:     cfg.DryRun,
		timeout:    cfg.RestartTimeout,
		logger:     logger,
	}
}

// Restart dnsmasqを再起動する
func (r *Restarter) Restart(ctx context.Context) error {
	if r.dryRun {
		r.logger.Info("dry run: skip dnsmasq restart", slog.String("initScript", r.initScript))
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, r.initScript, "restart") //nolint:gosec // G204: initScriptは設定値で外部入力ではない
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to restart dnsmasq: %s: %w", string(output), err)
	}
	return nil
}

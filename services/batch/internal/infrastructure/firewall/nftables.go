package firewall

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// NFTablesManager implements the FirewallManager interface for nftables
// ブロック対象IPはnftablesのsetで管理し、setの要素の追加/削除でブロック/解除する
// fw4(OpenWrtのファイアウォール)のテーブルとは独立したテーブルを使用するため、fw4のreloadでブロックが解除されない

// NFTablesManagerConfig contains nftables management configuration
type NFTablesManagerConfig struct {
	DryRun         bool
	CommandTimeout time.Duration
	Family         string // nftables address family (ip or inet)
	Table          string // nftables table name
	Chain          string // nftables chain name (forward hook)
	Set            string // nftables set name of blocked IPv4 addresses
}

// commandRunner executes nft command. stdin is passed to the command if not empty
type commandRunner func(ctx context.Context, args []string, stdin string) ([]byte, error)

type NFTablesManager struct {
	logger    *slog.Logger
	dryRun    bool          // For development environments
	timeout   time.Duration // nft command timeout
	family    string        // nftables address family
	tableName string        // nftables table name
	chainName string        // nftables chain name
	setName   string        // nftables set name
	run       commandRunner

	setupMu sync.Mutex
	isSetup bool
}

// NewNFTablesManager creates a new nftables manager implementation
func NewNFTablesManager(cfg NFTablesManagerConfig, logger *slog.Logger) *NFTablesManager {
	return &NFTablesManager{
		logger:    logger,
		dryRun:    cfg.DryRun,
		timeout:   cfg.CommandTimeout,
		family:    cfg.Family,
		tableName: cfg.Table,
		chainName: cfg.Chain,
		setName:   cfg.Set,
		run:       runNFT,
	}
}

// AddBlockRule adds the specified IP to the blocked IP set
func (n *NFTablesManager) AddBlockRule(ctx context.Context, ip string) error {
	if err := validateIPv4(ip); err != nil {
		return err
	}
	if n.dryRun {
		n.logger.Info("DRY RUN: Would add IP to nftables set", slog.String("ip", ip))
		return nil
	}

	if err := n.ensureSetup(ctx); err != nil {
		return err
	}

	// 登録済みの要素を追加してもエラーにならない
	if _, err := n.execute(ctx, n.elementArgs("add", ip), ""); err != nil {
		return fmt.Errorf("failed to add IP %s to nftables set: %w", ip, err)
	}

	n.logger.Info("Added IP to nftables set", slog.String("ip", ip))
	return nil
}

// RemoveBlockRule removes the specified IP from the blocked IP set
func (n *NFTablesManager) RemoveBlockRule(ctx context.Context, ip string) error {
	if err := validateIPv4(ip); err != nil {
		return err
	}
	if n.dryRun {
		n.logger.Info("DRY RUN: Would remove IP from nftables set", slog.String("ip", ip))
		return nil
	}

	if err := n.ensureSetup(ctx); err != nil {
		return err
	}

	// destroyは存在しない要素を指定してもエラーにならない(deleteはエラーになる)
	if _, err := n.execute(ctx, n.elementArgs("destroy", ip), ""); err != nil {
		return fmt.Errorf("failed to remove IP %s from nftables set: %w", ip, err)
	}

	n.logger.Info("Removed IP from nftables set", slog.String("ip", ip))
	return nil
}

func (n *NFTablesManager) elementArgs(command, ip string) []string {
	return []string{command, "element", n.family, n.tableName, n.setName, "{", ip, "}"}
}

// ensureSetup creates the table, set and drop rule if the table does not exist.
// The table is created only once per process.
func (n *NFTablesManager) ensureSetup(ctx context.Context) error {
	n.setupMu.Lock()
	defer n.setupMu.Unlock()

	if n.isSetup {
		return nil
	}

	if _, err := n.execute(ctx, []string{"list", "table", n.family, n.tableName}, ""); err == nil {
		n.isSetup = true
		return nil
	}

	// テーブル・set・ルールを1トランザクションで作成する
	n.logger.Info("Creating nftables table for blocking",
		slog.String("family", n.family),
		slog.String("table", n.tableName))
	if _, err := n.execute(ctx, []string{"-f", "-"}, n.setupScript()); err != nil {
		return fmt.Errorf("failed to create nftables table %s %s: %w", n.family, n.tableName, err)
	}

	n.isSetup = true
	return nil
}

func (n *NFTablesManager) setupScript() string {
	return fmt.Sprintf(`table %s %s {
	set %s {
		type ipv4_addr
	}
	chain %s {
		type filter hook forward priority filter; policy accept;
		ip daddr @%s counter drop
	}
}
`, n.family, n.tableName, n.setName, n.chainName, n.setName)
}

// execute executes nft command with timeout
func (n *NFTablesManager) execute(ctx context.Context, args []string, stdin string) ([]byte, error) {
	n.logger.Debug("Executing nft command", slog.Any("args", args))

	ctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()

	output, err := n.run(ctx, args, stdin)
	if err != nil {
		n.logger.Debug("nft command failed",
			slog.Any("args", args),
			slog.String("output", string(output)),
			slog.Any("error", err))
		return output, fmt.Errorf("nft command failed: %s: %w", strings.TrimSpace(string(output)), err)
	}
	return output, nil
}

func runNFT(ctx context.Context, args []string, stdin string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "nft", args...) //nolint:gosec // G204: args are internally generated (config values and validated IPs), not external input
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	return cmd.CombinedOutput()
}

// validateIPv4 nftのsetはipv4_addr型のため、IPv4アドレスのみ受け付ける
func validateIPv4(ip string) error {
	parsed := net.ParseIP(ip)
	if parsed == nil || parsed.To4() == nil || strings.Contains(ip, ":") {
		return fmt.Errorf("invalid IPv4 address: %q", ip)
	}
	return nil
}

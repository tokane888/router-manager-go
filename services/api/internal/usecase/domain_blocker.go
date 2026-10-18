package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
)

// ErrInvalidDomain ドメイン名の形式が不正
var ErrInvalidDomain = errors.New("invalid domain")

// Blocklist dnsmasqのブロックリスト
type Blocklist interface {
	// Add ドメインを追記する。既に記載済みの場合はfalseを返す
	Add(domain string) (bool, error)
}

// DnsmasqRestarter dnsmasqを再起動して設定を反映する
type DnsmasqRestarter interface {
	Restart(ctx context.Context) error
}

// DomainBlocker dnsmasqによる名前解決ブロックを行う
type DomainBlocker struct {
	blocklist Blocklist
	restarter DnsmasqRestarter
	logger    *slog.Logger
}

// NewDomainBlocker creates a new DomainBlocker
func NewDomainBlocker(blocklist Blocklist, restarter DnsmasqRestarter, logger *slog.Logger) *DomainBlocker {
	return &DomainBlocker{
		blocklist: blocklist,
		restarter: restarter,
		logger:    logger,
	}
}

// ラベルは英数字・ハイフン・アンダースコアで構成され、先頭末尾はハイフン不可
var domainLabelPattern = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?$`)

// normalizeDomain ドメイン名を小文字に正規化し、形式を検証する
// dnsmasqの設定ファイルへそのまま書き込むため、改行や'/'等が含まれないことを保証する
func normalizeDomain(domain string) (string, error) {
	d := strings.TrimSuffix(strings.ToLower(domain), ".")
	if d == "" || len(d) > 253 {
		return "", fmt.Errorf("%w: %q", ErrInvalidDomain, domain)
	}
	for label := range strings.SplitSeq(d, ".") {
		if !domainLabelPattern.MatchString(label) {
			return "", fmt.Errorf("%w: %q", ErrInvalidDomain, domain)
		}
	}
	return d, nil
}

// BlockDomain ドメインをブロックリストへ追加し、dnsmasqへ反映する
// 正規化後のドメイン名を返す
func (u *DomainBlocker) BlockDomain(ctx context.Context, domain string) (string, error) {
	d, err := normalizeDomain(domain)
	if err != nil {
		return "", err
	}

	added, err := u.blocklist.Add(d)
	if err != nil {
		return "", fmt.Errorf("failed to add %s to blocklist: %w", d, err)
	}
	if !added {
		u.logger.Info("domain is already blocked", slog.String("domain", d))
		return d, nil
	}
	u.logger.Info("added domain to blocklist", slog.String("domain", d))

	if err := u.restarter.Restart(ctx); err != nil {
		return "", err
	}
	return d, nil
}

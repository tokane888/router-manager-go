package dnsmasq

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Config dnsmasq関連の設定
type Config struct {
	// BlocklistFile ブロック対象ドメインを`address=/<domain>/`形式で記載するファイル
	// adblockのブロックリストとは独立させ、/etc/dnsmasq.confのconf-fileから読み込ませる
	BlocklistFile string
	// InitScript dnsmasqのprocd initスクリプト
	InitScript string
	// DryRun trueの場合dnsmasqの再起動を行わない(ローカル開発用)
	DryRun bool
	// RestartTimeout dnsmasq再起動コマンドのタイムアウト
	RestartTimeout time.Duration
}

// Blocklist dnsmasqのブロックリストファイルを管理
type Blocklist struct {
	mu   sync.Mutex
	path string
}

// NewBlocklist creates a new Blocklist
func NewBlocklist(cfg Config) *Blocklist {
	return &Blocklist{path: cfg.BlocklistFile}
}

// Add ドメインをブロックリストへ追記する。既に記載済みの場合はfalseを返す
func (b *Blocklist) Add(domain string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	entry := entryOf(domain)
	exists, err := b.contains(entry)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	if err = b.append(entry); err != nil {
		return false, err
	}
	return true, nil
}

func (b *Blocklist) append(entry string) error {
	if err := os.MkdirAll(filepath.Dir(b.path), 0o755); err != nil { //nolint:gosec // G301: dnsmasqユーザーから読める必要がある
		return fmt.Errorf("failed to create directory for %s: %w", b.path, err)
	}
	f, err := os.OpenFile(b.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // G302: dnsmasqユーザーから読める必要がある
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", b.path, err)
	}
	if _, err = f.WriteString(entry + "\n"); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to write %s: %w", b.path, err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("failed to close %s: %w", b.path, err)
	}
	return nil
}

func (b *Blocklist) contains(entry string) (bool, error) {
	f, err := os.Open(b.path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to open %s: %w", b.path, err)
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if scanner.Text() == entry {
			return true, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("failed to read %s: %w", b.path, err)
	}
	return false, nil
}

// entryOf ドメインを名前解決ブロックするdnsmasqの設定行を返す
func entryOf(domain string) string {
	return "address=/" + domain + "/"
}

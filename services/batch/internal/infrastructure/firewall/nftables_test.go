package firewall

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeNFT nftコマンドの呼び出しを記録し、"list table"の結果を制御する
type fakeNFT struct {
	tableExists bool
	failCommand string // 指定したコマンド(先頭の引数)の場合エラーを返す
	calls       []string
	stdinLog    []string
}

func (f *fakeNFT) run(_ context.Context, args []string, stdin string) ([]byte, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	if stdin != "" {
		f.stdinLog = append(f.stdinLog, stdin)
	}
	if args[0] == "list" && !f.tableExists {
		return []byte("Error: No such file or directory"), errors.New("exit status 1")
	}
	if args[0] == f.failCommand {
		return []byte("Error: failed"), errors.New("exit status 1")
	}
	if args[0] == "-f" {
		f.tableExists = true
	}
	return nil, nil
}

func newTestManager(dryRun bool, fake *fakeNFT) *NFTablesManager {
	m := NewNFTablesManager(NFTablesManagerConfig{
		DryRun:         dryRun,
		CommandTimeout: time.Second,
		Family:         "inet",
		Table:          "router_manager",
		Chain:          "forward",
		Set:            "blocked_ipv4",
	}, slog.New(slog.DiscardHandler))
	m.run = fake.run
	return m
}

func TestNFTablesManager_AddBlockRule(t *testing.T) {
	tests := []struct {
		name        string
		dryRun      bool
		tableExists bool
		failCommand string
		ip          string
		wantErr     bool
		wantCalls   []string
		wantSetup   bool
	}{
		{
			name:        "テーブルが存在する場合はsetへ要素を追加",
			tableExists: true,
			ip:          "192.0.2.1",
			wantCalls: []string{
				"list table inet router_manager",
				"add element inet router_manager blocked_ipv4 { 192.0.2.1 }",
			},
		},
		{
			name:        "テーブルが存在しない場合は作成してから追加",
			tableExists: false,
			ip:          "192.0.2.1",
			wantCalls: []string{
				"list table inet router_manager",
				"-f -",
				"add element inet router_manager blocked_ipv4 { 192.0.2.1 }",
			},
			wantSetup: true,
		},
		{
			name:      "dry runではnftを実行しない",
			dryRun:    true,
			ip:        "192.0.2.1",
			wantCalls: nil,
		},
		{
			name:      "IPv6アドレスはエラー",
			ip:        "2001:db8::1",
			wantErr:   true,
			wantCalls: nil,
		},
		{
			name:      "不正なIPアドレスはエラー",
			ip:        "192.0.2.1 } ; flush ruleset",
			wantErr:   true,
			wantCalls: nil,
		},
		{
			name:        "テーブル作成失敗",
			tableExists: false,
			failCommand: "-f",
			ip:          "192.0.2.1",
			wantErr:     true,
			wantCalls:   []string{"list table inet router_manager", "-f -"},
		},
		{
			name:        "要素追加失敗",
			tableExists: true,
			failCommand: "add",
			ip:          "192.0.2.1",
			wantErr:     true,
			wantCalls: []string{
				"list table inet router_manager",
				"add element inet router_manager blocked_ipv4 { 192.0.2.1 }",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeNFT{tableExists: tt.tableExists, failCommand: tt.failCommand}
			m := newTestManager(tt.dryRun, fake)

			err := m.AddBlockRule(context.Background(), tt.ip)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantCalls, fake.calls)
			if tt.wantSetup {
				require.Len(t, fake.stdinLog, 1)
				assert.Contains(t, fake.stdinLog[0], "table inet router_manager {")
				assert.Contains(t, fake.stdinLog[0], "set blocked_ipv4 {")
				assert.Contains(t, fake.stdinLog[0], "type filter hook forward priority filter; policy accept;")
				assert.Contains(t, fake.stdinLog[0], "ip daddr @blocked_ipv4 counter drop")
			}
		})
	}
}

func TestNFTablesManager_RemoveBlockRule(t *testing.T) {
	tests := []struct {
		name        string
		dryRun      bool
		failCommand string
		ip          string
		wantErr     bool
		wantCalls   []string
	}{
		{
			name: "setから要素を削除",
			ip:   "192.0.2.1",
			wantCalls: []string{
				"list table inet router_manager",
				"destroy element inet router_manager blocked_ipv4 { 192.0.2.1 }",
			},
		},
		{
			name:      "dry runではnftを実行しない",
			dryRun:    true,
			ip:        "192.0.2.1",
			wantCalls: nil,
		},
		{
			name:      "不正なIPアドレスはエラー",
			ip:        "invalid",
			wantErr:   true,
			wantCalls: nil,
		},
		{
			name:        "要素削除失敗",
			failCommand: "destroy",
			ip:          "192.0.2.1",
			wantErr:     true,
			wantCalls: []string{
				"list table inet router_manager",
				"destroy element inet router_manager blocked_ipv4 { 192.0.2.1 }",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeNFT{tableExists: true, failCommand: tt.failCommand}
			m := newTestManager(tt.dryRun, fake)

			err := m.RemoveBlockRule(context.Background(), tt.ip)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantCalls, fake.calls)
		})
	}
}

// テーブルの存在確認はプロセス内で1回のみ行うこと
func TestNFTablesManager_ensureSetupOnce(t *testing.T) {
	fake := &fakeNFT{tableExists: false}
	m := newTestManager(false, fake)

	require.NoError(t, m.AddBlockRule(context.Background(), "192.0.2.1"))
	require.NoError(t, m.AddBlockRule(context.Background(), "192.0.2.2"))
	require.NoError(t, m.RemoveBlockRule(context.Background(), "192.0.2.1"))

	assert.Equal(t, []string{
		"list table inet router_manager",
		"-f -",
		"add element inet router_manager blocked_ipv4 { 192.0.2.1 }",
		"add element inet router_manager blocked_ipv4 { 192.0.2.2 }",
		"destroy element inet router_manager blocked_ipv4 { 192.0.2.1 }",
	}, fake.calls)
}

func Test_validateIPv4(t *testing.T) {
	tests := []struct {
		name    string
		ip      string
		wantErr bool
	}{
		{name: "IPv4", ip: "192.0.2.1"},
		{name: "IPv6", ip: "2001:db8::1", wantErr: true},
		{name: "IPv4-mapped IPv6", ip: "::ffff:192.0.2.1", wantErr: true},
		{name: "空文字", ip: "", wantErr: true},
		{name: "ホスト名", ip: "example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateIPv4(tt.ip)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

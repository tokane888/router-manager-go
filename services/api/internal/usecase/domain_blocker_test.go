package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// --- mock implementations ---

type mockBlocklist struct {
	added  []string
	exists bool
	err    error
}

func (m *mockBlocklist) Add(domain string) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	if m.exists {
		return false, nil
	}
	m.added = append(m.added, domain)
	return true, nil
}

type mockRestarter struct {
	called int
	err    error
}

func (m *mockRestarter) Restart(_ context.Context) error {
	m.called++
	return m.err
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func Test_normalizeDomain(t *testing.T) {
	tests := []struct {
		name    string
		domain  string
		want    string
		wantErr bool
	}{
		{name: "通常のドメイン", domain: "example.com", want: "example.com"},
		{name: "サブドメイン", domain: "sub.example.co.jp", want: "sub.example.co.jp"},
		{name: "大文字は小文字へ正規化", domain: "WWW.Example.COM", want: "www.example.com"},
		{name: "末尾のドットを除去", domain: "example.com.", want: "example.com"},
		{name: "ハイフンとアンダースコアを含む", domain: "a-b_c.example.com", want: "a-b_c.example.com"},
		{name: "空文字", domain: "", wantErr: true},
		{name: "ドットのみ", domain: ".", wantErr: true},
		{name: "空のラベル", domain: "example..com", wantErr: true},
		{name: "先頭がハイフン", domain: "-example.com", wantErr: true},
		{name: "末尾がハイフン", domain: "example-.com", wantErr: true},
		{name: "スラッシュを含む", domain: "example.com/#", wantErr: true},
		{name: "改行を含む", domain: "example.com\nserver=8.8.8.8", wantErr: true},
		{name: "空白を含む", domain: "foo bar.com", wantErr: true},
		{name: "ラベルが63文字超", domain: strings.Repeat("a", 64) + ".com", wantErr: true},
		{name: "全体が253文字超", domain: strings.Repeat("a.", 127) + "a", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeDomain(tt.domain)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidDomain) {
					t.Fatalf("expected ErrInvalidDomain, got: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDomainBlocker_BlockDomain(t *testing.T) {
	tests := []struct {
		name            string
		domain          string
		blocklist       *mockBlocklist
		restarter       *mockRestarter
		want            string
		wantErr         error
		wantAnyErr      bool
		wantRestartCall int
	}{
		{
			name:            "新規ドメインを追加しdnsmasqを再起動",
			domain:          "Example.com",
			blocklist:       &mockBlocklist{},
			restarter:       &mockRestarter{},
			want:            "example.com",
			wantRestartCall: 1,
		},
		{
			name:            "ブロック済みドメインは再起動しない",
			domain:          "example.com",
			blocklist:       &mockBlocklist{exists: true},
			restarter:       &mockRestarter{},
			want:            "example.com",
			wantRestartCall: 0,
		},
		{
			name:            "不正なドメイン",
			domain:          "example.com/",
			blocklist:       &mockBlocklist{},
			restarter:       &mockRestarter{},
			wantErr:         ErrInvalidDomain,
			wantRestartCall: 0,
		},
		{
			name:            "ブロックリストへの追加失敗",
			domain:          "example.com",
			blocklist:       &mockBlocklist{err: errors.New("write error")},
			restarter:       &mockRestarter{},
			wantAnyErr:      true,
			wantRestartCall: 0,
		},
		{
			name:            "dnsmasqの再起動失敗",
			domain:          "example.com",
			blocklist:       &mockBlocklist{},
			restarter:       &mockRestarter{err: errors.New("restart error")},
			wantAnyErr:      true,
			wantRestartCall: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := NewDomainBlocker(tt.blocklist, tt.restarter, newTestLogger())
			got, err := u.BlockDomain(context.Background(), tt.domain)
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected %v, got: %v", tt.wantErr, err)
				}
			case tt.wantAnyErr:
				if err == nil {
					t.Fatal("expected error, got nil")
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			}
			if tt.restarter.called != tt.wantRestartCall {
				t.Errorf("restart called %d times, want %d", tt.restarter.called, tt.wantRestartCall)
			}
		})
	}
}

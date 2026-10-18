package dnsmasq

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBlocklist_Add(t *testing.T) {
	tests := []struct {
		name      string
		initial   *string // nilの場合ファイルを作成しない
		domain    string
		wantAdded bool
		wantFile  string
	}{
		{
			name:      "ファイルが存在しない場合は作成して追記",
			initial:   nil,
			domain:    "example.com",
			wantAdded: true,
			wantFile:  "address=/example.com/\n",
		},
		{
			name:      "未登録のドメインを追記",
			initial:   new("address=/foo.com/\n"),
			domain:    "example.com",
			wantAdded: true,
			wantFile:  "address=/foo.com/\naddress=/example.com/\n",
		},
		{
			name:      "登録済みのドメインは追記しない",
			initial:   new("address=/foo.com/\naddress=/example.com/\n"),
			domain:    "example.com",
			wantAdded: false,
			wantFile:  "address=/foo.com/\naddress=/example.com/\n",
		},
		{
			name:      "サブドメインのみ登録済みの場合は追記",
			initial:   new("address=/sub.example.com/\n"),
			domain:    "example.com",
			wantAdded: true,
			wantFile:  "address=/sub.example.com/\naddress=/example.com/\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sub", "blocklist.conf")
			if tt.initial != nil {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(*tt.initial), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			b := NewBlocklist(Config{BlocklistFile: path})
			added, err := b.Add(tt.domain)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if added != tt.wantAdded {
				t.Errorf("added = %v, want %v", added, tt.wantAdded)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.wantFile {
				t.Errorf("file = %q, want %q", string(got), tt.wantFile)
			}
		})
	}
}

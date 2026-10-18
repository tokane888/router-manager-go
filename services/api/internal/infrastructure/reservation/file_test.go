package reservation

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileStore_Create(t *testing.T) {
	tests := []struct {
		name     string
		existing bool
	}{
		{name: "ディレクトリごと作成", existing: false},
		{name: "既に存在する場合もエラーにしない", existing: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "router-manager", "ssh_boot_reservation")
			if tt.existing {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s := NewFileStore(Config{FilePath: path})
			if err := s.Create(); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if _, err := os.Stat(path); err != nil {
				t.Errorf("reservation file not created: %v", err)
			}
		})
	}
}

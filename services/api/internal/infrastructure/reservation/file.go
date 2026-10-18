package reservation

import (
	"fmt"
	"os"
	"path/filepath"
)

// Config SSHサーバー起動予約ファイルの設定
type Config struct {
	// FilePath 予約ファイルのパス。ssh_server.shがこのファイルの有無でSSHサーバーを起動する
	FilePath string
}

// FileStore 予約ファイルを作成する
type FileStore struct {
	path string
}

// NewFileStore creates a new FileStore
func NewFileStore(cfg Config) *FileStore {
	return &FileStore{path: cfg.FilePath}
}

// Create 予約ファイルを作成する。既に存在する場合は何もしない
func (s *FileStore) Create() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return fmt.Errorf("failed to create directory for %s: %w", s.path, err)
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", s.path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("failed to close %s: %w", s.path, err)
	}
	return nil
}

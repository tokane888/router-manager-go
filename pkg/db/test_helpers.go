package db

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"
)

// TestDB wraps a temporary SQLite database for testing
type TestDB struct {
	DB *DB
}

// SetupTestDB creates a temporary SQLite database and initializes the schema
func SetupTestDB(t *testing.T) *TestDB {
	t.Helper()

	// ログ出力しないlogger。test用
	logger := slog.New(slog.DiscardHandler)

	db, err := NewDB(Config{Path: filepath.Join(t.TempDir(), "test.db")}, logger)
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}

	return &TestDB{DB: db}
}

// Cleanup closes the DB connection. The database file is removed by t.TempDir()
func (tdb *TestDB) Cleanup(t *testing.T) {
	t.Helper()

	if tdb.DB != nil {
		tdb.DB.Close()
	}
}

// ClearTables clears all data from test tables
func (tdb *TestDB) ClearTables(t *testing.T) {
	t.Helper()

	// Clear domain_ips first due to foreign key constraint
	if _, err := tdb.DB.db.ExecContext(context.Background(), "DELETE FROM domain_ips"); err != nil {
		t.Fatalf("Failed to clear domain_ips table: %v", err)
	}

	// Clear domains
	if _, err := tdb.DB.db.ExecContext(context.Background(), "DELETE FROM domains"); err != nil {
		t.Fatalf("Failed to clear domains table: %v", err)
	}
}

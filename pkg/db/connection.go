package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	// pure GoのSQLiteドライバ。CGO無しでOpenWrt(arm64)向けにクロスビルドできる
	_ "modernc.org/sqlite"
)

// DefaultBusyTimeout 他プロセス(sqlite3 CLIでの手動登録等)がロック中の場合の待機時間
const DefaultBusyTimeout = 5 * time.Second

//go:embed schema.sql
var schemaSQL string

// timeFormat DBに保存する日時の形式。schema.sqlのstrftime('%Y-%m-%dT%H:%M:%fZ')と一致させる
const timeFormat = "2006-01-02T15:04:05.000Z"

// DB represents a database connection
type DB struct {
	db  *sql.DB
	log *slog.Logger
	now func() time.Time
}

// Config holds database connection configuration
type Config struct {
	// Path SQLiteのDBファイルのパス
	Path string
	// BusyTimeout DBがロックされている場合の待機時間
	BusyTimeout time.Duration
}

// NewDB opens the SQLite database and creates tables if they don't exist
func NewDB(config Config, log *slog.Logger) (*DB, error) {
	if config.Path == "" {
		return nil, errors.New("database path is empty")
	}
	if config.BusyTimeout == 0 {
		config.BusyTimeout = DefaultBusyTimeout
	}

	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", config.BusyTimeout.Milliseconds()))
	dsn := "file:" + config.Path + "?" + q.Encode()

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		log.Error("Failed to open database", slog.String("path", config.Path), slog.Any("error", err))
		return nil, fmt.Errorf("failed to open database %s: %w", config.Path, err)
	}
	// SQLiteは書き込みが1接続に限られるため、接続を1つに絞り処理を直列化する
	sqlDB.SetMaxOpenConns(1)

	if _, err := sqlDB.ExecContext(context.Background(), schemaSQL); err != nil {
		log.Error("Failed to initialize schema", slog.String("path", config.Path), slog.Any("error", err))
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	log.Info("Database opened", slog.String("path", config.Path))

	return &DB{db: sqlDB, log: log, now: time.Now}, nil
}

// Close closes the database connection
func (db *DB) Close() {
	if db.db != nil {
		if err := db.db.Close(); err != nil {
			db.log.Warn("Failed to close database", slog.Any("error", err))
		}
	}
}

// currentTime DBに保存する形式の現在日時を返す
func (db *DB) currentTime() string {
	return formatTime(db.now())
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeFormat)
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(timeFormat, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time format %q: %w", s, err)
	}
	return t, nil
}

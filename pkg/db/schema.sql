-- router-manager SQLite schema
-- 日時はUTC・ミリ秒精度のISO 8601形式(例: 2026-10-18T02:27:53.994Z)の文字列で保持し、文字列比較で大小比較できるようにする
-- sqlite3 CLIから手動でドメインを登録できるよう、日時カラムにはデフォルト値を設定

-- ブロック対象ドメイン
CREATE TABLE IF NOT EXISTS domains (
    domain_name TEXT PRIMARY KEY,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- ドメインの名前解決結果のIPアドレス
CREATE TABLE IF NOT EXISTS domain_ips (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    domain_name TEXT NOT NULL REFERENCES domains(domain_name) ON DELETE CASCADE,
    ip_address TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (domain_name, ip_address)
);

CREATE INDEX IF NOT EXISTS idx_domain_ips_ip_address ON domain_ips(ip_address);

CREATE INDEX IF NOT EXISTS idx_domain_ips_updated_at ON domain_ips(updated_at);

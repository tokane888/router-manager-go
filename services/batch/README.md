# Router Manager Batch Service

DBに登録されたドメインの名前解決を定期的に実行し、nftablesでIPをブロックするバッチサービスです。

## 概要

1. 再起動後の初回実行時、DBに登録済みのIPをnftablesのsetへ再登録
2. DB(SQLite)に登録されたブロック対象ドメインの名前解決
   - dnsmasqでブロック済みのドメインも解決できるよう、`DNS_SERVER`へ直接問い合わせる
3. 解決されたIPアドレスをDBとnftablesのsetへ登録
4. 一定期間名前解決結果に含まれないIPをDBとnftablesのsetから削除

nftablesはfw4とは独立したテーブルを使用し、初回実行時に自動作成します。

```
table inet router_manager {
	set blocked_ipv4 {
		type ipv4_addr
	}
	chain forward {
		type filter hook forward priority filter; policy accept;
		ip daddr @blocked_ipv4 counter drop
	}
}
```

## ディレクトリ構成

```
.
├── cmd/batch/          # エントリーポイント
├── internal/           # 内部実装
└── deploy/             # OpenWrtへのデプロイ
    ├── deploy.sh       # ビルド・配置スクリプト
    └── openwrt/        # procd initスクリプト
```

## デプロイ

```bash
services/batch/deploy/deploy.sh openwrt-one
```

- 起動時にprocdから1回実行される
- cronから毎時0分に`/etc/init.d/router-manager-batch start`で実行される（実行中の場合は二重起動しない）

## 設定

環境変数で設定します。本番環境ではprocdのinitスクリプト(`deploy/openwrt/router-manager-batch.init`)で指定します。

| 環境変数                   | デフォルト                              | 説明                                           |
| -------------------------- | --------------------------------------- | ---------------------------------------------- |
| `ENV`                      | `local`                                 | `local` / `prod`                               |
| `LOG_LEVEL`                | `info`                                  | `debug` / `info` / `warn` / `error`            |
| `LOG_FORMAT`               | `local`                                 | `local` / `cloud`                              |
| `DB_PATH`                  | `/etc/router-manager/router-manager.db` | SQLiteのDBファイル（起動時に自動作成）         |
| `DNS_SERVER`               | `8.8.8.8`                               | 問い合わせ先DNSサーバー。空の場合はOSの設定    |
| `DNS_TIMEOUT`              | `5s`                                    | 名前解決のタイムアウト                         |
| `DNS_RETRY_ATTEMPTS`       | `3`                                     | 名前解決失敗時のリトライ回数                   |
| `MAX_DNS_ITERATIONS`       | `5`                                     | 新しいIPが見つからなくなるまでの最大名前解決回数 |
| `DNS_RETRY_INTERVAL`       | `60s`                                   | 繰り返し名前解決する間隔                       |
| `IP_EXPIRY_DURATION`       | `24h`                                   | 名前解決結果に含まれないIPを削除するまでの期間 |
| `NFTABLES_DRY_RUN`         | `true`                                  | `true`の場合nftablesを変更しない               |
| `NFTABLES_COMMAND_TIMEOUT` | `10s`                                   | nftコマンドのタイムアウト                      |
| `NFTABLES_FAMILY`          | `inet`                                  | `ip` / `inet`                                  |
| `NFTABLES_TABLE`           | `router_manager`                        | テーブル名                                     |
| `NFTABLES_CHAIN`           | `forward`                               | チェーン名                                     |
| `NFTABLES_SET`             | `blocked_ipv4`                          | ブロック対象IPのset名                          |

## 開発

```bash
# テスト
go test ./...

# ローカル実行（nftablesはdry run）
mkdir -p /tmp/router-manager
DB_PATH=/tmp/router-manager/router-manager.db go run ./cmd/batch
```

## トラブルシューティング

```bash
# ログの確認
logread -e router-manager-batch

# ブロック中のIP確認（counterでブロックしたパケット数も確認できる）
nft list table inet router_manager

# DBの登録内容確認（sqlite3 CLIは`apk add sqlite3-cli`でインストール）
sqlite3 /etc/router-manager/router-manager.db "SELECT * FROM domains;"
sqlite3 /etc/router-manager/router-manager.db "SELECT * FROM domain_ips;"
```

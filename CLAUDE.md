# CLAUDE.md

このファイルは、ルーター管理システムのリポジトリでコードを扱う際のClaude Code (claude.ai/code) への指針を提供します。

## リポジトリ概要

このプロジェクトは、dnsmasqとnftablesを使用してドメインブロッキング機能を提供するルーター管理システムです。APIサービスでdnsmasqによる名前解決ブロック対象の管理を行い、バッチサービスで定期的にIPアドレスの解決とファイアウォールルールの更新を行います。

## プロジェクト構成

```text
.
├── services/           # マイクロサービス
│   ├── api/           # APIサービス（ブロック対象管理）
│   │   ├── cmd/api/   # APIサービスのエントリーポイント
│   │   └── internal/  # API内部実装
│   └── batch/         # バッチサービス（定期実行処理）
│       ├── cmd/batch/ # バッチサービスのエントリーポイント
│       └── internal/  # バッチ内部実装
├── pkg/               # サービス間で共有されるパッケージ
│   └── logger/        # 標準ライブラリ log/slog を使用した共有ロギングパッケージ
├── .devcontainer/     # VS Code DevContainer設定
└── .github/           # GitHub Actionsワークフロー
```

## サービス概要

### APIサービス

- dnsmasq設定を編集し、名前解決ブロック対象のドメインを追加
- SSHサーバー起動予約ファイルを作成

### バッチサービス

- 起動時及び毎時実行される処理（procdのinitスクリプトをcronから`start`）
- nftablesによってIPをブロックする対象のドメインは、DBへ手動で登録する（APIからは登録しない）
  - 例: `sqlite3 /etc/router-manager/router-manager.db "INSERT INTO domains (domain_name) VALUES ('example.com');"`
- DBに登録されたドメインの名前解決を実行（dnsmasqでブロック済みのドメインも解決できるよう`DNS_SERVER`へ直接問い合わせ）
- 解決されたIPアドレスに基づいてnftablesのset（fw4とは独立した`inet router_manager`テーブル）を更新
  - 新規IPの場合：DBに登録し、setへ追加してパケットフォワードをブロック
  - 既存IPの場合：DBの最終確認日時を更新
  - 一定期間名前解決結果に含まれないIP：DBから削除し、他ドメインで使用されていなければsetから削除
  - 再起動後の初回実行時：DBに登録済みのIPをsetへ再登録

## 開発コマンド

### サービスの実行

```bash
# APIサービスの実行（設定は環境変数で指定。dnsmasqの再起動はデフォルトでdry run）
cd services/api
DNSMASQ_BLOCKLIST_FILE=/tmp/router-manager/dnsmasq.blocklist.conf go run cmd/api/main.go

# APIサービスのOpenWrtルーターへのデプロイ
services/api/deploy/deploy.sh openwrt-one

# バッチサービスの実行（nftablesの変更はデフォルトでdry run）
cd services/batch
mkdir -p /tmp/router-manager
DB_PATH=/tmp/router-manager/router-manager.db go run cmd/batch/main.go

# バッチサービスのOpenWrtルーターへのデプロイ
services/batch/deploy/deploy.sh openwrt-one
```

### フォーマット

```bash
# Goコードのフォーマット（golangci-lintのgofumptで処理）
golangci-lint run --fix

# その他のファイル（JSON、Markdown、YAML、TOML）のフォーマット
dprint fmt

# 変更なしでフォーマットをチェック
dprint check
```

### モジュール管理

```bash
# サービスの依存関係を更新
cd services/api
go mod tidy

# すべてのモジュールを更新
find . -name go.mod -exec dirname {} \; | xargs -I {} sh -c 'cd {} && go mod tidy'
```

## アーキテクチャの決定事項

1. **モノレポ構造**: APIとバッチサービスを単一リポジトリで管理し、共有コードの管理と一貫したツール使用を容易にしています。

2. **クリーンアーキテクチャ**: 各サービスはクリーンアーキテクチャの原則に従い、ビジネスロジックを独立させています。

3. **内部パッケージ**: 各サービスは `internal/` ディレクトリを使用して、他のサービスがプライベート実装の詳細をインポートすることを防ぎます。

4. **モジュール境界**: 各サービスは独自の `go.mod` ファイルを持ち、開発中はローカルパッケージ用の `replace` ディレクティブを使用します。

5. **設定管理**: 環境変数から設定を読み込みます。`.env`ファイルは使用せず、本番環境ではprocdのinitスクリプト（`services/*/deploy/openwrt/`）から環境変数を渡します。

6. **構造化ログ**: すべてのサービスがlog/slogを使用した共有ロガーパッケージを使用し、本番環境で一貫したJSONログを出力します。

## 主要な設定ファイル

- `.golangci.yml`: セキュリティチェック、エラー処理、スタイル適用を含む包括的なリンティングルール
- `dprint.json`: Go以外のファイルのフォーマットルール
- `.lefthook.yml`: 自動フォーマットとリンティング用のGitフック設定
- `.devcontainer/devcontainer.json`: すべてのツールがプリインストールされたVS Code開発環境

## システム要件

- OpenWrt（dnsmasq、nftablesが必要）
- go 1.27.2以上
- DB: SQLite（`pkg/db`。DBファイルとテーブルはbatch起動時に自動作成）

## セキュリティ考慮事項

- nftablesルールの変更には適切な権限が必要
- dnsmasq設定の変更には管理者権限が必要
- DBファイルのパスは環境変数`DB_PATH`で指定

## ソース編集時の注意点

- コメントに対応するソースが残っている状態で日本語のコメントのみを消去しない

## 動作確認

- 下記を実行して整形
  - `gofumpt -w .`
- 下記を実行し、spell check
  - `cspell .`
- build成功を確認
- `go test`実行
- 編集対象のプロセスのgo.modがあるディレクトリで`golangci-lint run ./...`を実行し、警告が出ないことを確認
- publicメソッドは非常に単純なものを除いて基本的に単体テスト実装

## テスト

- 基本的にテーブル駆動方式で記載
- 単一の関数をテストするテストは`Test_validateConfig()`のように`Test_`の後に関数名を記載する形の関数名にする

## git

- commit文は下記のようなconventional commit形式で、日本語で記載
  - `chore: CLAUDE.mdから冗長な記載を削除`
  - `feat: xx API追加`

## その他

- 作業中に作成したテスト用スクリプト・cron・出力ファイルなどの残骸は、中身と参照元を確認して残骸と判断できれば削除し、報告すること

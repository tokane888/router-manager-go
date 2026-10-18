# router-manager-go

- ルーターとして使用するOpenWrt One用の管理ツール
- 指定ドメインの名前解決、指定ドメインに対応するipへの通信をblock
- 前提
  - ルーターは毎日再起動される
  - 再起動時にnftablesのblock対象ipは保存されない(batchが起動時にDBから再登録する)

## 各service概要

- api
  - 下記のようなAPIを提供
    - `PUT /v1/block/domain/{domain}`: dnsmasq設定を編集し、名前解決block対象のドメインを追加
    - `POST /v1/ssh/boot_reservation`: SSHサーバー起動予約ファイルを作成(金曜のみ)
- batch
  - 起動時及び毎時実行
  - nftによってipをblockする対象のドメインは、DB(SQLite)へ手動で登録する
  - DBに登録されたドメインの名前解決を複数回行い、ドメインに紐づくipの一覧を取得
    - 名前解決はdnsmasqを経由せず、`DNS_SERVER`(デフォルト: 8.8.8.8)へ直接問い合わせる
      - dnsmasqでblock済みのドメインも名前解決するため
    - 前回と異なる名前解決結果が出なければ終了
      - ラウンドロビンで名前解決結果が切り替わるドメインがあるため
  - DBにドメインに紐づくipが登録されていない場合
    - DBにドメインに紐づくipを登録
    - 当該ipへのpacketのforwardをblock(nftablesのsetへ追加)
  - DBにドメインに紐づくipが登録されていた場合
    - 名前解決結果に含まれるipは、DBの最終確認日時を更新
    - 一定期間(`IP_EXPIRY_DURATION`、デフォルト24時間)名前解決結果に含まれないipは、DBから削除しblockを解除
      - 他のドメインでも使用されているipはblockを継続
  - blockはfw4とは独立したnftablesのテーブル(`inet router_manager`)で行う

## 開発環境構築手順

### 必要な環境変数（ローカル環境）

MCPサーバー（cipher）を使用する場合、以下の環境変数をホスト側で設定してください：

- `ANTHROPIC_API_KEY`: Anthropic Claude API キー

例（~/.zshrc または ~/.bashrc）：

```bash
export ANTHROPIC_API_KEY="sk-ant-xxx..."
```

※未設定の場合、cipher MCPサーバーは接続に失敗しますが、その他の開発作業には影響しません。

### 手順

- devcontainer起動

## 設計方針

- ディレクトリ構成は[Standard Go Project Layout](https://github.com/golang-standards/project-layout/blob/master/README_ja.md#standard-go-project-layout)に従う
- Go モノレポによる複数サービス管理
- 共通モジュールは `pkg/` ディレクトリに配置
  - replace ディレクティブでローカル参照
- 各サービスは独立した go.mod を持つ
- 設計はクリーンアーキテクチャに従う

## 手動実行例

```bash
# batch実行例(NFTABLES_DRY_RUNのデフォルトはtrueのため、nftablesは変更されない)
cd services/batch
mkdir -p /tmp/router-manager
DB_PATH=/tmp/router-manager/router-manager.db go run ./cmd/batch/
```

## サービスデバッグ実行例

- ctrl+shift+dで"RUN AND DEBUG"メニューを開く
- 上のメニューからデバッグ実行したいserviceを選択
- F5押下でデバッグ実行

## local環境向けの各種コマンド例

- 開発用DB(SQLite)へのログイン
  - `sqlite3 /tmp/router-manager/router-manager.db`
  - DBファイルとテーブルはbatch起動時に自動作成される

## OpenWrtへのデプロイ

各サービスのデプロイスクリプトでarm64向けにビルドし、ssh経由でルーターへ配置します。
設定は`.env`ファイルではなく、procdのinitスクリプト(`services/*/deploy/openwrt/*.init`)で環境変数として渡します。

```bash
# APIサービス
services/api/deploy/deploy.sh openwrt-one

# バッチサービス
services/batch/deploy/deploy.sh openwrt-one
```

### ファイル配置

| 種別                       | 配置先                                       |
| -------------------------- | -------------------------------------------- |
| APIバイナリ                | `/usr/local/bin/router-manager-api`          |
| API initスクリプト         | `/etc/init.d/router-manager-api`             |
| dnsmasqブロックリスト      | `/etc/router-manager/dnsmasq.blocklist.conf` |
| バッチバイナリ             | `/usr/local/bin/router-manager-batch`        |
| バッチinitスクリプト       | `/etc/init.d/router-manager-batch`           |
| DB(SQLite)                 | `/etc/router-manager/router-manager.db`      |
| バッチの定期実行(毎時0分)  | `/etc/crontabs/root`                         |

上記はsysupgrade時に保持されるよう`/etc/sysupgrade.conf`へ登録されます。

### 運用コマンド

```bash
# nftablesによるIPブロック対象ドメインの登録(sqlite3 CLIは`apk add sqlite3-cli`でインストール)
sqlite3 /etc/router-manager/router-manager.db "INSERT INTO domains (domain_name) VALUES ('example.com');"

# バッチの手動実行(実行中の場合は二重起動しない)
/etc/init.d/router-manager-batch start

# ブロック中のIP確認
nft list set inet router_manager blocked_ipv4

# ログの確認
logread -e router-manager
```

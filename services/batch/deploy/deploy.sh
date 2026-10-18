#!/bin/bash
# バッチサービスをビルドし、OpenWrtルーターへデプロイする
# usage: services/batch/deploy/deploy.sh [ssh host (default: openwrt-one)]
set -euo pipefail

HOST="${1:-openwrt-one}"
BINARY_NAME="router-manager-batch"
DATA_DIR="/etc/router-manager"
CRON_ENTRY="0 * * * * /etc/init.d/${BINARY_NAME} start"

cd "$(dirname "$0")/.."

echo "Building ${BINARY_NAME}..."
VERSION="$(git describe --tags --always --dirty)"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags "-s -w -X main.version=${VERSION}" \
  -o "${BINARY_NAME}" ./cmd/batch
trap 'rm -f "${BINARY_NAME}"' EXIT

# OpenWrtのdropbearはsftpに対応していないため、scpではなくsshで転送する
echo "Uploading to ${HOST}..."
ssh "${HOST}" "cat > /tmp/${BINARY_NAME}" < "${BINARY_NAME}"
ssh "${HOST}" "cat > /etc/init.d/${BINARY_NAME}" < deploy/openwrt/router-manager-batch.init

echo "Configuring ${HOST}..."
ssh "${HOST}" sh -s <<REMOTE
set -eu

mkdir -p /usr/local/bin
mv /tmp/${BINARY_NAME} /usr/local/bin/${BINARY_NAME}
chmod 755 /usr/local/bin/${BINARY_NAME} /etc/init.d/${BINARY_NAME}

# SQLiteのDBファイルはbatch起動時に自動作成される
mkdir -p ${DATA_DIR}

# 起動時に1回実行する
/etc/init.d/${BINARY_NAME} enable

# 毎時実行する
if ! grep -qxF "${CRON_ENTRY}" /etc/crontabs/root; then
  printf '\n# router-manager batch: DB登録ドメインのIPをnftablesでブロック\n%s\n' "${CRON_ENTRY}" >> /etc/crontabs/root
  /etc/init.d/cron restart
fi

# sysupgrade時にバイナリ・設定・DBを保持する
for path in /usr/local/bin/${BINARY_NAME} /etc/init.d/${BINARY_NAME} ${DATA_DIR}/; do
  grep -qxF "\${path}" /etc/sysupgrade.conf || echo "\${path}" >> /etc/sysupgrade.conf
done
REMOTE

echo "Deployed ${BINARY_NAME} (${VERSION}) to ${HOST}"
echo "Run now: ssh ${HOST} /etc/init.d/${BINARY_NAME} start"

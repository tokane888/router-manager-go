#!/bin/bash
# APIサービスをビルドし、OpenWrtルーターへデプロイする
# usage: services/api/deploy/deploy.sh [ssh host (default: openwrt-one)]
set -euo pipefail

HOST="${1:-openwrt-one}"
BINARY_NAME="router-manager-api"
BLOCKLIST_DIR="/etc/router-manager"
BLOCKLIST_FILE="${BLOCKLIST_DIR}/dnsmasq.blocklist.conf"

cd "$(dirname "$0")/.."

echo "Building ${BINARY_NAME}..."
VERSION="$(git describe --tags --always --dirty)"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags "-s -w -X main.version=${VERSION}" \
  -o "${BINARY_NAME}" ./cmd/api
trap 'rm -f "${BINARY_NAME}"' EXIT

# OpenWrtのdropbearはsftpに対応していないため、scpではなくsshで転送する
echo "Uploading to ${HOST}..."
ssh "${HOST}" "cat > /tmp/${BINARY_NAME}" < "${BINARY_NAME}"
ssh "${HOST}" "cat > /etc/init.d/${BINARY_NAME}" < deploy/openwrt/router-manager-api.init

echo "Configuring ${HOST}..."
ssh "${HOST}" sh -s <<EOF
set -eu

mkdir -p /usr/local/bin
mv /tmp/${BINARY_NAME} /usr/local/bin/${BINARY_NAME}
chmod 755 /usr/local/bin/${BINARY_NAME} /etc/init.d/${BINARY_NAME}

# ブロックリストはadblockとは独立させ、永続領域に置いてdnsmasq.confから読み込む
mkdir -p ${BLOCKLIST_DIR}
chmod 755 ${BLOCKLIST_DIR}
touch ${BLOCKLIST_FILE}
chmod 644 ${BLOCKLIST_FILE}
DNSMASQ_RESTART=0
if ! grep -qxF "conf-file=${BLOCKLIST_FILE}" /etc/dnsmasq.conf; then
  printf '\n# router-manager APIで追加したブロック対象ドメイン\nconf-file=%s\n' "${BLOCKLIST_FILE}" >> /etc/dnsmasq.conf
  DNSMASQ_RESTART=1
fi
# dnsmasqはujail内で動くため、ブロックリストのディレクトリをmountさせる
if ! uci -q get dhcp.@dnsmasq[0].addnmount | grep -qwF "${BLOCKLIST_DIR}"; then
  uci add_list dhcp.@dnsmasq[0].addnmount="${BLOCKLIST_DIR}"
  uci commit dhcp
  DNSMASQ_RESTART=1
fi
if [ "\${DNSMASQ_RESTART}" -eq 1 ]; then
  /etc/init.d/dnsmasq restart
fi

# sysupgrade時に設定とバイナリを保持する
for path in /usr/local/bin/${BINARY_NAME} /etc/init.d/${BINARY_NAME} ${BLOCKLIST_DIR}/; do
  grep -qxF "\${path}" /etc/sysupgrade.conf || echo "\${path}" >> /etc/sysupgrade.conf
done

/etc/init.d/${BINARY_NAME} enable
/etc/init.d/${BINARY_NAME} restart
EOF

echo "Deployed ${BINARY_NAME} (${VERSION}) to ${HOST}"

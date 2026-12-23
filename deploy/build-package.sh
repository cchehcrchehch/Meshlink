#!/bin/sh
# 构建中转节点安装包：include meshlink 二进制、systemd 服务、安装脚本与默认配置。
#
# 用法：./deploy/build-package.sh [amd64|arm64] [版本号]
set -eu

ARCH=${1:-amd64}
VERSION=${2:-dev}
OUT=${OUT:-dist}

mkdir -p "$OUT/pkg"
rm -rf "$OUT/pkg"
mkdir -p "$OUT/pkg"

CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" \
  go build -trimpath -ldflags "-s -w" -o "$OUT/pkg/meshlink" ./cmd/meshlink

cp deploy/install.sh "$OUT/pkg/install.sh"
cp deploy/meshlink-relay.service deploy/meshlink-node.service "$OUT/pkg/"
cp deploy/relay.env deploy/node.env "$OUT/pkg/"
chmod +x "$OUT/pkg/install.sh"

PKG="$OUT/meshlink-relay-linux-$ARCH-$VERSION.tar.gz"
tar -czf "$PKG" -C "$OUT/pkg" .
echo "已生成 $PKG"

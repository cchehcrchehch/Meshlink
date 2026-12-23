#!/bin/sh
# Meshlink 中转节点 / 节点安装脚本（systemd）
#
# 用法：
#   sudo ./install.sh relay [二进制路径]
#   sudo ./install.sh node  [二进制路径]
#
# relay 模式安装信令服务器 + 中继，默认监听 :7800；
# node 模式安装转发节点，启动时读取 /etc/meshlink/node.env，需自行填写 SERVER。
set -eu

ROLE=${1:-relay}
BIN_SRC=${2:-./meshlink}

if [ "$(id -u)" -ne 0 ]; then
  echo "请使用 root 运行" >&2
  exit 1
fi

case "$ROLE" in
  relay)
    UNIT=meshlink-relay.service
    ENV_FILE=/etc/meshlink/relay.env
    ;;
  node)
    UNIT=meshlink-node.service
    ENV_FILE=/etc/meshlink/node.env
    ;;
  *)
    echo "角色必须是 relay 或 node" >&2
    exit 1
    ;;
esac

if [ ! -f "$BIN_SRC" ]; then
  echo "找不到二进制: $BIN_SRC" >&2
  exit 1
fi

install -d -m 755 /etc/meshlink
install -m 755 "$BIN_SRC" /usr/local/bin/meshlink
install -m 644 "./$UNIT" "/etc/systemd/system/$UNIT"

if [ ! -f "$ENV_FILE" ]; then
  install -m 644 "./$(basename "$ENV_FILE")" "$ENV_FILE"
  echo "已写入默认配置 $ENV_FILE，请按需修改"
fi

systemctl daemon-reload
systemctl enable --now "$UNIT"

echo "安装完成：$UNIT"
echo "查看状态：systemctl status $UNIT"
echo "查看日志：journalctl -u $UNIT -f"

#!/bin/sh
set -eu

case "${MODE:-server}" in
  server)
    set -- -mode server -name "${NAME:-relay}" -listen "${LISTEN:-:7800}"
    if [ -n "${NETWORK:-}" ]; then
      set -- "$@" -network "$NETWORK"
    fi
    if [ -n "${SECRET:-}" ]; then
      set -- "$@" -network-secret "$SECRET"
    fi
    exec /usr/local/bin/meshlink "$@"
    ;;
  client)
    if [ -z "${SERVER:-}" ]; then
      echo "client 模式需要设置 SERVER，例如 -e SERVER=relay.example.com:7800" >&2
      exit 1
    fi
    set -- -mode client -name "${NAME:-node}" -server "$SERVER"
    if [ -n "${TUN:-}" ]; then
      set -- "$@" -tun "$TUN"
    fi
    if [ "${RELAY:-false}" = "true" ]; then
      set -- "$@" -relay
    fi
    if [ -n "${NETWORK:-}" ]; then
      set -- "$@" -network "$NETWORK"
    fi
    if [ -n "${SECRET:-}" ]; then
      set -- "$@" -network-secret "$SECRET"
    fi
    if [ -n "${ADVERTISE:-}" ]; then
      set -- "$@" -advertise "$ADVERTISE"
    fi
    if [ -n "${UI_ADDR:-}" ]; then
      set -- "$@" -ui "$UI_ADDR"
    fi
    if [ "${CHAT:-true}" = "false" ]; then
      set -- "$@" -chat=false
    fi
    if [ -n "${SHARE_DIR:-}" ]; then
      set -- "$@" -share "$SHARE_DIR"
    fi
    exec /usr/local/bin/meshlink "$@"
    ;;
  *)
    echo "MODE 必须是 server 或 client" >&2
    exit 1
    ;;
esac

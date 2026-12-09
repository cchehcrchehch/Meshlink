#!/bin/sh
set -eu

case "${MODE:-server}" in
  server)
    exec /usr/local/bin/meshlink \
      -mode server \
      -name "${NAME:-relay}" \
      -listen "${LISTEN:-:7800}"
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
    exec /usr/local/bin/meshlink "$@"
    ;;
  *)
    echo "MODE 必须是 server 或 client" >&2
    exit 1
    ;;
esac

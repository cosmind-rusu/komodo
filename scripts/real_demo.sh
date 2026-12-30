#!/usr/bin/env bash
# Run after building komodo and komodo-server in the repository root.
set -euo pipefail

komodoRoot="${KOMODO_DIR:-$(cd "$(dirname "$0")/.." && pwd)}"
komodoWork=$(mktemp -d)
komodoPids=()
komodoCleanup() {
  for komodoPid in "${komodoPids[@]}"; do
    kill "$komodoPid" 2>/dev/null || true
    wait "$komodoPid" 2>/dev/null || true
  done
  rm -f -- "$komodoWork/komodo" "$komodoWork/komodo-server" "$komodoWork/server.log"
  rmdir -- "$komodoWork" || true
}
trap komodoCleanup EXIT
cp "$komodoRoot/komodo" "$komodoRoot/komodo-server" "$komodoWork/"
cd "$komodoWork"
export HOME="$komodoWork" KOMODO_INSECURE_MODE=loopback KOMODO_CONTROL_TLS_MODE=plaintext
export KOMODO_DOMAIN=localhost KOMODO_SERVER=127.0.0.1:17003
export KOMODO_CONTROL_LISTEN_ADDR=127.0.0.1:17003 KOMODO_HTTP_LISTEN_ADDR=127.0.0.1:18083
export KOMODO_AUTH_TOKEN=demo-token KOMODO_TCP_PORT_RANGE=21000-21005 KOMODO_TCP_LISTEN_HOST=127.0.0.1
for komodoPort in 3000 4000 5000; do
  python3 -m http.server "$komodoPort" --bind 127.0.0.1 >/dev/null 2>&1 &
  komodoPids+=("$!")
done
echo '  $ ./komodo-server'
./komodo-server >server.log 2>&1 &
komodoPids+=("$!")
sleep 1
for komodoPid in "${komodoPids[@]}"; do kill -0 "$komodoPid"; done
echo '  Dashboard  http://localhost:18083/'
komodoDemo() {
  echo "  $ ./komodo $*"
  timeout 5 ./komodo "$@" || [[ $? == 124 ]]
}
komodoDemo 3000
komodoDemo 3000 4000 5000
komodoDemo --sub myapp 3000
komodoDemo --tcp 4000

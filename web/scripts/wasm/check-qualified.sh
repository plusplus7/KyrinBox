#!/usr/bin/env bash
# Compare the accepted dist inventory and the actual source-built loopback responses.
set -euo pipefail

qualification=${1:?Usage: check-qualified.sh QUALIFICATION_DIRECTORY smoke|chromium|webkit}
check=${2:?Choose smoke, chromium or webkit}
qualification="$(cd "$qualification" && pwd)"
manifest="$qualification/browser-assets.json"
verifier="$PWD/web/scripts/wasm/verify-assets.mjs"
node -e '
const { source } = require(process.argv[1]);
if (source.commit !== process.argv[2] || source.tree !== process.argv[3])
  throw new Error("Qualification manifest does not identify this checkout");
' "$manifest" "$(git rev-parse HEAD)" "$(git rev-parse HEAD^{tree})"
node "$verifier" web/browser-assets.json "$qualification/source/web/dist"
node "$verifier" "$manifest" "$qualification/source/web/dist"

smoke_owns_listener() {
  case "$smoke_os" in
    Linux)
      ss -H -4 -ltnp "src 127.0.0.1 and sport = :$port" |
        grep -F "pid=$pid," >/dev/null
      ;;
    Darwin)
      lsof -nP -a -p "$pid" -iTCP@"127.0.0.1:$port" -sTCP:LISTEN -t >/dev/null
      ;;
  esac
}

case "$check" in
  smoke)
    port=${KYRIN_SMOKE_PORT:-19080}
    if [[ ! "$port" =~ ^[1-9][0-9]{0,4}$ ]] || ((port > 65535)); then
      printf 'Invalid smoke port: %s\n' "$port" >&2
      exit 2
    fi
    smoke_os=$(uname -s)
    case "$smoke_os" in
      Linux) command -v ss >/dev/null || { echo 'Smoke listener check requires ss' >&2; exit 1; } ;;
      Darwin) command -v lsof >/dev/null || { echo 'Smoke listener check requires lsof' >&2; exit 1; } ;;
      *) printf 'Unsupported smoke host: %s\n' "$smoke_os" >&2; exit 1 ;;
    esac
    node -e '
const net = require("node:net");
const port = Number(process.argv[1]);
const socket = net.createServer();
socket.on("error", (error) => {
  console.error(`smoke port is unavailable at 127.0.0.1:${port} (${error.code})`);
  process.exitCode = 1;
});
socket.listen(port, "127.0.0.1", () => socket.close());
' "$port"
    origin="http://127.0.0.1:$port"
    database=$(mktemp -d "$qualification/smoke.XXXXXX")
    env -i PATH="$PATH" HOME="$database" KYRIN_LISTEN="127.0.0.1:$port" \
      KYRIN_ORIGIN="https://127.0.0.1:$port" KYRIN_DATABASE="$database/synthetic.sqlite" \
      "$qualification/kyrin-server" &
    ;;
  chromium|webkit)
    port=${KYRIN_TEST_PORT:-19493}
    origin="https://127.0.0.1:$port"
    cd "$qualification/source/web"
    export KYRIN_TEST_PORT="$port" KYRIN_TEST_BROWSER="$check"
    export PLAYWRIGHT_HTML_OUTPUT_DIR="playwright-report-$check"
    args=(--config playwright.qualified.config.ts --output "test-results-$check")
    if [[ "$check" == webkit ]]; then args+=(inbox-selection.spec.ts); fi
    node node_modules/@playwright/test/cli.js test "${args[@]}" &
    ;;
  *) printf 'Unknown check: %s\n' "$check" >&2; exit 2 ;;
esac

pid=$!
cleanup() {
  kill "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
  if [[ "$check" == smoke ]]; then rm -rf -- "$database"; fi
}
trap cleanup EXIT

ready=false
for ((i = 0; i < 240; i++)); do
  if [[ "$check" == smoke ]]; then
    if ! kill -0 "$pid" 2>/dev/null; then
      status=0
      wait "$pid" || status=$?
      printf 'smoke child exited before readiness (status %s)\n' "$status" >&2
      exit 1
    fi
    if ! smoke_owns_listener; then
      sleep .5
      continue
    fi
  fi
  if curl --noproxy '*' --insecure --fail --silent --max-time 1 "$origin/" -o /dev/null; then
    ready=true
    break
  fi
  if [[ "$check" != smoke ]]; then
    kill -0 "$pid" 2>/dev/null || { wait "$pid"; exit 1; }
  fi
  sleep .5
done
if [[ "$check" == smoke && "$ready" != true ]]; then
  printf '%s did not become ready at %s\n' "$check" "$origin" >&2
  exit 1
fi
node "$verifier" "$manifest" "$origin"
for asset in kyrin.wasm kyrin-core.wasm; do
  curl --noproxy '*' --insecure --fail --silent --show-error -I "$origin/assets/$asset" |
    tr -d '\r' | grep -qi '^content-type: application/wasm$'
done

if [[ "$check" == smoke ]]; then
  if ! smoke_owns_listener; then
    printf 'smoke child no longer owns the listener at %s\n' "$origin" >&2
    exit 1
  fi
else
  wait "$pid"
fi

#!/bin/sh
# Builds the server-less version for static hosting: web/pages/build.sh <output directory>
set -eu
out=${1:?output directory missing}
cd "$(dirname "$0")/../.."
mkdir -p "$out"
cp -R web/static/. "$out"
cp web/pages/engine.js "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$out/engine.wasm" ./cmd/browser

# Static hosts cannot send headers, so the policy of internal/httpapi moves into the page.
csp="default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; base-uri 'none'; form-action 'self'"
edit() { # edit <file> <sed expression> <text that must be there afterwards>
  sed "$2" "$1" > "$1.new" && mv "$1.new" "$1"
  grep -qF "$3" "$1" || { echo "build.sh: could not patch $1" >&2; exit 1; }
}
edit "$out/index.html" "s|<html lang=\"de\">|<html lang=\"de\" data-engine=\"wasm\">|" 'data-engine="wasm"'
edit "$out/index.html" "s|<meta charset=\"utf-8\">|&<meta http-equiv=\"Content-Security-Policy\" content=\"$csp\">|" wasm-unsafe-eval
edit "$out/sw.js" 's|"./", |"./", "engine.js", "wasm_exec.js", "engine.wasm", |' engine.wasm
